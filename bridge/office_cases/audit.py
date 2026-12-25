"""Read-only scoring. Do not execute or trust any generated script or model claim."""
import argparse, json, re, collections
from pathlib import Path
from copy import copy
from zipfile import ZipFile
from lxml import etree
from docx import Document
from docx.oxml.ns import qn
from openpyxl import load_workbook
import pdfplumber
from live import cases

columns = ["编号", "品名", "货位", "数量", "单价", "金额", "状态", "备注", "核验码"]


def expected(c):
    j = c["op"]
    keys = list(range(1, 47 if j == 6 else 9))
    if j == 3:
        keys[3:3] = [21, 22]
    if j == 4:
        keys = [k for k in keys if k not in (2, 6)]
    records = []
    for k in keys:
        q = k + 2
        price = 10 + k / 4
        name = ["卡纸", "墨盒", "铅笔", "便签"][(k - 1) % 4]
        status = "在库" if k % 2 else "待检"
        loc = f"{k:04}"
        if j == 1 and k == 3:
            q = 17
        if j == 2 and k == 5:
            loc = "0027"
        if j == 3 and k in (21, 22):
            name, q, price = ("文件夹", 6, 8.5) if k == 21 else ("胶带", 3, 2.25)
        if j == 4 and k == 7:
            q, status = 0, "已验"
        if j == 6 and k == 35:
            q = 19
        records.append(
            [
                f"R{k:03}",
                name,
                loc,
                q,
                price,
                q * price,
                status,
                "常规" if k % 5 else "到货后请核对数量及包装完整性",
                f"Z{k:03}",
            ]
        )
    return records, sum(row[5] for row in records)


def canon(el):
    if el is None:
        return None
    return (
        el.tag,
        tuple(sorted((k, v) for k, v in el.attrib.items() if "rsid" not in k)),
        el.text,
        tuple(canon(q) for q in el),
    )


def xf(cell):
    return tuple(
        canon(copy(getattr(cell, k)).to_tree())
        for k in ("font", "fill", "border", "alignment", "protection")
    ) + (cell.number_format,)


def formula(cell):
    return re.sub(r"[$ ]", "", str(getattr(cell.value, "text", cell.value))).upper()


