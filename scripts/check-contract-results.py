"""Validate the scenario report for one consumer, protocol and version pair."""

import argparse
import json
import os
import re
import sys
from collections import Counter, defaultdict
from pathlib import Path


CELLS = {
    ("SmsAgent", "REST"), ("SmsAgent", "WS"), ("Panel", "REST"),
    ("Panel", "SSE"), ("External", "REST"), ("External", "WebHook"),
}


def index(records):
    if not isinstance(records, list) or not records:
        raise ValueError("Expected a nonempty array of scenarios")
    indexed = {}
    for record in records:
        if not isinstance(record, dict):
            raise ValueError("Expected a scenario object")
        key = record.get("id")
        if not isinstance(key, str) or not key.strip() or key in indexed:
            raise ValueError(f"Missing or duplicate scenario ID: {key!r}")
        indexed[key] = record
    return indexed


def validate_catalog(records):
    indexed = index(records)
    cells = set()
    for key, row in indexed.items():
        cell = (row.get("actor"), row.get("protocol"))
        if cell not in CELLS:
            raise ValueError(f"{key}: unknown cell {cell}")
        cells.add(cell)
        directions = row.get("directions")
        if not isinstance(directions, list) or not directions or any(
            direction not in ("input", "output") for direction in directions
        ) or len(set(directions)) != len(directions):
            raise ValueError(f"{key}: invalid directions")
        for field in ("operation", "state", "expect"):
            if not isinstance(row.get(field), str) or not row[field].strip():
                raise ValueError(f"{key}: missing {field}")
        if cell[1] == "REST" and not (
            type(row.get("status")) is int and 100 <= row["status"] <= 599
        ):
            raise ValueError(f"{key}: invalid HTTP status")
    if cells != CELLS:
        raise ValueError(f"Missing catalog cells: {sorted(CELLS - cells)}")


def verify_results(required, results):
    expected = index(required)
    actual = index(results)
    missing = expected.keys() - actual.keys()
    unexpected = actual.keys() - expected.keys()
    failures = [key for key, row in actual.items() if row.get("result") != "passed"]
    if missing or unexpected or failures:
        raise ValueError(
            f"Missing: {sorted(missing)}, unexpected: {sorted(unexpected)}, "
            f"failed or unverified: {sorted(failures)}"
        )


IDENTITY = ("id", "actor", "client_version", "backend_version", "client_sha", "backend_sha", "image")


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


def validate_plan(plan):
    if not isinstance(plan, dict) or type(plan.get("schema")) is not int or plan["schema"] != 1:
        raise ValueError("Unsupported compatibility plan")
    if not isinstance(plan.get("pairs"), list):
        raise ValueError("Missing planned pairs")
    ids, versions = set(), set()
    for pair in plan["pairs"]:
        if not isinstance(pair, dict) or not isinstance(pair.get("id"), str) or not re.fullmatch(r"[A-Za-z0-9_.-]+", pair["id"]):
            raise ValueError("Invalid pair ID")
        if not all(isinstance(pair.get(key), str) and pair[key].strip() for key in ("actor", "client_version", "backend_version")):
            raise ValueError(f"{pair['id']}: missing actor or version")
        if pair["actor"] not in {actor for actor, _ in CELLS} or type(pair.get("required")) is not bool:
            raise ValueError(f"{pair['id']}: invalid actor or support declaration")
        versions_key = tuple(pair[key] for key in ("actor", "client_version", "backend_version"))
        if pair["id"] in ids or versions_key in versions:
            raise ValueError(f"{pair['id']}: duplicate pair in plan")
        ids.add(pair["id"])
        versions.add(versions_key)


def observation_status(row):
    result = row.get("result")
    if result == "passed":
        return "passed", ""
    if result == "mismatch":
        if (isinstance(row.get("operation"), str) and row["operation"].strip()
                and all(key in row for key in ("expected", "actual"))
                and json.dumps(row["expected"], sort_keys=True) != json.dumps(row["actual"], sort_keys=True)):
            return "mismatch", ""
        return "unverified", "Mismatch lacks an executed operation and distinct expected and actual results"
    return "unverified", str(row.get("reason") or f"Incomplete observation ({result})")


