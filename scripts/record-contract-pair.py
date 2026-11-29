"""Attach test observations to the exact pair scheduled by the planner."""
import argparse
import json
from pathlib import Path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ("plan", "observations", "output"):
        parser.add_argument("--" + key, required=True, type=Path)
    parser.add_argument("--id", required=True)
    parser.add_argument("--reason", default="")
    args = parser.parse_args()
    pair, = (p for p in json.loads(args.plan.read_text())["pairs"] if p["id"] == args.id)
    identity = ("id", "actor", "client_version", "backend_version", "client_sha", "backend_sha", "image")
    report = {key: pair[key] for key in identity}
    report.update(schema=1, observations=[], reason=args.reason)
    if args.observations.exists():
        for line in args.observations.read_text().splitlines():
            try:
                report["observations"].append(json.loads(line))
            except ValueError:
                report["reason"] += " Invalid observation JSON."
    args.output.mkdir(parents=True, exist_ok=True)
    (args.output / (args.id + ".json")).write_text(json.dumps(report) + "\n")


if __name__ == "__main__":
    main()