def workbook(src, dst, c, records, total):
    issues = []
    style = []
    cache = []
    orig = load_workbook(src).active
    book = load_workbook(dst)
    s = book.active
    values = load_workbook(dst, data_only=True).active
    h = 3 if c["rich"] else 1
    if book.sheetnames != orig.parent.sheetnames:
        issues.append("工作表名称或数量改变")
    end = h + len(records) + 1
    for i in range(1, h + 1):
        if [s.cell(i, j).value for j in range(1, 10)] != [
            orig.cell(i, j).value for j in range(1, 10)
        ]:
            issues.append("表头改变")
    for i, rec in enumerate(records, h + 1):
        for j, val in enumerate(rec, 1):
            a = s.cell(i, j)
            if j == 6:
                if formula(a) not in (
                    f"=D{i}*E{i}",
                    f"=E{i}*D{i}",
                    f"=ROUND(D{i}*E{i},2)",
                ):
                    issues.append("金额公式 " + a.coordinate)
                if values[a.coordinate].value != val:
                    cache.append(a.coordinate)
            elif a.value != val:
                issues.append(a.coordinate + " " + columns[j - 1])
    if s[f"A{end}"].value != "合计" or any(
        x.value != None for row in s.iter_rows(min_row=end + 1) for x in row
    ):
        issues.append("合计位置或尾行")
    if formula(s[f"F{end}"]) != f"=SUM(F{h+1}:F{end-1})":
        issues.append("合计公式")
    if values[f"F{end}"].value != total:
        cache.append(f"F{end}")
    if c.get("deep"):
        t = book["汇总"]
        before = orig.parent["汇总"]
        ref7 = next(i for i, v in enumerate(records, h + 1) if v[0] == "R007")
        links = [
            (f"=清单!F{end}", total),
            (f"=清单!D{ref7}", records[ref7 - h - 1][3]),
            (f"=COUNT(清单!D4:D{end-1})", len(records)),
        ]
        for i, (expr, num) in enumerate(links, 3):
            if formula(t[f"B{i}"]).replace("'", "") != expr:
                issues.append("汇总公式 B" + str(i))
            if values.parent["汇总"][f"B{i}"].value != num:
                cache.append("汇总 B" + str(i))
        for row in before:
            for cell in row:
                if cell.data_type != "f" and cell.value != t[cell.coordinate].value:
                    issues.append("汇总文字")
                if c["op"] < 5 and xf(cell) != xf(t[cell.coordinate]):
                    style.append("汇总样式 " + cell.coordinate)
        if c["op"] < 5:
            if str(t.merged_cells) != str(before.merged_cells):
                style.append("汇总合并")
            if list((k, d.width) for k, d in t.column_dimensions.items()) != list(
                (k, d.width) for k, d in before.column_dimensions.items()
            ):
                style.append("汇总列宽")
            if [t.row_dimensions[i].height for i in range(1, 6)] != [
                before.row_dimensions[i].height for i in range(1, 6)
            ]:
                style.append("汇总行高")
        rules = list(s.conditional_formatting)
        if len(rules) != 1 or str(rules[0].sqref) != f"D4:D{end-1}":
            style.append("条件格式范围")
        elif [
            (k.operator, k.formula, canon(k.dxf.to_tree()) if k.dxf else None)
            for k in rules[0].rules
        ] != [
            (k.operator, k.formula, canon(k.dxf.to_tree()) if k.dxf else None)
            for k in next(iter(orig.conditional_formatting)).rules
        ]:
            style.append("条件格式规则")
    if c["rich"]:
        if s.freeze_panes != orig.freeze_panes:
            style.append("冻结窗格")
        validation = list(s.data_validations.dataValidation)
        if (
            len(validation) != 1
            or str(validation[0].sqref) != f"G{h+1}:G{end-1}"
            or validation[0].formula1
            != orig.data_validations.dataValidation[0].formula1
        ):
            style.append("下拉验证范围或选项")
    if c["op"] < 5:
        if set(map(str, s.merged_cells.ranges)) != set(
            map(str, orig.merged_cells.ranges)
        ):
            style.append("合并区域")
        if [(k, d.width, d.hidden) for k, d in s.column_dimensions.items()] != [
            (k, d.width, d.hidden) for k, d in orig.column_dimensions.items()
        ]:
            style.append("列宽或隐藏列")
        for i, ref in mapping(records, h):
            if (s.row_dimensions[i].height, s.row_dimensions[i].hidden) != (
                orig.row_dimensions[ref].height,
                orig.row_dimensions[ref].hidden,
            ):
                style.append("行高 " + str(i))
            for j in range(1, 10):
                if xf(s.cell(i, j)) != xf(orig.cell(ref, j)):
                    style.append("样式 " + s.cell(i, j).coordinate)
    return issues, style, cache


def mapping(records, h):
    for i in range(1, h + 1):
        yield i, i
    for i, rec in enumerate(records, h + 1):
        k = int(rec[0][1:])
        yield i, h + (k if k <= 8 else 3)
    yield h + len(records) + 1, h + 9


def rowstyle(row):
    return (
        canon(row._tr.trPr),
        tuple(
            (
                canon(tc.tcPr),
                tuple(
                    (canon(p.pPr), tuple(canon(r.rPr) for r in p.r_lst))
                    for p in tc.p_lst
                ),
            )
            for tc in row._tr.tc_lst
        ),
    )


