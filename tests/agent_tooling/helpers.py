from __future__ import annotations

import importlib.util
import json
import os
import shutil
import subprocess
import sys
from collections.abc import Iterator
from pathlib import Path
from tempfile import TemporaryDirectory
from types import ModuleType
from importlib.machinery import SourceFileLoader


ROOT = Path(__file__).resolve().parents[2]


def load_script(name: str, relative_path: str) -> ModuleType:
    loader = SourceFileLoader(name, str(ROOT / relative_path))
    spec = importlib.util.spec_from_loader(name, loader)
    if spec is None or spec.loader is None:
        raise RuntimeError(f"cannot load {relative_path}")
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module
    spec.loader.exec_module(module)
    return module


def run_hook(relative_path: str, command: str, **extra: object) -> subprocess.CompletedProcess[str]:
    payload = {"tool_input": {"command": command, "cwd": str(ROOT)}, **extra}
    environment = os.environ.copy()
    environment["CLAUDE_PROJECT_DIR"] = str(ROOT)
    return subprocess.run(
        [sys.executable, str(ROOT / relative_path)],
        input=json.dumps(payload),
        capture_output=True,
        check=False,
        text=True,
        env=environment,
    )


def run_provider_scope_checks(
    skill: str, accepted: list[str], rejected: str,
) -> Iterator[tuple[str, str, subprocess.CompletedProcess[str]]]:
    """Run both real validators with an allowed diff, then add an unrelated file."""
    # A Git hook exports repository paths that take precedence over the child's cwd.
    environment = {name: value for name, value in os.environ.items() if not name.startswith("GIT_")}
    environment["GIT_CONFIG_GLOBAL"] = os.devnull
    with TemporaryDirectory() as tmp:
        repo = Path(tmp)
        for engine in (".claude", ".codex"):
            directory = Path(engine, "skills", skill)
            shutil.copytree(ROOT / directory, repo / directory)
        subprocess.run(["git", "init", "-q"], cwd=repo, env=environment, check=True)
        subprocess.run(["git", "add", "."], cwd=repo, env=environment, check=True)
        subprocess.run(
            ["git", "-c", "user.name=Scope Test", "-c", "user.email=scope@example.invalid",
             "commit", "-qm", "fixture"], cwd=repo, env=environment, check=True,
        )
        for path in accepted:
            target = repo / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.touch()
        for phase in ("allowed", "unrelated"):
            if phase == "unrelated":
                target = repo / rejected
                target.parent.mkdir(parents=True, exist_ok=True)
                target.touch()
            for engine in (".claude", ".codex"):
                script = repo / engine / "skills" / skill / "scripts/validate.sh"
                result = subprocess.run(
                    ["bash", str(script), "--check-diff", "--provider", "example"],
                    cwd=repo, env=environment, capture_output=True, text=True, check=False,
                )
                yield engine, phase, result
