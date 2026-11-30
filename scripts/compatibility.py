#!/usr/bin/env python3
"""Plan live compatibility checks from published release assets and a candidate checkout."""
import argparse
from collections import defaultdict
from functools import lru_cache
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys

from release import load, semver

ACTORS = {"android": "SmsAgent", "frontend": "Panel", "external": "External"}
COMPONENTS = {"backend", *ACTORS}
TAG = re.compile(r"(backend|android|frontend)/v([1-9]\d*\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*))")
RELEASE_CATALOG = "contracts/release-scenarios.json"
IMAGE = re.compile(r"[^\s@]+@sha256:[0-9a-f]{64}")


def command(*args):
    return subprocess.check_output(args, text=True).strip()


def changed_components(paths):
    changed = set()
    for path in paths:
        if path.startswith("mobile-kmp/"):
            changed.add("android")
        elif path.startswith("frontend/"):
            changed.add("frontend")
        elif path.startswith(("contracts/public/", "contracts/webhook/", "contracts/external-version.")):
            changed.add("external")
        elif path.startswith("backend/"):
            changed.add("backend")
        elif path.startswith(("scripts/", ".github/workflows/", "config/", "contracts/", "release/",
                              "docker-compose", "Dockerfile")):
            changed.update(COMPONENTS)
    return changed


def changes(component):
    if component:
        return COMPONENTS if component == "all" else {component}
    event = json.loads(Path(os.environ["GITHUB_EVENT_PATH"]).read_text())
    if "pull_request" in event:
        pr = event["pull_request"]
        revisions = [pr["base"]["sha"] + "..." + pr["head"]["sha"]]
    else:
        before = event.get("before", "")
        if not before or before == "0" * 40:
            return COMPONENTS
        revisions = [before, "HEAD"]
    paths = subprocess.check_output(["git", "diff", "--name-only", "--no-renames", "-z",
                                     *revisions, "--"]).decode().split("\0")
    return changed_components(paths)


