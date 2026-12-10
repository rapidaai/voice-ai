import unittest
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch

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
        with TemporaryDirectory() as hook_dir:
            caller = Path(hook_dir)
            with patch.dict("os.environ", GIT_DIR=str(caller / "repo"), GIT_INDEX_FILE=str(caller / "index")):
                checks = list(run_provider_scope_checks("llm-integration", accepted, rejected))
            self.assertEqual(list(caller.iterdir()), [], "the fixture modified the invoking repository")
        for engine, phase, result in checks:
            with self.subTest(engine=engine, phase=phase):
                if phase == "allowed":
                    self.assertEqual(result.returncode, 0, result.stderr)
                else:
                    self.assertEqual(result.returncode, 1)
                    self.assertIn(rejected, result.stderr)
