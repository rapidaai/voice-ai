import unittest

from helpers import run_provider_scope_checks


class TestLLMProviderScope(unittest.TestCase):
    def test_provider_paths_and_ownership(self) -> None:
        accepted = [
            "api/integration-api/internal/caller/example_test.go",
            "api/integration-api/internal/caller/custom_llm/openai_compatible/shared.go",
            "api/integration-api/internal/caller/custom_llm/openai_compatible/chat.go",
            "api/integration-api/internal/caller/custom_llm/openai_compatible/stream.go",
            "api/integration-api/internal/caller/custom_llm/openai_compatible/shared_test.go",
            "ui/src/app/components/domain/providers/__tests__/text-provider-runtime.test.ts",
        ]
        rejected = "api/integration-api/internal/caller/custom_llm/openai_responses/shared.go"
        checks = run_provider_scope_checks("llm-integration", accepted, rejected)
        for engine, phase, result in checks:
            with self.subTest(engine=engine, phase=phase):
                if phase == "allowed":
                    self.assertEqual(result.returncode, 0, result.stderr)
                else:
                    self.assertEqual(result.returncode, 1)
                    self.assertIn(rejected, result.stderr)
