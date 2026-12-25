"""Independently print exactly what passed the bridge attachment gate."""
from pathlib import Path
import argparse, shutil, subprocess
from live import cases


def stage(base):
    work = base / "lab/work"
    for name in ["render_xlsx.py", "render_docx.py"]:
        shutil.copyfile(
            Path(__file__).resolve().parents[1]
            / "skills/qq-group-reply/scripts"
            / name,
            work / name,
        )
    sources = work / "sources"
    sources.mkdir(exist_ok=True)
    for code, c in cases():
        ext = Path(c["file"]).suffix
        if c["op"] >= 5:
            dest = sources / ("before-" + code + ext)
            if not dest.exists():
                shutil.copyfile(work / "samples" / c["file"], dest)
        if (base / "logs" / (code + ".json")).exists():
            hits = list((base / "live" / code / "accepted").glob("*" + ext))
            dest = sources / (code + ext)
            if len(hits) == 1 and not dest.exists():
                shutil.copyfile(hits[0], dest)
    from runner import execute

    execute(base / "lab", ["python3", "reprint.py", "--render"])


def render():
    from concurrent.futures import ThreadPoolExecutor

    def convert(src):
        pdf = Path("proof") / src.stem / (src.stem + ".pdf")
        if pdf.is_file():
            return
        isdoc = src.suffix == ".docx"
        cmd = [
            "python3",
            "render_" + src.suffix[1:] + ".py",
            str(src),
            "--output_dir",
            str(pdf.parent),
            "--width",
            "1060",
        ]
        if isdoc:
            cmd += ["--height", "1200", "--emit_pdf"]
        p = subprocess.run(cmd, capture_output=True, timeout=105)
        if p.returncode or not pdf.exists():
            raise RuntimeError((src, p.stderr[-300:]))
        print(src.stem, len(list(pdf.parent.glob("page-*.png"))), flush=True)

    with ThreadPoolExecutor(max_workers=2) as pool:
        list(pool.map(convert, sorted(Path("sources").glob("*"))))


if __name__ == "__main__":
    p = argparse.ArgumentParser()
    p.add_argument("base", type=Path, nargs="?")
    p.add_argument("--render", action="store_true")
    a = p.parse_args()
    if a.render:
        render()
    else:
        stage(a.base.resolve())