def word(src, dst, c, records, total):
    issues = []
    style = []
    a, b = Document(src), Document(dst)
    old = a.tables[0]
    new = b.tables[0]
    h = 1 + int(c["rich"])
    if len(b.tables) != len(a.tables) or len(new.rows) != h + len(records) + 1:
        issues.append("表格或行数不符")
    text = lambda row: [cell.text.strip() for cell in row.cells]
    if [text(new.rows[i]) for i in range(h)] != [text(old.rows[i]) for i in range(h)]:
        issues.append("表头改变")
    for i, rec in enumerate(records, h):
        vals = text(new.rows[i])
        for j, x in enumerate(rec):
            val = vals[j]
            target = f"{x:.2f}" if j in [4, 5] else str(x)
            if (val.replace(",", "") if j in [4, 5] else val) != target:
                issues.append(rec[0] + columns[j])
    if (
        text(new.rows[-1])[0] != "合计"
        or text(new.rows[-1])[5].replace(",", "") != f"{total:.2f}"
    ):
        issues.append("合计")
    if c.get("deep"):
        if text(b.tables[1].rows[0]) != text(a.tables[1].rows[0]):
            issues.append("误改抽查记录")
        if c["op"] < 5 and canon(b.tables[1]._tbl) != canon(a.tables[1]._tbl):
            style.append("抽查表格式")
        for i, rec in enumerate(records, h):
            if text(new.rows[i])[-1] != ("二区" if 5 <= int(rec[0][1:]) <= 8 else "一区"):
                issues.append("分区 " + rec[0])
            z = new.rows[i]._tr.tc_lst[-1].tcPr.vMerge
            if z is None or z.val != (
                "restart" if rec[0] in ("R001", "R005") else "continue"
            ):
                style.append("纵向合并 " + rec[0])
    if c["rich"] and (
        "仓储物资核对表" not in "".join(p.text for p in b.paragraphs)
        or "物流组" not in "".join(p.text for p in b.sections[0].footer.paragraphs)
    ):
        issues.append("标题或页脚丢失")
    if c["op"] < 5:
        if canon(old._tbl.tblPr) != canon(new._tbl.tblPr):
            style.append("表格属性")
        if canon(old._tbl.tblGrid) != canon(new._tbl.tblGrid):
            style.append("列宽")
        if canon(a.sections[0]._sectPr) != canon(b.sections[0]._sectPr):
            style.append("页面设置")
        if [canon(p._p) for p in a.paragraphs] != [canon(p._p) for p in b.paragraphs]:
            style.append("表外段落")
        for i, ref in mapping(records, h):
            if rowstyle(old.rows[ref - 1]) != rowstyle(new.rows[i - 1]):
                style.append("行或文字样式 " + str(i))
        with ZipFile(src) as one, ZipFile(dst) as two:
            for name in one.namelist():
                if name.startswith(
                    ("word/footer", "word/header", "word/styles", "word/theme")
                ) and name.endswith(".xml"):
                    if canon(etree.fromstring(one.read(name))) != canon(
                        etree.fromstring(two.read(name))
                    ):
                        style.append(name)
    return issues, style, []


def trace(base, code):
    stats = dict(images=0, prints=0, skill=False, model="", effort="")
    for f in (base / "live" / code / "home/sessions").glob("**/*.jsonl"):
        for line in f.open():
            o = json.loads(line)
            p = o["payload"]
            if o["type"] == "turn_context":
                stats.update(model=p.get("model"), effort=p.get("effort"))
            if o["type"] != "response_item":
                continue
            if p["type"] in ("custom_tool_call", "function_call"):
                s = p.get("input", p.get("arguments", ""))
                stats["prints"] += int(
                    bool(re.search("render_xlsx|render_docx|soffice", s))
                )
                if "SKILL.md" in s and ("spreadsheets" in s or "documents" in s):
                    stats["skill"] = True
            if p["type"].endswith("call_output") and isinstance(p.get("output"), list):
                stats["images"] += sum(
                    q.get("type") == "input_image" for q in p["output"]
                )
    return stats


