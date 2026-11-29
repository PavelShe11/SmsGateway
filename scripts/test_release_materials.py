import importlib.util
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch


spec = importlib.util.spec_from_file_location("publish_release", Path(__file__).with_name("publish-release.py"))
publish = importlib.util.module_from_spec(spec)
spec.loader.exec_module(publish)


class ReleaseMaterialsTest(unittest.TestCase):
    def test_client_uses_own_catalog(self):
        with patch.object(Path, "read_text", return_value=json.dumps([
            {"id": "a", "actor": "Panel"}, {"id": "b", "actor": "SmsAgent"}
        ])):
            panel = publish.client_materials("Panel")
            agent = publish.client_materials("SmsAgent")
        self.assertNotEqual(panel["catalog_sha256"], agent["catalog_sha256"])
        with patch.object(Path, "read_text", return_value='[{"actor":"Panel", "id":"a"}]'):
            self.assertEqual(publish.client_materials("Panel"), panel)

    def test_backend_requires_matching_immutable_image(self):
        meta = dict(component="backend", version="1.0.0", tag="backend/v1.0.0",
                    revision="abc", image="docker.io/test/backend:1.0.0")
        digest = "sha256:" + "1" * 64
        image = dict(image=meta["image"], digest=digest, pinned="docker.io/test/backend@" + digest)
        with tempfile.TemporaryDirectory() as directory, patch.object(publish, "PAYLOAD", Path(directory)):
            path = Path(directory) / "image.json"
            path.write_text(json.dumps(image))
            materials = publish.compatibility_input(meta)
            self.assertEqual(materials["image"], image["pinned"])
            self.assertEqual(materials["postgres_revision"], meta["revision"])
            self.assertEqual(materials["external"]["revision"], meta["revision"])
            path.write_text(json.dumps(dict(image, pinned=meta["image"])))
            with self.assertRaisesRegex(ValueError, "immutable backend image"):
                publish.compatibility_input(meta)

    def test_external_version_cannot_be_reused_for_changed_materials(self):
        releases = [[dict(draft=False, tag_name="backend/v1.0.0",
                          assets=[dict(name="compatibility-input.json", url="asset")])]]
        external = dict(version="1.0.0", materials_sha256="old", revision="abc")
        def validate(candidate):
            with patch.object(publish, "gh", side_effect=[
                json.dumps(releases), json.dumps(dict(external=external))
            ]):
                publish.check_external_version(dict(repository="test/test"), candidate)
        validate(dict(external, revision="def"))
        validate(dict(external, version="1.0.1", materials_sha256="new"))
        with self.assertRaisesRegex(ValueError, "increment its version"):
            validate(dict(external, materials_sha256="new"))
