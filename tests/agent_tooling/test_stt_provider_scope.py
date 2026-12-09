import unittest

from helpers import run_provider_scope_checks


class TestSTTProviderScope(unittest.TestCase):
    def test_provider_paths_and_ownership(self) -> None:
        accepted = [
            "api/assistant-api/internal/transformer/stt_transformer.go",
            "api/assistant-api/internal/transformer/transformer_test.go",
            "api/assistant-api/internal/transformer/README.md",
            "ui/src/providers/example/prisma-v3-languages.json",
            "ui/src/app/components/domain/providers/__tests__/speech-to-text-provider-runtime.test.ts",
        ]
        rejected = "api/assistant-api/internal/transformer/other/stt.go"
        checks = run_provider_scope_checks("stt-integration", accepted, rejected)
        for engine, phase, result in checks:
            with self.subTest(engine=engine, phase=phase):
                if phase == "allowed":
                    self.assertEqual(result.returncode, 0, result.stderr)
                else:
                    self.assertEqual(result.returncode, 1)
                    self.assertIn(rejected, result.stderr)
