"""Validate the scenario report for one consumer, protocol and version pair."""

import argparse
import json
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


def main():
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
