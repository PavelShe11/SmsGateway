#!/usr/bin/env python3
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
from urllib.parse import quote

from release import backend_range, load, require, semver

PAYLOAD = Path("dist-release")


def gh(*args):
    return subprocess.check_output(["gh", *args], text=True)


def release_info(meta):
    endpoint = f'repos/{meta["repository"]}/releases/tags/{quote(meta["tag"], safe="")}'
    result = subprocess.run(["gh", "api", endpoint], text=True, capture_output=True)
    if result.returncode:
        if "(HTTP 404)" in result.stderr:
            return None
        raise RuntimeError(result.stderr)
    return json.loads(result.stdout)


def upload_missing(meta, path):
    info = release_info(meta)
    names = {asset["name"] for asset in info["assets"]}
    if path.name in names:
        Path(".release/existing").mkdir(parents=True, exist_ok=True)
        existing = Path(".release/existing") / path.name
        existing.unlink(missing_ok=True)
        gh("release", "download", meta["tag"], "--pattern", path.name,
           "--dir", str(existing.parent))
        require(existing.read_bytes() == path.read_bytes(),
                f"Refusing to replace existing asset: {path.name}")
    else:
        gh("release", "upload", meta["tag"], str(path))


def record_from(info):
    assets = [a for a in info["assets"] if a["name"] == "release.json"]
    require(len(assets) == 1, "Missing or duplicate release.json")
    return json.loads(gh("api", assets[0]["url"], "-H", "Accept: application/octet-stream"))


def same_release(expected, record):
    require(dict(record, version_code="") == dict(expected, version_code=""),
            "Release provenance mismatch")
    code = record["version_code"]
    require(type(code) is int and 0 < code <= 2100000000, "Invalid allocated code")


def counter(*args):
    token = os.environ.get("COUNTER_TOKEN", "")
    require(token, "Missing PAT_TOKEN for repository Variables API")
    endpoint = f'repos/{os.environ["GITHUB_REPOSITORY"]}/actions/variables/VERSION_CODE'
    return subprocess.check_output(["gh", "api", endpoint, *args], text=True,
                                   env=dict(os.environ, GH_TOKEN=token))


def current_code():
    value = json.loads(counter())["value"]
    require(re.fullmatch(r"0|[1-9][0-9]*", value), "Invalid VERSION_CODE variable")
    return int(value)


def draft(meta):
    verify_release_ref(meta)
    info = release_info(meta)
    if info is None:
        gh("release", "create", meta["tag"], "--target", meta["revision"], "--draft",
           "--title", f'{meta["component"]} {meta["version"]}',
           "--notes", "Публикация не завершена. Артефакты ещё не готовы.")
        info = release_info(meta)
    return info


def verify_release_ref(meta):
    ref = f'refs/tags/{meta["tag"]}'
    tags = subprocess.check_output(["git", "tag", "--list", meta["tag"]], text=True)
    if tags.strip():
        revision = subprocess.check_output(["git", "rev-parse", f"{ref}^{{commit}}"], text=True)
        require(revision.strip() == meta["revision"], "Release tag points to another commit")


def write_record(meta):
    PAYLOAD.mkdir(exist_ok=True)
    path = PAYLOAD / "release.json"
    path.write_text(json.dumps(meta, sort_keys=True, indent=2) + "\n")
    return path


def reserve():
    meta = json.loads(Path(".release/meta.json").read_text())
    require(meta["component"] == "android", "Only Android uses VERSION_CODE")
    info = draft(meta)
    names = {a["name"] for a in info["assets"]}
    require(not names or "release.json" in names, "Assets exist without provenance")
    old = record_from(info) if "release.json" in names else None
    if old:
        same_release(meta, old)
    # Любой APK в draft уже мог быть скачан: его код считается использованным.
    pages = json.loads(gh("api", "--paginate", "--slurp",
                         f'repos/{meta["repository"]}/releases?per_page=100'))
    used = []
    for page in pages:
        for other in page:
            if not other["tag_name"].startswith("android/v"):
                continue
            if any(a["name"] == "app.apk" for a in other["assets"]):
                entry = record_from(other)
                require(type(entry["version_code"]) is int, "Invalid used versionCode")
                used.append(entry)
    current = current_code()
    high = max((entry["version_code"] for entry in used), default=0)
    require(current >= high, "VERSION_CODE is below an already distributed APK")
    reused_apk = "app.apk" in names
    if reused_apk:
        code = old["version_code"]
    else:
        for entry in used:
            require(semver(meta["version"]) > semver(entry["version"]),
                    "New Android version must exceed every distributed version")
        # Переиспользуем только ещё не использованное текущее резервирование тега.
        if old and old["version_code"] == current and current > high:
            code = current
        else:
            require(info["draft"], "Cannot replace allocation of a published release")
            require(names <= {"release.json"}, "Cannot replace allocation with other assets")
            if old:
                gh("release", "delete-asset", meta["tag"], "release.json", "--yes")
            code = current + 1
            require(code <= 2100000000, "Android versionCode limit reached")
            counter("-X", "PATCH", "-f", f"value={code}")
    meta["version_code"] = code
    upload_missing(meta, write_record(meta))
    with open(os.environ["GITHUB_OUTPUT"], "a") as output:
        output.write(f"version_code={code}\nprevious_code={code - 1}\n")
        output.write(f"rollback_allowed={str(not reused_apk).lower()}\n")


