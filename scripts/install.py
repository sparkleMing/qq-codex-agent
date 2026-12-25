#!/usr/bin/env python3
"""Install user-owned files only. No login, network, launchctl, or pairing."""
from pathlib import Path
import os
import shutil
import subprocess
import sys
import tempfile

REPO = Path(__file__).resolve().parents[1]
ROOT = Path.home() / ".qq-codex-agent"


def check():
    if sys.platform != "darwin" or sys.version_info < (3, 11):
        raise SystemExit("Requires macOS and Python 3.11+.")
    if os.getuid() == 0:
        raise SystemExit("Run as your login user, without sudo.")
    tools = {}
    for cmd in ("codex", "node"):
        path = shutil.which(cmd)
        if not path:
            raise SystemExit(f"Missing {cmd} on PATH. See docs/setup.md.")
        tools[cmd] = Path(path).absolute()
        print(
            subprocess.check_output([str(tools[cmd]), "--version"], text=True).strip()
        )
    subprocess.run(
        [tools["node"], "-e", "if(typeof WebSocket !== 'function') process.exit(1)"],
        check=True,
    )
    deps = Path.home() / ".cache/codex-runtimes/codex-primary-runtime/dependencies"
    for name in (
        "python/bin/python3",
        "node/bin/node",
        "bin/override/soffice",
        "bin/override/pdftoppm",
        "node/node_modules/@oai/artifact-tool",
    ):
        if not (deps / name).exists():
            print(f"Optional Office dependency missing: {name}")
    for name in ("documents", "spreadsheets", "presentations", "pdf"):
        if not any(
            (Path.home() / ".codex/plugins/cache/openai-primary-runtime" / name).glob(
                "*/skills/" + name + "/SKILL.md"
            )
        ):
            print(f"Optional Codex skill missing: {name}")
    return tools


def install():
    os.umask(0o077)
    tools = check()
    if not (REPO / ".build/qq-agent").is_file():
        raise SystemExit("Run ./scripts/build.sh first.")
    if ROOT.is_symlink() or (
        ROOT.exists() and not (ROOT / "state/settings.json").is_file()
    ):
        raise SystemExit("Refusing to install over an unrecognized directory.")
    if (
        Path.home() / "Library/LaunchAgents/io.github.sparkleming.qq-codex-agent.plist"
    ).exists():
        raise SystemExit(
            "Stop this installation with ./qq-agent stop before upgrading."
        )
    for d in (
        "",
        "bin",
        "logs",
        "state",
        "codex-home",
        "skills",
        "skills/qq-group-reply",
        "skills/qq-group-reply/scripts",
    ):
        dest = ROOT / d
        if dest.is_symlink():
            raise SystemExit("Unexpected symlink in installation path.")
        dest.mkdir(exist_ok=True, mode=0o700)
        dest.chmod(0o700)

    def copy(src, dst, mode=0o600):
        target = ROOT / dst
        with tempfile.NamedTemporaryFile(dir=target.parent, delete=False) as tmp:
            with open(REPO / src, "rb") as f:
                shutil.copyfileobj(f, tmp)
            os.fchmod(tmp.fileno(), mode)
        os.replace(tmp.name, target)

    copy(".build/qq-agent", "bin/qq-agent", 0o700)
    copy("bridge/manage.py", "manage.py", 0o700)
    copy("bridge/pair.mjs", "bin/pair.mjs")
    copy("bridge/sandbox.toml.in", "sandbox.toml.in")
    for path in ("SKILL.md", "scripts/render_docx.py", "scripts/render_xlsx.py"):
        rel = "skills/qq-group-reply/" + path
        copy("bridge/" + rel, rel, 0o700 if path.endswith(".py") else 0o600)
    for name, path in tools.items():
        dest = ROOT / "bin" / name
        if dest == path:
            raise SystemExit("Do not add the private bin directory to PATH.")
        if dest.is_symlink():
            dest.unlink()
        dest.symlink_to(path)
    settings = ROOT / "state/settings.json"
    if not settings.exists():
        settings.write_text(
            '{"group":true,"history":true,"presence":true,"public":true}\n'
        )
    subprocess.run([sys.executable, ROOT / "manage.py", "configure"], check=True)
    print(
        "Installed. No services started. Next: ./qq-agent login, then ./qq-agent pair"
    )


if __name__ == "__main__":
    if sys.argv[1:] == ["--check"]:
        check()
    elif len(sys.argv) == 1:
        install()
    else:
        raise SystemExit("Usage: python3 scripts/install.py [--check]")
