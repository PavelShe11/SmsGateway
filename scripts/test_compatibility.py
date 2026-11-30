import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import compatibility as compat


REV = "a" * 40
OLD = "b" * 40
IMAGE = "docker.io/test/backend@sha256:" + "a" * 64


def empty_history():
    return {component: {} for component in compat.COMPONENTS}


class PlannerTests(unittest.TestCase):
    def setUp(self):
        self.history = empty_history()
        supported = {"backend": {"min": "1.0.0", "maxExclusive": "2.0.0"}}
        self.manifest = {
            "android": {"1.0.0": supported}, "frontend": {"1.0.0": supported},
            "backend": {"1.0.0": {}, "2.0.0": {}},
        }

    def planned(self, changed, **kwargs):
        with patch.object(compat, "command", return_value='{"version":"1.0.0"}'), \
                patch.object(compat, "catalog", return_value=([{"id": "scenario", "protocol": "REST"}], "digest")):
            return compat.plan(self.history, self.manifest, REV, changed, **kwargs)

    def test_first_backend_checks_current_clients_once(self):
        result = self.planned({"android", "backend"}, tag="backend/v1.0.0")
        self.assertEqual({p["actor"] for p in result["pairs"]}, set(compat.ACTORS.values()))
        self.assertEqual(len(result["pairs"]), 3)
        self.assertTrue(all(p["backend_candidate"] and p["client_candidate"] for p in result["pairs"]))
        self.assertIn("No published", result["history_note"])

    def test_client_targets_all_servers_even_when_metadata_missing_or_unsupported(self):
        self.history["backend"] = {
            "1.0.0": {"version": "1.0.0", "revision": OLD, "reason": "missing release materials"},
            "2.0.0": {"version": "2.0.0", "revision": OLD, "image": IMAGE, "postgres_revision": OLD},
        }
        result = self.planned({"frontend"})
        pairs = {p["backend_version"]: p for p in result["pairs"]}
        self.assertEqual(set(pairs), {"1.0.0", "2.0.0"})
        self.assertTrue(pairs["1.0.0"]["required"])
        self.assertEqual(pairs["1.0.0"]["reason"], "missing release materials")
        self.assertFalse(pairs["2.0.0"]["required"])
        self.assertFalse(pairs["2.0.0"]["backend_candidate"])
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "output"
            with patch.dict(os.environ, GITHUB_OUTPUT=str(output)):
                compat.outputs(result)
            entries = dict(line.split("=", 1) for line in output.read_text().splitlines())
        self.assertEqual(len(json.loads(entries["shards"])["include"]), 1)
        self.assertEqual(entries["needs_candidate"], "false")

    def test_current_pair_and_released_client_with_same_version_stay_distinct(self):
        self.history["frontend"]["1.0.0"] = {
            "component": "frontend", "version": "1.0.0", "revision": OLD, "scenarios": [],
        }
        result = self.planned({"backend", "frontend"}, tag="backend/v1.0.0")
        panels = [p for p in result["pairs"] if p["actor"] == "Panel"]
        self.assertEqual(len(panels), 2)
        self.assertEqual({p["client_sha"] for p in panels}, {OLD, REV})
        self.assertTrue(all(p["required"] for p in panels))

    def test_reconciliation_only_includes_published_pairs(self):
        self.history["backend"]["1.0.0"] = {"version": "1.0.0", "revision": REV, "image": IMAGE}
        self.history["android"]["1.0.0"] = {"component": "android", "version": "1.0.0", "revision": OLD}
        result = self.planned(set(), published=True)
        self.assertEqual(len(result["pairs"]), 1)
        self.assertFalse(result["pairs"][0]["backend_candidate"])
        self.assertEqual(result["pairs"][0]["client_sha"], OLD)

    def test_large_release_history_fits_one_actions_matrix(self):
        for i in range(260):
            version = f"1.0.{i}"
            self.history["backend"][version] = {"version": version, "revision": OLD, "image": IMAGE}
        result = self.planned({"frontend", "android", "external"})
        shards = {}
        for pair in result["pairs"]:
            shards.setdefault(pair["shard"], set()).add(pair["actor"])
        self.assertEqual(len(result["pairs"]), 780)
        self.assertLessEqual(len(shards), 256)
        self.assertTrue(all(len(actors) == 1 for actors in shards.values()))

    def test_release_pages_and_drafts(self):
        def entry(tag, draft=False):
            return {"tag_name": tag, "draft": draft, "assets": [], "published_at": "", "id": 1}
        pages = [[entry("android/v1.0.0", True)], [entry("frontend/v1.0.0"), entry("other")]]
        with patch.object(compat, "command", side_effect=[json.dumps(pages), OLD]) as run:
            history = compat.releases("owner/repo")
        self.assertIn("--paginate", run.call_args_list[0].args)
        self.assertIn("no compatibility-input.json", history["frontend"]["1.0.0"]["reason"])
        self.assertFalse(history["android"])

    def test_diff_targets_only_affected_components(self):
        self.assertEqual(compat.changed_components(["docs/compatibility.md"]), set())
        self.assertEqual(compat.changed_components(["contracts/public/test_sms.py"]), {"external"})
        self.assertEqual(compat.changed_components(["scripts/contract-stand.sh"]), compat.COMPONENTS)

    def test_released_checksum_must_match_its_own_revision(self):
        with patch.object(compat, "catalog", return_value=([], "revision hash")) as read:
            row = compat.client("android", "1.0.0", OLD, {
                "actor": "SmsAgent", "catalog": compat.RELEASE_CATALOG, "catalog_sha256": "wrong",
            })
        read.assert_called_once_with(OLD, "SmsAgent", compat.RELEASE_CATALOG)
        self.assertIn("checksum", row["reason"])


if __name__ == "__main__":
    unittest.main()
