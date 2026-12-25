"""Run local cases under a disposable clone of the QQ permissions profile."""
from pathlib import Path
import argparse, os, shutil, subprocess, tomllib

SRC = Path(__file__).resolve().parent


def setup(dst):
    dst = dst.resolve()
    h, w = dst / "home", dst / "work"
    if not (h / "config.toml").exists():
        subprocess.run(
            [dst.parent / "check.test", "-test.run=^TestPrepareOfficeLab$"],
            env={
                "HOME": str(Path.home()),
                "PATH": "/usr/bin:/bin",
                "QQ_OFFICE_LAB": str(dst.parent),
            },
            check=True,
        )
    cfg = tomllib.loads((h / "config.toml").read_text())
    assert cfg["default_permissions"] == "qq-docs"
    assert cfg["shell_environment_policy"]["set"]["HOME"] == str(w)
    assert cfg["shell_environment_policy"]["inherit"] == "none"
    for src in [*SRC.glob("*.mjs"), *SRC.glob("*.py")]:
        if src.name != "runner.py":
            shutil.copyfile(src, w / src.name)
    return h, w


def execute(base, args):
    base = base.resolve()
    h, w = setup(base)
    cmd = [shutil.which("codex") or "codex", "sandbox", "-P", "qq-docs", "--", *args]
    env = dict(
        HOME=str(base), CODEX_HOME=str(h), PATH="/usr/bin:/bin", LANG="en_US.UTF-8"
    )
    subprocess.run(cmd, env=env, cwd=w, check=True, timeout=380)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("directory", type=Path)
    parser.add_argument("command", nargs=argparse.REMAINDER)
    a = parser.parse_args()
    execute(
        a.directory, a.command or ["bash", "-c", "python3 word.py && node sheet.mjs"]
    )