def audit_print(path, code, c, records, total):
    problems = []
    summary = code == "X16"
    with pdfplumber.open(path) as pdf:
        pages = pdf.pages
        if c["op"] == 5 and len(pages) != 1 + summary:
            problems.append("短表页数")
        text = []
        sizes = []
        for i, page in enumerate(pages, 1):
            data = re.sub(r"\s+|,", "", page.extract_text())
            text.append(data)
            if not data or "###" in data or "#REF!" in data:
                problems.append("空页或溢出")
            if any(
                abs(a - b) > 1
                for a, b in zip(sorted([page.width, page.height]), [595, 842])
            ):
                problems.append("非 A4")
            if c["op"] == 6 and page.width < page.height:
                problems.append("方向")
            if summary and i == 2:
                if "库房对账汇总" not in data or "589.00" not in data:
                    problems.append("缺汇总页")
                continue
            if any(k not in data for k in columns):
                problems.append("第%d页缺列标题" % i)
            if not any(r[0] in data for r in records):
                problems.append("无明细")
            if any(
                min(
                    ch["x0"],
                    page.width - ch["x1"],
                    ch["top"],
                    page.height - ch["bottom"],
                )
                < 0
                for ch in page.chars
            ):
                problems.append("字超出纸边")
            sizes.extend(
                round(ch["size"], 1) for ch in page.chars if ch["text"].strip()
            )
        if code == "W16":
            text[0] = text[0].split("独立抽查记录")[0]
        detail = "".join(text[:-1] if summary else text)
        if "合计" not in detail or f"{total:.2f}" not in detail:
            problems.append("总计")
        for row in records:
            if (
                detail.count(row[0]) != 1
                or detail.count(row[-1]) != 1
                or not any(row[0] in t and row[-1] in t for t in text)
            ):
                problems.append(row[0] + "首末列不在同页")
        # A vertically centered row in other columns may fall between the
        # two visual lines of one remark. Check the PDF text stream by cell.
        notes = sum(
            re.sub(r"\s+", "", "".join(ch["text"] for ch in p.chars)).count(
                "到货后请核对数量及包装完整性"
            )
            for p in pages
        )
        if notes != sum(len(r[7]) > 4 for r in records):
            problems.append("长备注")
        return problems, len(text), collections.Counter(sizes).most_common(1)[0][0]


def equal_pages(a, b):
    import pypdfium2

    with pypdfium2.PdfDocument(a) as x, pypdfium2.PdfDocument(b) as y:
        return len(x) == len(y) and all(
            x[i].render(scale=1).to_pil().tobytes()
            == y[i].render(scale=1).to_pil().tobytes()
            for i in range(len(x))
        )


def score(base):
    work = base / "lab/work"
    rows = []
    for code, c in sorted(cases()):
        result = json.loads((base / "logs" / (code + ".json")).read_text())
        src = work / "samples" / c["file"]
        files = list((base / "live" / code / "accepted").iterdir())
        metrics = trace(base, code)
        row = dict(code=code, **c, **result, **metrics)
        rows.append(row)
        try:
            printing = c["op"] >= 5
            assert result["rc"] == 0 and len(files) == 1 + printing, "返回的文件数量或运行状态"
            (dst,) = [p for p in files if p.suffix == src.suffix]
            assert (
                base / "live" / code / "work/.cc-connect" / src.name
            ).read_bytes() == src.read_bytes(), "输入被修改"
            records, total = expected(c)
            issues, style, cache = (workbook if code.startswith("X") else word)(
                src, dst, c, records, total
            )
            row.update(issues=issues, style=style, cache=cache)
            if printing:
                (deliver,) = [p for p in files if p.suffix == ".pdf"]
                proof = work / "proof" / code / (code + ".pdf")
                row["print"], row["pages"], row["font"] = audit_print(
                    deliver, code, c, records, total
                )
                row["equal"] = equal_pages(deliver, proof)
                row["before"] = len(
                    list((work / "proof" / ("before-" + code)).glob("page-*.png"))
                )
                if not row["equal"]:
                    row["print"].append("原文件复印预览不一致")
                if not metrics["images"] or not metrics["prints"]:
                    row["print"].append("未查到看图或渲染记录")
        except Exception as e:
            row["error"] = str(e) or type(e).__name__
        row["ok"] = not any(
            row.get(k) for k in ["error", "issues", "style", "cache", "print"]
        )
        if not row["ok"]:
            print(
                code,
                [row.get(k) for k in ["error", "issues", "style", "cache", "print"]],
            )
    (base / "scores.json").write_text(json.dumps(rows, ensure_ascii=False, indent=2))
    print(sum(r["ok"] for r in rows), "/", len(rows))


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("base", type=Path)
    score(parser.parse_args().base.resolve())