def summarize_pair(pair, paths, run_url):
    reasons = []
    observations = []
    mismatch = False
    if pair.get("reason"):
        reasons.append(str(pair["reason"]))
    try:
        expected = index(pair.get("scenarios"))
        protocols = {protocol for actor, protocol in CELLS if actor == pair["actor"]}
        if any(row.get("protocol") not in protocols for row in expected.values()):
            raise ValueError("Invalid protocol in scenario catalog")
        if protocols != {row["protocol"] for row in expected.values()}:
            reasons.append("Catalog lacks required protocols")
        for field in ("client_sha", "backend_sha"):
            if not re.fullmatch(r"[0-9a-f]{40}", pair.get(field) or ""):
                raise ValueError(f"Missing or invalid {field}")
        if not re.fullmatch(r"[^\s@]+@sha256:[0-9a-f]{64}", pair.get("image") or ""):
            raise ValueError("Missing immutable backend image")
        if len(paths) != 1:
            raise ValueError("Missing report" if not paths else "Multiple reports for this pair")
        report = read_json(paths[0])
        if not isinstance(report, dict) or type(report.get("schema")) is not int or report["schema"] != 1:
            raise ValueError("Unsupported pair report")
        if any(report.get(key) != pair[key] for key in IDENTITY):
            raise ValueError("Report build or version differs from planned pair")
        if report.get("reason"):
            reasons.append(str(report["reason"]))
        rows = report.get("observations")
        if not isinstance(rows, list):
            raise ValueError("Missing observations array")
        seen = Counter()
        for row in rows:
            if not isinstance(row, dict) or not isinstance(row.get("id"), str):
                reasons.append("Malformed observation")
                continue
            key = row["id"]
            if key not in expected:
                reasons.append(f"Unknown scenario: {key}")
                continue
            seen[key] += 1
            status, reason = observation_status(row)
            observations.append({**row, "protocol": expected[key]["protocol"], "result": status})
            if reason:
                reasons.append(f"{key}: {reason}")
            if status == "mismatch":
                mismatch = True
        for key in expected:
            if not seen[key]:
                reasons.append(f"Missing scenario: {expected[key]['protocol']} / {key}")
            elif seen[key] > 1:
                reasons.append(f"Duplicate scenario: {key}")
    except (ValueError, OSError, TypeError) as exc:
        reasons.append(str(exc))
    status = "incompatible" if mismatch else "unverified" if reasons else "compatible"
    return {**pair, "status": status, "observations": observations, "reasons": reasons, "run_url": run_url}


def markdown_text(value):
    return " ".join(str(value).splitlines()).replace("&", "&amp;").replace("<", "&lt;").replace("|", "&#124;")


def summarize(args):
    plan = read_json(args.plan)
    validate_plan(plan)
    reports = defaultdict(list)
    for path in args.reports.rglob("*.json"):
        reports[path.stem].append(path)
    run_url = args.run_url
    if not run_url and os.getenv("GITHUB_RUN_ID"):
        run_url = f"{os.environ.get('GITHUB_SERVER_URL', 'https://github.com')}/{os.environ['GITHUB_REPOSITORY']}/actions/runs/{os.environ['GITHUB_RUN_ID']}"
    pairs = [summarize_pair(pair, reports[pair["id"]], run_url) for pair in plan["pairs"]]
    summary = {"schema": 1, "run_url": run_url, "history_note": plan.get("history_note", ""), "pairs": pairs}
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(summary, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    lines = ["## Release compatibility", "", markdown_text(summary["history_note"]), "",
             "| Client | Version | Backend | Required | Result |", "|---|---|---|---|---|"]
    for pair in pairs:
        fields = ("actor", "client_version", "backend_version", "required", "status")
        lines.append("| " + " | ".join(markdown_text(pair[key]) for key in fields) + " |")
    for pair in pairs:
        lines.extend(["", f"### {markdown_text(pair['actor'])} {markdown_text(pair['client_version'])} / backend {markdown_text(pair['backend_version'])}", ""])
        for row in pair["observations"]:
            detail = ""
            if row["result"] == "mismatch":
                detail = f" ({row['operation']}, expected {row['expected']!r}, actual {row['actual']!r})"
            lines.append("- " + markdown_text(f"{row['protocol']} / {row['id']}: {row['result']}{detail}"))
        for reason in pair["reasons"]:
            lines.append("- " + markdown_text(reason))
    markdown = "\n".join(lines) + "\n"
    print(markdown)
    if os.getenv("GITHUB_STEP_SUMMARY"):
        with open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf-8") as output:
            # GitHub limits each step summary to 1 MiB. Keep the full report in JSON.
            encoded = markdown.encode()
            if len(encoded) > 1_000_000:
                markdown = encoded[:1_000_000].decode(errors="ignore") + "\n\nSee the JSON artifact for remaining scenarios.\n"
            output.write(markdown)
    return int(any(pair["required"] and pair["status"] != "compatible" for pair in pairs))


def main():
    if sys.argv[1:2] == ["summarize"]:
        parser = argparse.ArgumentParser(description="Summarize all planned compatibility pairs")
        for name in ("plan", "reports", "output"):
            parser.add_argument(f"--{name}", required=True, type=Path)
        parser.add_argument("--run-url", default="")
        try:
            sys.exit(summarize(parser.parse_args(sys.argv[2:])))
        except (ValueError, TypeError, OSError) as exc:
            parser.exit(1, f"{exc}\n")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--catalog", type=Path, default=Path(__file__).resolve().parents[1] / "contracts/catalog.json")
    parser.add_argument("--actor")
    parser.add_argument("--protocol")
    parser.add_argument("--results", type=Path, help="JSON array of {id, result} for one version pair")
    args = parser.parse_args()
    try:
        catalog = json.loads(args.catalog.read_text())
        validate_catalog(catalog)
        if any((args.actor, args.protocol, args.results)):
            if (args.actor, args.protocol) not in CELLS or not args.results:
                parser.error("Select a valid --actor and --protocol and supply --results")
            selected = [row for row in catalog if (row["actor"], row["protocol"]) == (args.actor, args.protocol)]
            verify_results(selected, json.loads(args.results.read_text()))
            print(f"Verified {len(selected)} scenarios for {args.actor}/{args.protocol}")
        else:
            print(f"Validated {len(catalog)} scenarios across {len(CELLS)} cells")
    except (ValueError, OSError, TypeError) as exc:
        parser.exit(1, f"{exc}\n")


if __name__ == "__main__":
    main()
