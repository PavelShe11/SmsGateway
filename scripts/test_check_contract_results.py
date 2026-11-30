import contextlib
import importlib.util
import io
import json
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("check_results", Path(__file__).with_name("check-contract-results.py"))
checker = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checker)


class PairResultsTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        self.reports = self.root / "reports"
        self.reports.mkdir()
        self.pair = {
            "id": "panel-1", "actor": "Panel", "client_version": "1.0.0", "backend_version": "2.0.0",
            "client_sha": "a" * 40, "backend_sha": "b" * 40, "image": "org/backend@sha256:" + "c" * 64,
            "required": True, "scenarios": [{"id": "login", "protocol": "REST"}, {"id": "events", "protocol": "SSE"}],
        }
        self.passed = [{"id": "login", "result": "passed"}, {"id": "events", "result": "passed"}]
        self.args = SimpleNamespace(plan=self.root / "plan.json", reports=self.reports,
                                    output=self.root / "summary.json", run_url="https://example.org/run/1")
        self.write_plan([self.pair])

    def write_plan(self, pairs):
        self.args.plan.write_text(json.dumps({"schema": 1, "pairs": pairs}))

    def report(self, rows, **changes):
        identity = {key: self.pair[key] for key in checker.IDENTITY}
        report = {**identity, "schema": 1, "observations": rows, **changes}
        (self.reports / "panel-1.json").write_text(json.dumps(report))

    def collect(self):
        with patch.dict("os.environ", {"GITHUB_STEP_SUMMARY": str(self.root / "step.md")}), contextlib.redirect_stdout(io.StringIO()):
            code = checker.summarize(self.args)
        return code, json.loads(self.args.output.read_text())["pairs"]

    def test_success_and_missing_pair_evaluated_together(self):
        self.report(self.passed)
        other = {**self.pair, "id": "panel-2", "backend_version": "3.0.0", "required": False}
        self.write_plan([other, self.pair])
        code, pairs = self.collect()
        self.assertEqual(0, code)
        self.assertEqual(["unverified", "compatible"], [pair["status"] for pair in pairs])
        self.assertIn("Missing report", pairs[0]["reasons"])
        self.assertIn("SSE / events", (self.root / "step.md").read_text())

    def test_executed_mismatch_overrides_missing_scenario(self):
        self.report([{"id": "login", "result": "mismatch", "operation": "GET /me", "expected": 503, "actual": 401}])
        code, pairs = self.collect()
        self.assertEqual((1, "incompatible"), (code, pairs[0]["status"]))
        self.assertIn("actual 401", (self.root / "step.md").read_text())

    def test_incomplete_reports_block_supported_pair(self):
        for rows in (
            self.passed[:1],
            self.passed + [{"id": "extra", "result": "passed"}],
            self.passed * 2,
            [{"id": "login", "result": "mismatch", "expected": 503, "actual": 401}],
            [{"id": "login", "result": "skipped", "reason": "fixture unavailable"}],
        ):
            with self.subTest(rows=rows):
                self.report(rows)
                code, pairs = self.collect()
                self.assertEqual((1, "unverified"), (code, pairs[0]["status"]))

    def test_only_exact_build_and_valid_json_can_meet_gate(self):
        self.report(self.passed, client_sha="c" * 40)
        self.assertEqual("unverified", self.collect()[1][0]["status"])
        (self.reports / "panel-1.json").write_text("partial")
        self.assertEqual("unverified", self.collect()[1][0]["status"])


if __name__ == "__main__":
    unittest.main()