def prepare():
    meta = json.loads(Path(".release/meta.json").read_text())
    info = draft(meta)
    names = {asset["name"] for asset in info["assets"]}
    if meta["component"] == "android":
        stored = record_from(info)
        same_release(meta, stored)
        require(stored["version_code"] == int(os.environ["ANDROID_VERSION_CODE"]),
                "Reservation does not match allocation job")
        meta = stored
        Path(".release/meta.json").write_text(json.dumps(meta, indent=2) + "\n")
    else:
        require("release.json" in names or not names, "Assets exist without provenance")
    upload_missing(meta, write_record(meta))
    reuse = meta["component"] == "android" and "app.apk" in names
    if reuse:
        gh("release", "download", meta["tag"], "--pattern", "app.apk", "--dir", str(PAYLOAD))
    with open(os.environ["GITHUB_OUTPUT"], "a") as output:
        output.write(f"reuse_apk={str(reuse).lower()}\n")


def restore_summary():
    meta = json.loads((PAYLOAD / "release.json").read_text())
    info = release_info(meta)
    if any(asset["name"] == "compatibility-summary.json" for asset in info["assets"]):
        gh("release", "download", meta["tag"], "--pattern", "compatibility-summary.json",
           "--dir", str(PAYLOAD), "--clobber")


def checkpoint_apk():
    meta = json.loads((PAYLOAD / "release.json").read_text())
    require(meta["component"] == "android", "Expected Android payload")
    upload_missing(meta, PAYLOAD / "app.apk")


def rollback():
    meta = json.loads(Path(".release/meta.json").read_text())
    expected = int(os.environ["ALLOCATED_CODE"])
    previous = int(os.environ["PREVIOUS_CODE"])
    require(meta["component"] == "android" and expected == previous + 1,
            "Invalid rollback allocation")
    info = release_info(meta)
    # Нет подтверждения отсутствия APK — ничего не освобождаем.
    if info is None or not info["draft"]:
        print("Rollback skipped: release absent or published")
        return
    names = {a["name"] for a in info["assets"]}
    if names != {"release.json"}:
        print("Rollback skipped: APK/other assets exist or allocation absent")
        return
    stored = record_from(info)
    same_release(meta, stored)
    if stored["version_code"] != expected or current_code() != expected:
        print("Rollback skipped: allocation/counter changed")
        return
    # Удаляется только временная запись резервирования, никогда не APK.
    gh("release", "delete-asset", meta["tag"], "release.json", "--yes")
    require(current_code() == expected, "Counter changed during rollback; decrement skipped")
    counter("-X", "PATCH", "-f", f"value={previous}")
    print(f"Unused VERSION_CODE rolled back: {expected} -> {previous}")



def client_materials(actor):
    catalog = Path("contracts/release-scenarios.json")
    scenarios = [row for row in json.loads(catalog.read_text()) if row["actor"] == actor]
    require(scenarios, f"Missing required scenarios for {actor}")
    canonical = json.dumps(sorted(scenarios, key=lambda row: row["id"]), sort_keys=True,
                           separators=(",", ":"), ensure_ascii=False).encode()
    return {"actor": actor, "catalog": str(catalog),
            "catalog_sha256": hashlib.sha256(canonical).hexdigest()}


def compatibility_input(meta):
    result = {key: meta[key] for key in ("component", "tag", "version", "revision")}
    result["schema_version"] = 1
    if meta["component"] != "backend":
        actor = {"android": "SmsAgent", "frontend": "Panel"}[meta["component"]]
        result["client"] = client_materials(actor)
        return result

    image = json.loads((PAYLOAD / "image.json").read_text())
    require(image["image"] == meta["image"] and
            re.fullmatch(r"sha256:[0-9a-f]{64}", image["digest"]) and
            image["pinned"] == image["image"].rsplit(":", 1)[0] + "@" + image["digest"],
            "Invalid immutable backend image")
    external = client_materials("External")
    version = json.loads(Path("contracts/external-version.json").read_text())["version"]
    semver(version)
    tracked = subprocess.check_output(["git", "ls-files", "-z", "--",
                                       "contracts/public", "contracts/webhook"])
    files = sorted(Path(os.fsdecode(name)) for name in tracked.split(b"\0")
                   if name and not name.endswith(b".pyc") and b"/__pycache__/" not in name)
    for folder in ("public", "webhook"):
        require(any(path.parts[1] == folder for path in files), f"Missing {folder} suite")
    fingerprints = [(str(path), hashlib.sha256(path.read_bytes()).hexdigest()) for path in files]
    fingerprints.append(("catalog", external["catalog_sha256"]))
    fingerprint = hashlib.sha256(json.dumps(fingerprints).encode()).hexdigest()
    external.update(version=version, revision=meta["revision"], materials_sha256=fingerprint)
    result.update(image=image["pinned"], postgres_revision=meta["revision"], external=external)
    return result


