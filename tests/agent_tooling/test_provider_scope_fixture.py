import os
import unittest
from contextlib import closing
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch

from helpers import run_provider_scope_checks


class TestProviderScopeFixture(unittest.TestCase):
    def test_fixture_is_independent_of_global_git_settings(self) -> None:
        with TemporaryDirectory() as directory:
            home = Path(directory)
            hooks = home / "hooks"
            hooks.mkdir()
            pre_commit = hooks / "pre-commit"
            pre_commit.write_text("#!/bin/sh\nexit 1\n")
            pre_commit.chmod(0o755)
            for name, config in {
                "signing": "[commit]\n\tgpgSign = true\n[gpg]\n\tprogram = false\n",
                "hooks": f'[core]\n\thooksPath = "{hooks}"\n',
            }.items():
                with self.subTest(name=name), patch.dict(os.environ, HOME=directory, XDG_CONFIG_HOME=directory):
                    (home / ".gitconfig").write_text(config)
                    checks = run_provider_scope_checks(
                        "stt-integration", ["api/assistant-api/internal/transformer/example/stt.go"], "unrelated.txt",
                    )
                    with closing(checks):
                        _, _, result = next(checks)
                        self.assertEqual(result.returncode, 0, result.stderr)
