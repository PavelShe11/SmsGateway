"""Restore published compatibility evidence and regenerate all three matrices."""
import argparse
import json
import os
from pathlib import Path

import compatibility
from release import ACTORS, RESULTS, STATUS, require, table


def write_json(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, indent=2, sort_keys=True, ensure_ascii=False) + "\n")


def update(history, summaries):
    versions = {name: {v: row["revision"] for v, row in releases.items()}
                for name, releases in history.items()}
    write_json(RESULTS / "versions.json", versions)
    candidates = {}
    for summary in summaries:
        require(summary.get("schema") == 1, "Unknown summary schema")
        for pair in summary["pairs"]:
            key = (pair["actor"], pair["client_version"], pair["backend_version"])
            candidates.setdefault(key, []).append(pair)
    for actor, component in ACTORS.items():
        for cv, client in history[component].items():
            for bv, server in history["backend"].items():
                path = RESULTS / component / cv / (bv + ".json")
                reports = candidates.get((actor, cv, bv), []).copy()
                if path.exists():
                    reports.insert(0, json.loads(path.read_text()))
                best = None
                for report in reports:
                    if (report.get("client_sha") != client["revision"] or
                            report.get("backend_sha") != server["revision"] or
                            report.get("image", "").split("@")[-1] != server.get("image", "").split("@")[-1]):
                        continue
                    require(report["status"] in STATUS, "Unknown pair status")
                    if best is None or (best["status"] == "unverified" and report["status"] != "unverified") or (
                            best["status"] == "compatible" and report["status"] == "incompatible"):
                        best = report
                if best is None:
                    best = dict(schema=1, actor=actor, client_version=cv, backend_version=bv,
                                client_sha=client["revision"], backend_sha=server["revision"],
                                image=server.get("image", ""), status="unverified", observations=[],
                                reasons=[client.get("reason") or server.get("reason") or
                                         "Для этой пары опубликованных сборок пока нет отчёта."])
                write_json(path, best)
    (RESULTS.parent / "compatibility.md").write_text(table())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("summaries", nargs="*", type=Path)
    args = parser.parse_args()
    repo = os.environ["GITHUB_REPOSITORY"]
    history = compatibility.releases(repo)
    summaries = [json.loads(p.read_text()) for p in args.summaries]
    pages = json.loads(compatibility.command("gh", "api", "--paginate", "--slurp",
                                             f"repos/{repo}/releases?per_page=100"))
    for page in pages:
        for release in page:
            if release["draft"] or not compatibility.TAG.fullmatch(release["tag_name"]):
                continue
            for asset in release["assets"]:
                if asset["name"] == "compatibility-summary.json":
                    summaries.append(json.loads(compatibility.command(
                        "gh", "api", "-H", "Accept: application/octet-stream",
                        f"repos/{repo}/releases/assets/{int(asset['id'])}")))
    update(history, summaries)


if __name__ == "__main__":
    main()
