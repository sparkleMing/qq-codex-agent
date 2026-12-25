"""Offline install and policy checks. Never call launchctl, Tencent or OpenAI."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import tomllib

repo = Path(__file__).resolve().parents[1]

with tempfile.TemporaryDirectory() as tmp:
    home = Path(tmp).resolve()
    cli = home / "codex"
    cli.write_text('#!/bin/sh\n[ "$1" = --version ] || exit 1\necho codex-mock\n')
    cli.chmod(0o700)
    env = {
        "HOME": str(home),
        "PATH": str(home) + ":" + os.environ["PATH"],
        "LANG": "en_US.UTF-8",
    }
    root = home / ".qq-codex-agent"

    def call(*cmd, stdin=None):
        return subprocess.run(
            cmd,
            env=env,
            cwd=repo,
            input=stdin,
            capture_output=True,
            text=True,
            check=True,
            timeout=20,
        )

    def policy(active):
        settings = json.loads((root / "state/settings.json").read_text())
        assert settings == dict.fromkeys(
            ["group", "history", "presence", "public"], active
        )
        cfg = tomllib.loads((root / "codex-home/profile.in").read_text())
        network = cfg["permissions"]["qq-docs"]["network"]
        assert network["enabled"] is active
        assert network.get("domains") == ({"*": "allow"} if active else None)
        assert cfg["shell_environment_policy"]["inherit"] == "none"
        assert cfg["permissions"]["qq-docs"]["filesystem"][":root"] == "deny"

    install = [sys.executable, "scripts/install.py"]
    call(*install)
    policy(True)
    assert (root / "bin/qq-agent").stat().st_mode & 0o777 == 0o700
    assert os.access(root / "skills/qq-group-reply/scripts/render_docx.py", os.X_OK)
    assert (
        not (root / "state/account.json").exists()
        and not (home / "Library/LaunchAgents").exists()
    )
    assert not (root / "codex-home/auth.json").exists()
    assert "尚未配对" in call("./qq-agent", "status").stdout
    call(
        "./qq-agent",
        "configure",
        "--public",
        "off",
        "--group",
        "off",
        "--history",
        "off",
        "--presence",
        "off",
    )
    policy(False)
    call(*install)
    policy(False)
    call(
        "./qq-agent",
        "configure",
        "--public",
        "on",
        "--group",
        "on",
        "--history",
        "on",
        "--presence",
        "on",
    )
    policy(True)
    assert list(home.glob(".qq-*")) == [root]
    fixture = json.dumps(dict(id="123456", secret="fake-test-only", sandbox=False))
    paired = call(
        "node",
        "--import",
        str(repo / "tests/fake-qq.mjs"),
        root / "bin/pair.mjs",
        stdin=fixture,
    )
    assert json.loads(paired.stdout) == dict(group="group", member="user")
    assert "fake-test-only" not in paired.stderr
    print("Offline install, policy, upgrade and QQ pairing passed.")
