#!/usr/bin/env python3
"""Print a workbook using Calc pagination, in a fresh local profile."""
import argparse
import os
from pathlib import Path
import subprocess
import tempfile


def render(source, output, width):
    if source.suffix.lower() != ".xlsx" or not source.is_file():
        raise ValueError("Expected a local XLSX file")
    output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=os.environ["TMPDIR"]) as folder:
        profile = Path(folder)
        fonts = profile / "user/fonts"
        fonts.mkdir(parents=True)
        for font in (
            "Supplemental/Arial Unicode.ttf",
            "Supplemental/Songti.ttc",
            "STHeiti Light.ttc",
        ):
            src = Path("/System/Library/Fonts") / font
            if src.is_file():
                (fonts / src.name).symlink_to(src)
        subprocess.run(
            [
                "soffice",
                "-env:UserInstallation=" + profile.as_uri(),
                "--headless",
                "--convert-to",
                "pdf",
                "--outdir",
                folder,
                str(source.resolve()),
            ],
            env=dict(os.environ, SAL_FONTPATH=str(fonts)),
            check=True,
            timeout=90,
        )
        pdf = profile / (source.stem + ".pdf")
        if not pdf.is_file():
            raise RuntimeError("No PDF produced by Calc")
        subprocess.run(
            [
                "pdftoppm",
                "-png",
                "-scale-to",
                str(width),
                str(pdf),
                str(output / "page"),
            ],
            check=True,
            timeout=90,
        )
        pdf.replace(output / pdf.name)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("source", type=Path)
    parser.add_argument("--output_dir", type=Path, required=True)
    parser.add_argument("--width", type=int, default=1250)
    args = parser.parse_args()
    render(args.source, args.output_dir, args.width)
