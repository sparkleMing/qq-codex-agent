#!/usr/bin/env python3
"""Run the installed Documents renderer with session-local temp and font paths."""
import importlib.util
import os
from pathlib import Path
import tempfile

source = Path(os.environ["QQ_SKILLS"]) / "documents" / "render_docx.py"
spec = importlib.util.spec_from_file_location("codex_documents_renderer", source)
renderer = importlib.util.module_from_spec(spec)
spec.loader.exec_module(renderer)
original_env = renderer._build_lo_env


def office_env(profile):
    env = original_env(profile)
    fonts = Path(profile) / "user" / "fonts"
    fonts.mkdir(parents=True, exist_ok=True)
    for font in (
        "Supplemental/Arial Unicode.ttf",
        "Supplemental/Songti.ttc",
        "STHeiti Light.ttc",
    ):
        src = Path("/System/Library/Fonts") / font
        dest = fonts / src.name
        if src.is_file() and not dest.exists():
            dest.symlink_to(src)
    env["SAL_FONTPATH"] = str(fonts)
    return env


# The desktop renderer normally switches to the Mac-wide /private/tmp.
# Keep its normal converter and CLI but retain the sandbox TMPDIR instead.
tempfile.tempdir = os.environ["TMPDIR"]
renderer._default_macos_tmpdir_for_soffice = lambda: None
renderer._build_lo_env = office_env
renderer.main()
