import unittest
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch

from helpers import run_provider_scope_checks


class TestSTTProviderScope(unittest.TestCase):
    def test_provider_paths_and_ownership(self) -> None:
        accepted = [
            "bin/run-transformer-integration-tests.sh",
            "api/assistant-api/internal/transformer/tests/run_transformer_integration_tests_test.go",
            "api/assistant-api/internal/transformer/tests/integration/example/stt_integration_test.go",
            "api/assistant-api/internal/transformer/tests/testdata/integration_config.yaml.example",
            "api/assistant-api/internal/transformer/stt_transformer.go",
            "api/assistant-api/internal/transformer/transformer_test.go",
            "api/assistant-api/internal/transformer/README.md",
            "ui/src/providers/example/prisma-v3-languages.json",
            "ui/src/app/components/domain/providers/__tests__/speech-to-text-provider-runtime.test.ts",
        ]
        rejected = "api/assistant-api/internal/transformer/other/stt.go"
        with TemporaryDirectory() as hook_dir:
            caller = Path(hook_dir)
            with patch.dict("os.environ", GIT_DIR=str(caller / "repo"), GIT_INDEX_FILE=str(caller / "index")):
                checks = list(run_provider_scope_checks("stt-integration", accepted, rejected))
            self.assertEqual(list(caller.iterdir()), [], "the fixture modified the invoking repository")
        for engine, phase, result in checks:
            with self.subTest(engine=engine, phase=phase):
                if phase == "allowed":
                    self.assertEqual(result.returncode, 0, result.stderr)
                else:
                    self.assertEqual(result.returncode, 1)
                    self.assertIn(rejected, result.stderr)
