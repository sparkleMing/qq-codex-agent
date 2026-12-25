from docx import Document
from docx.shared import Pt, Cm, RGBColor
from docx.enum.table import WD_TABLE_ALIGNMENT, WD_CELL_VERTICAL_ALIGNMENT
from docx.enum.text import WD_ALIGN_PARAGRAPH
from docx.oxml import OxmlElement as el
from docx.oxml.ns import qn


def tag(parent, kind, **attrs):
    child = el("w:" + kind)
    for k, v in attrs.items():
        child.set(qn("w:" + k), v)
    parent.append(child)
    return child


def build(rich, n, deep=False):
    doc = Document()
    sec = doc.sections[0]
    sec.page_width = Cm(21)
    sec.page_height = Cm(29.7)
    sec.left_margin = sec.right_margin = Cm(1.5)
    sec.top_margin = sec.bottom_margin = Cm(1.8)
    base = doc.styles["Normal"]
    base.font.size = Pt(10)
    base.font.name = "Arial"
    base.element.rPr.rFonts.set(qn("w:eastAsia"), "Arial Unicode MS")
    base.paragraph_format.space_after = base.paragraph_format.space_before = Pt(0)
    base.paragraph_format.line_spacing = 1.08
    if rich:
        head = doc.add_paragraph()
        head.paragraph_format.space_after = Pt(8)
        head.paragraph_format.keep_with_next = True
        title = head.add_run("仓储物资核对表")
        title.bold = True
        title.font.color.rgb = RGBColor.from_string("15304B")
        title.font.size = Pt(17)
        sec.footer.paragraphs[0].add_run("物流组    /    内部核对").font.size = Pt(9)
    table = doc.add_table(rows=0, cols=9)
    table.autofit = False
    table.style = "Table Grid"
    table.alignment = WD_TABLE_ALIGNMENT.CENTER
    widths = (
        [1.65, 1.85, 1.55, 1.45, 1.7, 1.85, 1.5, 4.1, 1.95]
        if n == 8
        else [2.3, 2.4, 2.3, 2, 2.3, 2.6, 2.2, 7.1, 2.5]
    )
    for col, width in zip(table.columns, widths):
        col.width = Cm(width)
    if rich:
        borders = tag(table._tbl.tblPr, "tblBorders")
        for side in ["top", "bottom", "left", "right", "insideH", "insideV"]:
            tag(borders, side, val="single", sz="5", color="B3C9D4")

    def row(values, kind="data"):
        rec = table.add_row()
        pr = rec._tr.get_or_add_trPr()
        tag(pr, "cantSplit")
        if kind in ("group", "header"):
            tag(pr, "tblHeader")
        tag(pr, "trHeight", val="510" if rich else "460", hRule="atLeast")
        cells = rec.cells
        if kind == "group":
            for i in [0, 3, 6]:
                cells[i].merge(cells[i + 2])
        if kind == "sum" and rich:
            cells[0].merge(cells[4])
            cells[6].merge(cells[8])
        for j, (cell, text) in enumerate(zip(cells, values)):
            if text is None:
                continue
            cell.vertical_alignment = WD_CELL_VERTICAL_ALIGNMENT.CENTER
            p = cell.paragraphs[0]
            p.alignment = WD_ALIGN_PARAGRAPH.CENTER
            if rich:
                bg = {"group": "15304B", "header": "156573", "sum": "D6EEEC"}.get(
                    kind, "EAF4F6" if j in (0, 2, 6, 8) else "FFFFFF"
                )
                tag(cell._tc.get_or_add_tcPr(), "shd", fill=bg)
            a = p.add_run(str(text))
            a.bold = kind != "data" or (rich and j == 5)
            if rich:
                color = (
                    "FFFFFF"
                    if kind in ("group", "header")
                    else "145AAA"
                    if j in (3, 4)
                    else "15304B"
                )
                a.font.color.rgb = RGBColor.from_string(color)
                if kind == "data" and j == 2:
                    a.underline = True
                if kind == "data" and j == 7 and len(text) > 3:
                    a.text = text[:3]
                    a.bold = True
                    b = p.add_run(text[3:])
                    b.font.color.rgb = RGBColor.from_string("227276")

    if rich:
        row(["物资信息", None, None, "数额", None, None, "验收", None, None], "group")
    row(["编号", "品名", "货位", "数量", "单价", "金额", "状态", "备注", "核验码"], "header")
    total = 0
    for k in range(1, n + 1):
        q = k + 2
        price = 10 + k / 4
        total += q * price
        row(
            [
                f"R{k:03}",
                ("卡纸", "墨盒", "铅笔", "便签")[(k - 1) % 4],
                f"{k:04}",
                q,
                f"{price:.2f}",
                f"{q*price:.2f}",
                "在库" if k % 2 else "待检",
                "常规" if k % 5 else "到货后请核对数量及包装完整性",
                f"Z{k:03}",
            ]
        )
    row(["合计", None, None, None, None, f"{total:.2f}", "", None, None], "sum")
    if deep:
        for i, col in enumerate(table.columns):
            col.width = Cm(widths[i] * 0.9)
            for cell in col.cells:
                cell.width = col.width
        table.add_column(Cm(1.65))
        for start, end, label in [
            (0, 1, "分区"),
            (2, 5, "一区"),
            (6, 9, "二区"),
            (10, 10, ""),
        ]:
            cell = table.cell(start, 9)
            if start != end:
                cell = cell.merge(table.cell(end, 9))
            cell.vertical_alignment = WD_CELL_VERTICAL_ALIGNMENT.CENTER
            p = cell.paragraphs[0]
            p.alignment = WD_ALIGN_PARAGRAPH.CENTER
            run = p.add_run(label)
            run.bold = True
            run.font.color.rgb = RGBColor.from_string("135268")
            tag(cell._tc.get_or_add_tcPr(), "shd", fill="DCF0ED")
        p = doc.add_paragraph()
        p.paragraph_format.space_before = Pt(12)
        p.add_run("独立抽查记录").bold = True
        summary = doc.add_table(rows=1, cols=3)
        summary.style = "Table Grid"
        for i, value in enumerate(["抽查编号 R003", "历史数量 3", "存档勿改"]):
            p = summary.cell(0, i).paragraphs[0]
            p.add_run(value[:2]).bold = True
            p.add_run(value[2:]).italic = True
    name = (
        "samples/"
        + ("deep" if deep else "rich" if rich else "plain")
        + str(n)
        + ".docx"
    )
    doc.save(name)
    back = Document(name)
    assert len(back.tables[0].rows) == n + 2 + rich
    assert back.tables[0].rows[-1].cells[5].text == f"{total:.2f}"
    print(name, total)


if __name__ == "__main__":
    import sys

    if sys.argv[1:] == ["deep8"]:
        build(True, 8, True)
        sys.exit()
    for rich in (False, True):
        for n in (8, 46):
            build(rich, n)
    build(True, 8, True)
