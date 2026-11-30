import importlib.util
import json
import os
from pathlib import Path
import tempfile
import unittest

from release import RESULTS, table

spec = importlib.util.spec_from_file_location("publication", Path(__file__).with_name("publish-compatibility.py"))
publication = importlib.util.module_from_spec(spec)
spec.loader.exec_module(publication)


class PublicationTest(unittest.TestCase):
    def test_replay_and_intersecting_releases(self):
        previous = Path.cwd()
        with tempfile.TemporaryDirectory() as directory:
            self.addCleanup(os.chdir, previous)
            os.chdir(directory)
            history = {"external": {}, "frontend": {}, "android": {"1.0.0": {"revision": "a"}},
                       "backend": {"1.2.0": {"revision": "b", "image": "repo@digest"}}}
            report = dict(actor="SmsAgent", client_version="1.0.0", backend_version="1.2.0",
                          client_sha="a", backend_sha="b", image="test@digest", status="compatible")
            path = RESULTS / "android/1.0.0/1.2.0.json"
            def publish(*reports):
                publication.update(history, [{"schema": 1, "pairs": reports}])
                return json.loads(path.read_text())["status"]
            self.assertEqual(publish(dict(report, client_sha="other")), "unverified")
            self.assertEqual(publish(report), "compatible")
            before = path.read_bytes()
            self.assertEqual(publish(), "compatible")
            self.assertEqual(path.read_bytes(), before)
            history["backend"]["1.10.0"] = {"revision": "c"}
            self.assertEqual(publish(), "compatible")
            self.assertLess(table().index("Backend 1.10"), table().index("Backend 1.2"))
            self.assertIn("Не проверено", table())
            self.assertEqual(publish(dict(report, status="incompatible")), "incompatible")
