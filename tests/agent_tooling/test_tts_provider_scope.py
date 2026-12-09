import unittest

from helpers import run_provider_scope_checks


class TestTTSProviderScope(unittest.TestCase):
    def test_provider_paths_and_ownership(self) -> None:
        accepted = [
            "api/assistant-api/internal/transformer/tests/integration/tts_integration_test.go",
            "api/assistant-api/internal/transformer/tests/testdata/integration_config.yaml.example",
            "api/assistant-api/internal/transformer/README.md",
            "ui/src/providers/example/timbre-v3.0-voices.json",
            "ui/src/providers/example/timbre-v2.5-languages.json",
            "ui/src/app/components/domain/providers/__tests__/text-to-speech-provider-runtime.test.ts",
        ]
        rejected = "ui/src/providers/other/timbre-v2.5-voices.json"
        checks = run_provider_scope_checks("tts-integration", accepted, rejected)
        for engine, phase, result in checks:
            with self.subTest(engine=engine, phase=phase):
                if phase == "allowed":
                    self.assertEqual(result.returncode, 0, result.stderr)
                else:
                    self.assertEqual(result.returncode, 1)
                    self.assertIn(rejected, result.stderr)