@lru_cache(maxsize=None)
def catalog(revision, actor, path):
    rows = json.loads(command("git", "show", f"{revision}:{path}"))
    rows = sorted((row for row in rows if row["actor"] == actor), key=lambda row: row["id"])
    if not rows:
        raise ValueError(f"Empty scenario catalog for {actor}")
    encoded = json.dumps(rows, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()
    return ([{"id": row["id"], "protocol": row["protocol"]} for row in rows],
            hashlib.sha256(encoded).hexdigest())


def client(component, version, revision, material=None):
    actor = ACTORS[component]
    row = dict(component=component, actor=actor, version=version, revision=revision, scenarios=[])
    try:
        path = material["catalog"] if material is not None else RELEASE_CATALOG
        if path not in (RELEASE_CATALOG, "contracts/catalog.json"):
            raise ValueError(f"Unsupported scenario catalog: {path!r}")
        scenarios, digest = catalog(revision, actor, path)
        if material is not None and (material.get("actor") != actor or
                                     material.get("catalog_sha256") != digest):
            raise ValueError("Released catalog checksum or actor does not match")
        row["scenarios"] = scenarios
    except (subprocess.CalledProcessError, ValueError, KeyError, TypeError) as exc:
        row["reason"] = f"Unavailable client catalog: {exc}"
    return row


def releases(repository):
    endpoint = f"repos/{repository}/releases"
    pages = json.loads(command("gh", "api", "--paginate", "--slurp", f"{endpoint}?per_page=100"))
    history = {component: {} for component in COMPONENTS}
    published = (item for page in pages for item in page if not item["draft"])
    # A reusable external version keeps the revision from its first publication.
    for release in sorted(published, key=lambda item: (item["published_at"], item["id"])):
        tag = release["tag_name"]
        match = TAG.fullmatch(tag)
        if not match:
            continue
        component, version = match.groups()
        row = dict(component=component, version=version, revision="")
        history[component][version] = row
        try:
            revision = command("git", "rev-parse", "--verify", f"refs/tags/{tag}^{{commit}}")
            row["revision"] = revision
            asset = next((a for a in release["assets"] if a["name"] == "compatibility-input.json"), None)
            if not asset:
                raise ValueError("Release has no compatibility-input.json")
            material = json.loads(command("gh", "api", "-H", "Accept: application/octet-stream",
                                          f"{endpoint}/assets/{int(asset['id'])}"))
            if (material["schema_version"], material["component"], material["version"],
                    material["tag"], material["revision"]) != (1, component, version, tag, revision):
                raise ValueError("Release metadata does not match its tag and revision")
            if component != "backend":
                if not isinstance(material["client"], dict):
                    raise ValueError("Missing released client materials")
                row.update(client(component, version, revision, material["client"]))
                continue
            if not IMAGE.fullmatch(material["image"]) or material["postgres_revision"] != revision:
                raise ValueError("Invalid backend image or PostgreSQL configuration revision")
            row.update(image=material["image"], postgres_revision=revision)
        except (ValueError, KeyError, TypeError, subprocess.CalledProcessError) as exc:
            row["reason"] = f"{tag}: {exc}"
            continue
        try:
            ext = material["external"]
            semver(ext["version"])
            if not re.fullmatch(r"[a-f0-9]{64}", ext["materials_sha256"]):
                raise ValueError("Invalid external material checksum")
            if ext["revision"] != revision:
                raise ValueError("External contract revision does not match its release")
            external = client("external", ext["version"], revision, ext)
            prior = history["external"].get(ext["version"])
            if prior and prior["fingerprint"] != ext["materials_sha256"]:
                prior["reason"] = "Conflicting materials for released external contract version"
            elif not prior:
                history["external"][ext["version"]] = dict(external, fingerprint=ext["materials_sha256"])
        except (ValueError, KeyError, TypeError) as exc:
            # The server is still reproducible when external contract metadata is absent.
            print(f"{tag}: external contract unavailable: {exc}", file=sys.stderr)
    return history


def plan(history, manifest, revision, changed, tag="", image="", published=False):
    tagged = TAG.fullmatch(tag)
    notes = []
    pairs = {}

    def add(c, b):
        actor = ACTORS[c["component"]]
        cv, bv = c["version"], b["version"]
        bounds = manifest.get(c["component"], {}).get(c.get("base", cv), {}).get("backend")
        # External has no declared range. Unknown historical declarations fail closed.
        required = not bounds or semver(bounds["min"]) <= semver(b.get("base", bv)) < semver(bounds["maxExclusive"])
        key = (actor, cv, bv)
        pair = dict(id=f"{actor}-{cv}-backend-{bv}", actor=actor, client_version=cv,
                    backend_version=bv, required=required, scenarios=c.get("scenarios", []),
                    client_sha=c.get("revision", ""), backend_sha=b.get("revision", ""),
                    image=b.get("image", ""), postgres_revision=b.get("postgres_revision", ""),
                    backend_candidate=b.get("candidate", False), client_candidate=c.get("candidate", False))
        reason = "; ".join(r["reason"] for r in (c, b) if r.get("reason"))
        if reason:
            pair["reason"] = reason
        pairs[key] = pair

    if published:
        for component in ACTORS:
            for c in history[component].values():
                for b in history["backend"].values():
                    add(c, b)
    elif changed:
        current = {}
        for component in COMPONENTS:
            if component == "external":
                version = json.loads(command("git", "show", f"{revision}:contracts/external-version.json"))["version"]
                semver(version)
            elif tagged and tagged[1] == component:
                version = tagged[2]
            else:
                version = max(manifest[component], key=semver)
            base = version
            previous = history[component].get(version)
            if previous and previous["revision"] != revision and not (tagged and tagged[1] == component):
                version += f"-candidate.{revision[:12]}"
            row = (dict(version=version, revision=revision, image=image, postgres_revision=revision)
                   if component == "backend" else client(component, version, revision))
            current[component] = dict(row, base=base, candidate=True)
        for component in ACTORS:
            clients = history[component]
            backends = history["backend"]
            if component in changed:
                for b in backends.values():
                    add(current[component], b)
                if not backends:
                    notes.append(f"No published backend for {ACTORS[component]}; testing current pair.")
            if "backend" in changed:
                for c in clients.values():
                    add(c, current["backend"])
                if not clients:
                    notes.append(f"No published {ACTORS[component]} contract; testing current pair.")
            if ((component in changed and ("backend" in changed or not backends)) or
                ("backend" in changed and (not clients or component == "external"))):
                add(current[component], current["backend"])
    # Actions allows 256 jobs per matrix. Group by actor to share toolchain setup;
    # each pair in a shard still runs with its own client revision and clean stand.
    runnable = defaultdict(list)
    for pair in pairs.values():
        if not pair.get("reason"):
            runnable[pair["actor"]].append(pair)
    count = sum(map(len, runnable.values()))
    capacity = 256 - max(0, len(runnable) - 1)
    size = 1 if count <= 256 else (count + capacity - 1) // capacity
    for actor, entries in runnable.items():
        for i, pair in enumerate(entries):
            pair["shard"] = f"{actor}-{i // size}"
    return dict(schema=1, history_note=" ".join(notes), pairs=list(pairs.values()))


def outputs(result):
    if not os.getenv("GITHUB_OUTPUT"):
        return
    shards = {}
    for pair in result["pairs"]:
        if "shard" in pair:
            shard = shards.setdefault(pair["shard"], dict(id=pair["shard"], actor=pair["actor"], backend_candidate=False))
            if pair["backend_candidate"]:
                shard["backend_candidate"] = True
    with open(os.environ["GITHUB_OUTPUT"], "a") as out:
        print("shards=" + json.dumps({"include": list(shards.values())}, separators=(",", ":")), file=out)
        print("has_pairs=" + str(bool(shards)).lower(), file=out)
        print("needs_candidate=" + str(any(s["backend_candidate"] for s in shards.values())).lower(), file=out)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    matrix = commands.add_parser("matrix")
    matrix.add_argument("--output", required=True, type=Path)
    matrix.add_argument("--component", choices=[*COMPONENTS, "all", ""])
    matrix.add_argument("--published", action="store_true")
    matrix.add_argument("--image", default="")
    pin = commands.add_parser("pin")
    pin.add_argument("--plan", dest="output", required=True, type=Path)
    pin.add_argument("--image", required=True)
    args = parser.parse_args()
    if (args.command == "pin" or args.image) and not IMAGE.fullmatch(args.image):
        parser.error("Expected an immutable image reference")
    if args.command == "matrix":
        changed = set() if args.published else changes(args.component)
        history = releases(os.environ["GITHUB_REPOSITORY"]) if changed or args.published else {}
        result = plan(history, load(), command("git", "rev-parse", "HEAD"), changed,
                      os.getenv("GITHUB_REF_NAME", ""), args.image, args.published)
    else:
        result = json.loads(args.output.read_text())
        for pair in result["pairs"]:
            if pair["backend_candidate"]:
                pair["image"] = args.image
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(result, indent=2) + "\n")
    outputs(result)


if __name__ == "__main__":
    main()
