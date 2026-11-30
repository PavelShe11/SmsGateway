import unittest

from release import changed_releases, latest_published


class ReleaseChangesTest(unittest.TestCase):
    def test_selects_newer_versions_and_ignores_drafts(self):
        published = latest_published([
            [dict(tag_name="backend/v1.10.0", draft=False),
             dict(tag_name="android/v2.0.0", draft=True)],
            [dict(tag_name="backend/v1.9.0", draft=False),
             dict(tag_name="frontend/v1.0.0", draft=False)],
        ])
        current = {
            "backend": {"1.9.0": {}},
            "android": {"1.0.0": {}, "2.0.0": {}},
            "frontend": {"1.0.0": {"changes": "Updated notes"}},
        }
        self.assertEqual(changed_releases(published, current), [
            {"component": "android", "release_id": "android/v2.0.0"},
        ])
        published["android"] = (2, 0, 0)
        self.assertEqual(changed_releases(published, current), [])


class VersionValidationTest(unittest.TestCase):
    def test_existing_versions_are_allowed_but_new_versions_must_exceed_published(self):
        from release import COMPONENTS, validate_version_changes

        previous = {component: {"1.0.0": {}} for component in COMPONENTS}
        published = {"backend": (1, 2, 0)}
        validate_version_changes(previous, previous, published)
        for version in ("1.1.0", "1.2.0"):
            current = dict(previous, backend={"1.0.0": {}, version: {}})
            with self.assertRaisesRegex(ValueError, "must be higher"):
                validate_version_changes(previous, current, published)
        validate_version_changes(previous, dict(previous, backend={"1.0.0": {}, "1.2.1": {}}), published)
