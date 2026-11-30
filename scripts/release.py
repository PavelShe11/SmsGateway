#!/usr/bin/env python3
import json
import os
from pathlib import Path
import re
import subprocess
import sys

VERSION = re.compile(r"([1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")
COMPONENTS = ("backend", "android", "frontend")


def require(condition, message):
    if not condition:
        raise ValueError(message)


def semver(value):
    require(isinstance(value, str) and VERSION.fullmatch(value),
            f"Invalid stable version: {value!r}")
    return tuple(map(int, value.split(".")))


def load():
    data = json.loads(Path("release/versions.json").read_text())
    require(isinstance(data, dict), "Expected a JSON object")
    for component in COMPONENTS:
        require(component in data, f"Missing required field: {component}")
    require(set(data) == set(COMPONENTS), "Unexpected component in manifest")
    for component, versions in data.items():
        require(isinstance(versions, dict) and versions, f"Empty or invalid history: {component}")
        for version in versions:
            location = f"{component}/{version}"
            require(VERSION.fullmatch(version), f"Invalid stable version: {location}")
            entry = versions[version]
            require(isinstance(entry, dict), f"Expected an object: {location}")
            require(isinstance(entry.get("changes"), str) and entry["changes"].strip(),
                    f"Expected non-empty string: {location}.changes")
            if component == "backend":
                continue
            bounds = entry.get("backend")
            if "backend" in entry:
                require(isinstance(bounds, dict), f"Expected an object: {location}.backend")
                for field in ("min", "maxExclusive"):
                    value = bounds.get(field)
                    require(isinstance(value, str) and VERSION.fullmatch(value),
                            f"Expected stable version: {location}.backend.{field}")
                low, high = semver(bounds["min"]), semver(bounds["maxExclusive"])
                require(low < high, f"Empty backend range: {location}.backend")
                require(bounds["min"] in data["backend"], f"Unknown backend version: {location}.backend.min")
            observations = entry.get("tested", [])
            require(isinstance(observations, list), f"Expected a list: {location}.tested")
            for index, tested in enumerate(observations):
                observation = f"{location}.tested[{index}]"
                require(isinstance(tested, dict), f"Expected an object: {observation}")
                version_tested = tested.get("backend")
                require(isinstance(version_tested, str) and version_tested in data["backend"],
                        f"Expected a known backend version: {observation}.backend")
                if bounds is not None:
                    require(low <= semver(version_tested) < high,
                            f"Version outside declared range: {observation}.backend")
                evidence = tested.get("evidence")
                require(isinstance(evidence, str) and evidence.startswith("https://"),
                        f"Expected HTTPS URL: {observation}.evidence")
    return data


def backend_range(entry):
    bounds = entry.get("backend")
    return (f'>={bounds["min"]} <{bounds["maxExclusive"]}' if bounds else "—")


RESULTS = Path("docs/compatibility-results")
ACTORS = {"SmsAgent": "android", "Panel": "frontend", "External": "external"}
STATUS = {"compatible": "Совместимо", "incompatible": "Несовместимо", "unverified": "Не проверено"}


def published_versions():
    index = RESULTS / "versions.json"
    return json.loads(index.read_text()) if index.exists() else {}


def table():
    history = published_versions()
    backends = sorted(history.get("backend", {}), key=semver, reverse=True)
    rows = ["# Совместимость релизов", "",
            "Статус относится к конкретной паре сборок. Откройте ячейку, чтобы увидеть результаты сценариев."]
    for actor, component in ACTORS.items():
        title = {"Panel": "Веб-панель", "External": "Контракт внешней системы"}.get(actor, actor)
        rows.extend(["", f"## {title}", ""])
        clients = sorted(history.get(component, {}), key=semver, reverse=True)
        if not clients or not backends:
            rows.append("Опубликованных пар пока нет.")
            continue
        rows.extend(["| " + " | ".join([title] + ["Backend " + v for v in backends]) + " |",
                     "|" + "---|" * (len(backends) + 1)])
        for client in clients:
            cells = [client]
            for backend in backends:
                path = RESULTS / component / client / (backend + ".json")
                report = json.loads(path.read_text())
                cells.append(f"[{STATUS[report['status']]}]({path.relative_to(RESULTS.parent)})")
            rows.append("| " + " | ".join(cells) + " |")
    return "\n".join(rows) + "\n"


