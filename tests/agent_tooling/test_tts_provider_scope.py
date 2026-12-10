import unittest
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch

from helpers import run_provider_scope_checks


class TestTTSProviderScope(unittest.TestCase):
    def test_provider_paths_and_ownership(self) -> None:
        accepted = [
            "api/assistant-api/internal/adapters/internal/dispatch.go",
            "api/assistant-api/internal/adapters/internal/dispatch_handler.go",
            "api/assistant-api/internal/adapters/internal/dispatch_tts_test.go",
            "bin/run-transformer-integration-tests.sh",
            "api/assistant-api/internal/transformer/tests/integration/tts_scenarios_test.go",
            "api/assistant-api/internal/transformer/tests/integration/tts_contract_test.go",
            "api/assistant-api/internal/transformer/tests/integration/tts_integration_test.go",
            "api/assistant-api/internal/transformer/tests/testdata/integration_config.yaml.example",
            "api/assistant-api/internal/transformer/README.md",
            "ui/src/providers/example/timbre-v3.0-voices.json",
            "ui/src/providers/example/timbre-v2.5-languages.json",
            "ui/src/app/components/domain/providers/__tests__/text-to-speech-provider-runtime.test.ts",
        ]
        rejected = "ui/src/providers/other/timbre-v2.5-voices.json"
        with TemporaryDirectory() as hook_dir:
            caller = Path(hook_dir)
            with patch.dict("os.environ", GIT_DIR=str(caller / "repo"), GIT_INDEX_FILE=str(caller / "index")):
                checks = list(run_provider_scope_checks("tts-integration", accepted, rejected))
            self.assertEqual(list(caller.iterdir()), [], "the fixture modified the invoking repository")
        for engine, phase, result in checks:
            with self.subTest(engine=engine, phase=phase):
                if phase == "allowed":
                    self.assertEqual(result.returncode, 0, result.stderr)
                else:
                    self.assertEqual(result.returncode, 1)
                    self.assertIn(rejected, result.stderr)
