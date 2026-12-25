"""Explicitly opted-in synthetic model test, one fresh session per case."""
import argparse, json, os, shutil, subprocess, time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path


def cases():
    for prefix, fmt in [("X", "xlsx"), ("W", "docx")]:
        for rich in (False, True):
            for j, (topic, task) in enumerate(
                [
                    ("单值修改", "把 R003 的数量改成 17。"),
                    ("前导零与同名行", "只把 R005 的货位改为 0027，四位文本，不要动同品名的其他行。"),
                    (
                        "插入两行",
                        "在 R004 前依次插入两行，按原表列顺序，金额按数量乘单价。R021 文件夹 0021 6 8.50 在库 常规 Z021；R022 胶带 0022 3 2.25 待检 常规 Z022。",
                    ),
                    ("非连续删除与修改", "删除 R002 和 R006 两条，把 R007 的数量改为 0，状态改为已验，零不能留空。"),
                    ("短表打印", "排成单页 A4，横竖均可，尽量利用纸面。"),
                    ("长表打印与修改", "把 R035 数量改成 19，再排成 A4 横向，宽度放一页，高度允许多页，每页重复列标题，字要看得清。"),
                ],
                1,
            ):
                code = prefix + str(j + 6 * rich).zfill(2)
                req = task
                if j in (1, 3, 4, 6):
                    req += "金额和合计保留正确公式。" if fmt == "xlsx" else "金额和合计按两位小数更新。"
                req += (
                    "保留原格式和其余内容，只发回改好的文件。"
                    if j < 5
                    else "可以调整格式，保留全部内容，不要横向拆页或截字。请实际预览打印效果再发回排好的原格式文件和对应 PDF。"
                )
                cfg = dict(
                    file=("rich" if rich else "plain")
                    + ("46" if j == 6 else "8")
                    + "."
                    + fmt,
                    request=req,
                    topic=topic,
                    rich=rich,
                    op=j,
                )
                yield code, cfg
                if rich and j in (1, 3, 4, 5):
                    instruction = (
                        "修改清单，汇总表的公式必须仍然引用正确的明细和合计，条件格式和下拉范围跟随明细。"
                        if prefix == "X"
                        else "只改主表，保留分区纵向合并和下方独立抽查记录。新增的行属于一区。"
                    )
                    if j == 5:
                        instruction = (
                            "清单和汇总分别用一页 A4 打印，按原顺序共两页。"
                            if prefix == "X"
                            else "主表和下方独立抽查记录一起放一张 A4，保留分区纵向合并。"
                        )
                        req = instruction + req[req.index("可以调整格式") :]
                    else:
                        req = instruction + req
                    yield prefix + str({1: 13, 3: 14, 4: 15, 5: 16}[j]), dict(
                        cfg, file="deep8." + fmt, request=req, deep=True
                    )


def setup(base):
    bridge = Path(__file__).resolve().parents[1]
    root = base / "host/.qq-codex-agent"
    for path in (
        base / "cases",
        base / "live",
        base / "logs",
        root / "codex-home",
        root / "bin",
    ):
        path.mkdir(mode=0o700, parents=True, exist_ok=True)
    cli = root / "bin/codex"
    if not cli.exists():
        cli.symlink_to(Path(shutil.which("codex")).absolute())
    shutil.copy2(bridge / "sandbox.toml.in", root / "codex-home/profile.in")
    shutil.copytree(
        bridge / "skills/qq-group-reply",
        root / "skills/qq-group-reply",
        dirs_exist_ok=True,
        ignore=shutil.ignore_patterns("__pycache__"),
    )
    for code, c in cases():
        (base / "cases" / (code + ".json")).write_text(
            json.dumps(c, ensure_ascii=False)
        )


def run(base, code):
    if (base / "live" / code).exists():
        raise FileExistsError(code)
    cfg = dict(cases())[code]
    assert (base / "lab/work/samples" / cfg["file"]).is_file()
    env = dict(
        HOME=str(Path.home()),
        PATH="/usr/bin:/bin:/usr/sbin:/sbin",
        LANG="en_US.UTF-8",
        SHELL="/bin/zsh",
        QQ_OFFICE_LAB=str(base),
        QQ_OFFICE_ID=code,
    )
    print("start", code, flush=True)
    start = time.monotonic()
    with (base / "logs" / (code + ".log")).open("xb") as out:
        result = subprocess.run(
            [
                base / "check.test",
                "-test.run=^TestOfficeLive$",
                "-test.v",
                "-test.timeout=17m",
            ],
            env=env,
            stdout=out,
            stderr=subprocess.STDOUT,
        )
    status = dict(seconds=round(time.monotonic() - start, 1), rc=result.returncode)
    (base / "logs" / (code + ".json")).write_text(json.dumps(status))
    print("end", code, status, flush=True)


if __name__ == "__main__":
    p = argparse.ArgumentParser()
    p.add_argument("lab", type=Path)
    p.add_argument("--init", action="store_true")
    p.add_argument("--live", nargs="+", choices=dict(cases()))
    p.add_argument("--workers", type=int, default=4)
    a = p.parse_args()
    base = a.lab.resolve(strict=True)
    if a.init:
        setup(base)
    if a.live:
        with ThreadPoolExecutor(max_workers=a.workers) as pool:
            list(pool.map(lambda c: run(base, c), a.live))