def metadata(data, tag):
    match = re.fullmatch(r"(android|backend|frontend)/v(.+)", tag)
    require(match, "Expected <component>/vX.Y.Z")
    component, version = match.groups()
    semver(version)
    require(version in data[component], "Tag has no release manifest entry")
    entry = data[component][version]
    revision = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
    image = ""
    if component != "android":
        namespace = os.environ.get("DOCKERHUB_NAMESPACE", "")
        require(re.fullmatch(r"[a-z0-9][a-z0-9_-]*", namespace), "Invalid Docker Hub namespace")
        image = f"docker.io/{namespace}/sms-gateway-{component}:{version}"
    return dict(component=component, version=version, tag=tag, revision=revision,
                repository=os.environ["GITHUB_REPOSITORY"], image=image,
                version_code="", entry=entry)


def changed_releases(published, current):
    releases = []
    for component in COMPONENTS:
        version = max(current[component], key=semver)
        if semver(version) > published.get(component, (0, 0, 0)):
            releases.append(dict(component=component, release_id=f"{component}/v{version}"))
    return releases


def latest_published(pages):
    latest = {}
    for page in pages:
        for release in page:
            if release["draft"]:
                continue
            match = re.fullmatch(r"(android|backend|frontend)/v(.+)", release["tag_name"])
            if match and VERSION.fullmatch(match[2]):
                component, version = match.groups()
                latest[component] = max(latest.get(component, (0, 0, 0)), semver(version))
    return latest


def read_published():
    pages = json.loads(subprocess.check_output([
        "gh", "api", "--paginate", "--slurp",
        f'repos/{os.environ["GITHUB_REPOSITORY"]}/releases?per_page=100',
    ], text=True))
    return latest_published(pages)


def validate_version_changes(previous, current, published):
    for component in COMPONENTS:
        old = previous.get(component, {})
        require(old.keys() <= current[component].keys(),
                f"Cannot remove versions for {component}")
        for version in current[component].keys() - old.keys():
            require(semver(version) > published.get(component, (0, 0, 0)),
                    f"{component} {version} must be higher than the published version")


def check_version_changes(data, published=None):
    base = os.environ["BASE_SHA"]
    path = "release/versions.json"
    exists = base != "0" * 40 and subprocess.check_output(
        ["git", "ls-tree", base, "--", path], text=True)
    previous = json.loads(subprocess.check_output(
        ["git", "show", f"{base}:{path}"], text=True)) if exists else {}
    if previous != data:
        require(os.environ["TARGET_BRANCH"] == "master",
                "Version manifest changes must target master")
        validate_version_changes(previous, data, read_published() if published is None else published)


def main():
    data = load()
    mode = sys.argv[1]
    if mode == "check":
        print("Release manifest valid")
    elif mode == "table":
        print(table(), end="")
    elif mode == "check-versions":
        check_version_changes(data)
    elif mode == "changes":
        published = read_published()
        check_version_changes(data, published)
        releases = changed_releases(published, data)
        with open(os.environ["GITHUB_OUTPUT"], "a") as output:
            output.write(f"matrix={json.dumps(dict(include=releases))}\n")
            output.write(f"has_releases={str(bool(releases)).lower()}\n")
    elif mode == "metadata":
        result = metadata(data, os.environ["RELEASE_ID"])
        Path(".release").mkdir(exist_ok=True)
        Path(".release/meta.json").write_text(json.dumps(result, indent=2) + "\n")
        with open(os.environ["GITHUB_OUTPUT"], "a") as output:
            for key in ("component", "version", "image", "version_code"):
                output.write(f"{key}={result[key]}\n")
    else:
        raise ValueError(f"Unknown command: {mode}")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        sys.exit(f"Release error: {error}")
