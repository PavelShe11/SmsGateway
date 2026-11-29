import os
from pathlib import Path
import subprocess
import tempfile
import unittest


class ContractBackendRetryTests(unittest.TestCase):
    def run_build(self, result):
        root = Path(__file__).resolve().parents[1]
        with tempfile.TemporaryDirectory() as directory:
            sandbox = Path(directory)
            def fake(name, content):
                path = sandbox / name
                path.write_text("#!/bin/sh\n" + content)
                path.chmod(0o755)
            fake("skopeo", """
echo "$*" >> "$BUILD_TEST_LOG"
case "$2" in
  --format) case "$REGISTRY" in
              found) echo "sha256:$(printf '%064d' 0)";;
              absent) echo 'manifest unknown' >&2; exit 1;;
              *) echo 'unauthorized' >&2; exit 1;;
            esac;;
  --config) echo '{}' ;;
esac
""")
            fake("jq", 'cat >/dev/null')
            fake("docker", 'echo "$*" >> "$BUILD_TEST_LOG"')
            log = sandbox / "commands"
            process = subprocess.run(
                ["bash", str(root / "scripts/build-contract-backend.sh"), "candidate.tar"],
                capture_output=True, text=True, cwd=root, env=dict(
                    os.environ, PATH=directory + os.pathsep + os.environ["PATH"],
                    BUILD_TEST_LOG=str(log), REGISTRY=result, GITHUB_REPOSITORY="test/smsgateway",
                    GITHUB_REF="refs/tags/backend/v1.0.0", DOCKERHUB_NAMESPACE="test",
                ),
            )
            return process.returncode, log.read_text()

    def test_existing_release_reuses_digest_without_rebuilding(self):
        status, steps = self.run_build("found")
        self.assertEqual(status, 0)
        self.assertIn("copy --preserve-digests docker://docker.io/test/sms-gateway-backend@sha256:", steps)
        self.assertNotIn("buildx build", steps)

    def test_registry_lookup_failure_aborts_without_rebuilding(self):
        status, steps = self.run_build("offline")
        self.assertNotEqual(status, 0)
        self.assertNotIn("buildx build", steps)

    def test_absent_release_tag_builds_the_oci_candidate(self):
        status, steps = self.run_build("absent")
        self.assertEqual(status, 0)
        self.assertIn("org.opencontainers.image.version=1.0.0", steps)
        self.assertIn("type=oci,dest=candidate.tar", steps)


if __name__ == "__main__":
    unittest.main()