def prepare_materials():
    meta = json.loads((PAYLOAD / "release.json").read_text())
    revision = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
    require(meta["revision"] == revision, "Materials commit mismatch")
    (PAYLOAD / "compatibility-input.json").write_text(
        json.dumps(compatibility_input(meta), sort_keys=True, indent=2) + "\n")


def check_external_version(meta, external):
    pages = json.loads(gh("api", "--paginate", "--slurp",
                         f'repos/{meta["repository"]}/releases?per_page=100'))
    for page in pages:
        for release in page:
            if release["draft"] or not release["tag_name"].startswith("backend/v"):
                continue
            for asset in release["assets"]:
                if asset["name"] == "compatibility-input.json":
                    prior = json.loads(gh("api", asset["url"], "-H",
                                          "Accept: application/octet-stream"))["external"]
                    if prior["version"] == external["version"]:
                        require(prior["materials_sha256"] == external["materials_sha256"],
                                "External contract materials changed: increment its version")


def finish():
    meta = json.loads((PAYLOAD / "release.json").read_text())
    revision = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
    require(meta["revision"] == revision, "Payload commit mismatch")
    require(meta["repository"] == os.environ["GITHUB_REPOSITORY"], "Repository mismatch")
    require(meta["tag"] == os.environ["RELEASE_ID"], "Release identifier mismatch")
    verify_release_ref(meta)
    data = load()
    require(meta["entry"] == data[meta["component"]][meta["version"]], "Manifest mismatch")
    materials = json.loads((PAYLOAD / "compatibility-input.json").read_text())
    require(materials == compatibility_input(meta), "Compatibility materials mismatch")
    if meta["component"] == "backend":
        check_external_version(meta, materials["external"])
    require((PAYLOAD / "compatibility-summary.json").is_file(), "Missing release checks summary")
    notes = [f'# {meta["component"]} {meta["version"]}', "",
             meta["entry"]["changes"], "", f'Commit: `{revision}`',
             f'Backend: `{backend_range(meta["entry"])}`', ""]
    if meta["component"] == "android":
        require((PAYLOAD / "app.apk").is_file(), "Missing APK")
        notes += [f'versionCode: `{meta["version_code"]}`', ""]
    else:
        image = json.loads((PAYLOAD / "image.json").read_text())
        require(image["image"] == meta["image"], "Image mismatch")
        require(re.fullmatch(r"sha256:[0-9a-f]{64}", image["digest"]), "Invalid digest")
        require(image["pinned"] == meta["image"].rsplit(":", 1)[0] + "@" + image["digest"],
                "Pinned image mismatch")
        notes += [f'Image: `{image["image"]}`', f'Pinned: `{image["pinned"]}`', ""]
    notes += [f'[Совместимость релизов](https://github.com/{meta["repository"]}/blob/HEAD/docs/compatibility.md)']
    body = "\n".join(notes)
    Path(".release").mkdir(exist_ok=True)
    Path(".release/notes.md").write_text(body)
    paths = sorted(path for path in PAYLOAD.iterdir() if path.name != "SHA256SUMS")
    require(all(path.is_file() for path in paths), "Unexpected payload directory")
    (PAYLOAD / "SHA256SUMS").write_text("".join(
        f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n" for path in paths))
    # provenance уже существует; ни один asset не загружается с --clobber.
    for path in sorted(PAYLOAD.iterdir()):
        upload_missing(meta, path)
    info = release_info(meta)
    if info["draft"]:
        gh("release", "edit", meta["tag"], "--notes-file", ".release/notes.md",
           "--draft=false", "--latest=false")
    else:
        require(info["body"].strip() == body.strip(), "Published release notes differ")
    with open(os.environ["GITHUB_STEP_SUMMARY"], "a") as summary:
        summary.write(f'Release: {info["html_url"]}\n\n{body}\n')


if __name__ == "__main__":
    {"restore-summary": restore_summary, "reserve": reserve, "prepare": prepare, "checkpoint-apk": checkpoint_apk,
     "materials": prepare_materials, "finish": finish, "rollback": rollback}[sys.argv[1]]()
