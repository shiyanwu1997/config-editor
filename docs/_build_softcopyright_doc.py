from __future__ import annotations

from pathlib import Path

import matplotlib.pyplot as plt
from matplotlib import font_manager
from matplotlib.patches import FancyArrowPatch, FancyBboxPatch
from docx import Document
from docx.enum.section import WD_SECTION
from docx.enum.table import WD_CELL_VERTICAL_ALIGNMENT
from docx.enum.text import WD_ALIGN_PARAGRAPH
from docx.oxml import OxmlElement, parse_xml
from docx.oxml.ns import nsdecls, qn
from docx.shared import Cm, Inches, Pt, RGBColor


ROOT = Path(__file__).resolve().parent
OUT = ROOT / "Oconfig配置文件在线编辑平台软件著作权登记说明书_V2.0.docx"
IMG_DIR = ROOT / "_softcopyright_assets"
IMG_DIR.mkdir(parents=True, exist_ok=True)

SOFTWARE_NAME = "Oconfig配置文件在线编辑平台软件"
VERSION = "V2.0"
RIGHTSHOLDER = "北京胤康科技有限公司"
GEN_DATE = "2026年8月28日"

BLUE = "1F4D78"
MID_BLUE = "2E74B5"
LIGHT_BLUE = "E8EEF5"
LIGHT_GRAY = "F2F4F7"
INK = "172B3A"
MUTED = "5F6B76"
WHITE = "FFFFFF"
ACCENT = "2F6B5F"
GOLD = "8A6A18"
RED = "9B1C1C"

CONTENT_DXA = 9360
TABLE_INDENT_DXA = 120
CELL_MARGINS = {"top": 80, "bottom": 80, "start": 120, "end": 120}


def chinese_font_path() -> str | None:
    candidates = [
        "/System/Library/Fonts/PingFang.ttc",
        "/System/Library/Fonts/STHeiti Light.ttc",
        "/Library/Fonts/Arial Unicode.ttf",
    ]
    for candidate in candidates:
        if Path(candidate).exists():
            return candidate
    return None


FONT_PROP = font_manager.FontProperties(fname=chinese_font_path()) if chinese_font_path() else None


def set_run_font(run, name="宋体", size=11, bold=None, color=INK, italic=None):
    run.font.name = name
    rpr = run._r.get_or_add_rPr()
    rfonts = rpr.rFonts
    if rfonts is None:
        rfonts = OxmlElement("w:rFonts")
        rpr.insert(0, rfonts)
    for attr in ("ascii", "hAnsi", "eastAsia", "cs"):
        rfonts.set(qn(f"w:{attr}"), name)
    run.font.size = Pt(size)
    if bold is not None:
        run.bold = bold
    if italic is not None:
        run.italic = italic
    if color:
        run.font.color.rgb = RGBColor.from_string(color)


def set_cell_shading(cell, fill):
    tc_pr = cell._tc.get_or_add_tcPr()
    shd = tc_pr.find(qn("w:shd"))
    if shd is None:
        shd = OxmlElement("w:shd")
        tc_pr.append(shd)
    shd.set(qn("w:fill"), fill)


def set_cell_margins(cell, top=80, start=120, bottom=80, end=120):
    tc = cell._tc
    tc_pr = tc.get_or_add_tcPr()
    tc_mar = tc_pr.first_child_found_in("w:tcMar")
    if tc_mar is None:
        tc_mar = OxmlElement("w:tcMar")
        tc_pr.append(tc_mar)
    for m, value in (("top", top), ("start", start), ("bottom", bottom), ("end", end)):
        node = tc_mar.find(qn(f"w:{m}"))
        if node is None:
            node = OxmlElement(f"w:{m}")
            tc_mar.append(node)
        node.set(qn("w:w"), str(value))
        node.set(qn("w:type"), "dxa")


def set_repeat_table_header(row):
    tr_pr = row._tr.get_or_add_trPr()
    tbl_header = OxmlElement("w:tblHeader")
    tbl_header.set(qn("w:val"), "true")
    tr_pr.append(tbl_header)


def set_table_geometry(table, widths, indent=TABLE_INDENT_DXA):
    if sum(widths) != CONTENT_DXA:
        raise ValueError(f"Table widths must sum to {CONTENT_DXA}: {widths}")
    table.autofit = False
    tbl = table._tbl
    tbl_pr = tbl.tblPr
    tbl_w = tbl_pr.find(qn("w:tblW"))
    if tbl_w is None:
        tbl_w = OxmlElement("w:tblW")
        tbl_pr.append(tbl_w)
    tbl_w.set(qn("w:w"), str(CONTENT_DXA))
    tbl_w.set(qn("w:type"), "dxa")
    tbl_ind = tbl_pr.find(qn("w:tblInd"))
    if tbl_ind is None:
        tbl_ind = OxmlElement("w:tblInd")
        tbl_pr.append(tbl_ind)
    tbl_ind.set(qn("w:w"), str(indent))
    tbl_ind.set(qn("w:type"), "dxa")
    layout = tbl_pr.find(qn("w:tblLayout"))
    if layout is None:
        layout = OxmlElement("w:tblLayout")
        tbl_pr.append(layout)
    layout.set(qn("w:type"), "fixed")
    old_grid = tbl.tblGrid
    new_grid = OxmlElement("w:tblGrid")
    for width in widths:
        grid_col = OxmlElement("w:gridCol")
        grid_col.set(qn("w:w"), str(width))
        new_grid.append(grid_col)
    tbl.replace(old_grid, new_grid)
    for row in table.rows:
        for idx, cell in enumerate(row.cells):
            tc_pr = cell._tc.get_or_add_tcPr()
            tc_w = tc_pr.find(qn("w:tcW"))
            if tc_w is None:
                tc_w = OxmlElement("w:tcW")
                tc_pr.append(tc_w)
            tc_w.set(qn("w:w"), str(widths[idx]))
            tc_w.set(qn("w:type"), "dxa")
            cell.width = Inches(widths[idx] / 1440)
            set_cell_margins(cell, **CELL_MARGINS)
            cell.vertical_alignment = WD_CELL_VERTICAL_ALIGNMENT.CENTER


def add_page_field(paragraph):
    run = paragraph.add_run()
    fld_char = OxmlElement("w:fldChar")
    fld_char.set(qn("w:fldCharType"), "begin")
    instr = OxmlElement("w:instrText")
    instr.set(qn("xml:space"), "preserve")
    instr.text = " PAGE "
    separate = OxmlElement("w:fldChar")
    separate.set(qn("w:fldCharType"), "separate")
    text = OxmlElement("w:t")
    text.text = "1"
    end = OxmlElement("w:fldChar")
    end.set(qn("w:fldCharType"), "end")
    run._r.extend([fld_char, instr, separate, text, end])
    set_run_font(run, "宋体", 9, color=MUTED)


def set_page_number_start(section, start=1):
    sect_pr = section._sectPr
    pg_num = sect_pr.find(qn("w:pgNumType"))
    if pg_num is None:
        pg_num = OxmlElement("w:pgNumType")
        sect_pr.append(pg_num)
    pg_num.set(qn("w:start"), str(start))


def add_numbering(doc):
    numbering = doc.part.numbering_part.element
    abstract_id = 30
    num_id = 30
    abstract = OxmlElement("w:abstractNum")
    abstract.set(qn("w:abstractNumId"), str(abstract_id))
    multi = OxmlElement("w:multiLevelType")
    multi.set(qn("w:val"), "singleLevel")
    abstract.append(multi)
    lvl = OxmlElement("w:lvl")
    lvl.set(qn("w:ilvl"), "0")
    start = OxmlElement("w:start")
    start.set(qn("w:val"), "1")
    num_fmt = OxmlElement("w:numFmt")
    num_fmt.set(qn("w:val"), "decimal")
    lvl_text = OxmlElement("w:lvlText")
    lvl_text.set(qn("w:val"), "%1.")
    suff = OxmlElement("w:suff")
    suff.set(qn("w:val"), "tab")
    ppr = OxmlElement("w:pPr")
    tabs = OxmlElement("w:tabs")
    tab = OxmlElement("w:tab")
    tab.set(qn("w:val"), "num")
    tab.set(qn("w:pos"), "540")
    tabs.append(tab)
    ind = OxmlElement("w:ind")
    ind.set(qn("w:left"), "540")
    ind.set(qn("w:hanging"), "270")
    spacing = OxmlElement("w:spacing")
    spacing.set(qn("w:after"), "80")
    spacing.set(qn("w:line"), "300")
    spacing.set(qn("w:lineRule"), "auto")
    ppr.extend([tabs, ind, spacing])
    lvl.extend([start, num_fmt, lvl_text, suff, ppr])
    abstract.append(lvl)
    numbering.append(abstract)
    num = OxmlElement("w:num")
    num.set(qn("w:numId"), str(num_id))
    abstract_num_id = OxmlElement("w:abstractNumId")
    abstract_num_id.set(qn("w:val"), str(abstract_id))
    num.append(abstract_num_id)
    numbering.append(num)

    bullet_abstract_id = 31
    bullet_num_id = 31
    abstract_b = OxmlElement("w:abstractNum")
    abstract_b.set(qn("w:abstractNumId"), str(bullet_abstract_id))
    abstract_b.append(parse_xml(f'<w:multiLevelType {nsdecls("w")} w:val="singleLevel"/>'))
    lvl_b = OxmlElement("w:lvl")
    lvl_b.set(qn("w:ilvl"), "0")
    fmt_b = OxmlElement("w:numFmt")
    fmt_b.set(qn("w:val"), "bullet")
    text_b = OxmlElement("w:lvlText")
    text_b.set(qn("w:val"), "●")
    ppr_b = OxmlElement("w:pPr")
    tabs_b = OxmlElement("w:tabs")
    tab_b = OxmlElement("w:tab")
    tab_b.set(qn("w:val"), "num")
    tab_b.set(qn("w:pos"), "540")
    tabs_b.append(tab_b)
    ind_b = OxmlElement("w:ind")
    ind_b.set(qn("w:left"), "540")
    ind_b.set(qn("w:hanging"), "270")
    spacing_b = OxmlElement("w:spacing")
    spacing_b.set(qn("w:after"), "80")
    spacing_b.set(qn("w:line"), "300")
    spacing_b.set(qn("w:lineRule"), "auto")
    ppr_b.extend([tabs_b, ind_b, spacing_b])
    lvl_b.extend([fmt_b, text_b, ppr_b])
    abstract_b.append(lvl_b)
    numbering.append(abstract_b)
    num_b = OxmlElement("w:num")
    num_b.set(qn("w:numId"), str(bullet_num_id))
    abstract_num_id_b = OxmlElement("w:abstractNumId")
    abstract_num_id_b.set(qn("w:val"), str(bullet_abstract_id))
    num_b.append(abstract_num_id_b)
    numbering.append(num_b)
    return num_id, bullet_num_id


def apply_num(paragraph, num_id):
    ppr = paragraph._p.get_or_add_pPr()
    num_pr = OxmlElement("w:numPr")
    ilvl = OxmlElement("w:ilvl")
    ilvl.set(qn("w:val"), "0")
    num_id_el = OxmlElement("w:numId")
    num_id_el.set(qn("w:val"), str(num_id))
    num_pr.extend([ilvl, num_id_el])
    ppr.append(num_pr)


def style_document(doc):
    styles = doc.styles
    normal = styles["Normal"]
    normal.font.name = "宋体"
    normal._element.rPr.rFonts.set(qn("w:eastAsia"), "宋体")
    normal.font.size = Pt(11)
    normal.font.color.rgb = RGBColor.from_string(INK)
    normal.paragraph_format.space_before = Pt(0)
    normal.paragraph_format.space_after = Pt(6)
    normal.paragraph_format.line_spacing = 1.25
    normal.paragraph_format.widow_control = True

    for name, size, color, before, after in [
        ("Heading 1", 16, MID_BLUE, 18, 10),
        ("Heading 2", 13, MID_BLUE, 14, 7),
        ("Heading 3", 12, BLUE, 10, 5),
    ]:
        style = styles[name]
        style.font.name = "PingFang SC"
        style._element.rPr.rFonts.set(qn("w:eastAsia"), "PingFang SC")
        style.font.size = Pt(size)
        style.font.bold = True
        style.font.color.rgb = RGBColor.from_string(color)
        style.paragraph_format.space_before = Pt(before)
        style.paragraph_format.space_after = Pt(after)
        style.paragraph_format.keep_with_next = True
        style.paragraph_format.keep_together = True

    title = styles["Title"]
    title.font.name = "PingFang SC"
    title._element.rPr.rFonts.set(qn("w:eastAsia"), "PingFang SC")
    title.font.size = Pt(28)
    title.font.bold = True
    title.font.color.rgb = RGBColor.from_string(BLUE)
    title.paragraph_format.space_before = Pt(0)
    title.paragraph_format.space_after = Pt(12)
    title.paragraph_format.alignment = WD_ALIGN_PARAGRAPH.CENTER
    title_ppr = title._element.get_or_add_pPr()
    title_border = title_ppr.find(qn("w:pBdr"))
    if title_border is not None:
        title_ppr.remove(title_border)

    subtitle = styles["Subtitle"]
    subtitle.font.name = "PingFang SC"
    subtitle._element.rPr.rFonts.set(qn("w:eastAsia"), "PingFang SC")
    subtitle.font.size = Pt(15)
    subtitle.font.color.rgb = RGBColor.from_string(MUTED)
    subtitle.paragraph_format.space_after = Pt(12)
    subtitle.paragraph_format.alignment = WD_ALIGN_PARAGRAPH.CENTER


def configure_section(section):
    section.page_width = Cm(21.0)
    section.page_height = Cm(29.7)
    section.left_margin = Inches(1273 / 1440)
    section.right_margin = Inches(1273 / 1440)
    section.top_margin = Cm(2.0)
    section.bottom_margin = Cm(2.0)
    section.header_distance = Inches(0.49)
    section.footer_distance = Inches(0.49)


def setup_running_furniture(section):
    section.header.is_linked_to_previous = False
    header = section.header
    p = header.paragraphs[0]
    p.text = ""
    p.paragraph_format.space_after = Pt(2)
    table = header.add_table(rows=1, cols=2, width=Inches(6.5))
    set_table_geometry(table, [7100, 2260], indent=0)
    table.style = "Table Grid"
    for cell in table.rows[0].cells:
        set_cell_shading(cell, WHITE)
        tc_pr = cell._tc.get_or_add_tcPr()
        borders = tc_pr.find(qn("w:tcBorders"))
        if borders is None:
            borders = OxmlElement("w:tcBorders")
            tc_pr.append(borders)
        for edge in ("top", "left", "right", "insideH", "insideV"):
            edge_el = OxmlElement(f"w:{edge}")
            edge_el.set(qn("w:val"), "nil")
            borders.append(edge_el)
        bottom = OxmlElement("w:bottom")
        bottom.set(qn("w:val"), "single")
        bottom.set(qn("w:sz"), "4")
        bottom.set(qn("w:color"), "B9C7D3")
        borders.append(bottom)
    left = table.cell(0, 0).paragraphs[0]
    left.alignment = WD_ALIGN_PARAGRAPH.LEFT
    set_run_font(left.add_run(f"{SOFTWARE_NAME} {VERSION}"), "宋体", 9, bold=True, color=MUTED)
    right = table.cell(0, 1).paragraphs[0]
    right.alignment = WD_ALIGN_PARAGRAPH.RIGHT
    set_run_font(right.add_run("第 "), "宋体", 9, color=MUTED)
    add_page_field(right)
    set_run_font(right.add_run(" 页"), "宋体", 9, color=MUTED)

    section.footer.is_linked_to_previous = False
    fp = section.footer.paragraphs[0]
    fp.alignment = WD_ALIGN_PARAGRAPH.CENTER
    fp.paragraph_format.space_before = Pt(3)
    set_run_font(fp.add_run(f"{RIGHTSHOLDER} | 软件著作权登记技术文档"), "宋体", 8.5, color=MUTED)


def add_body(doc, text, bold_lead=None, align=WD_ALIGN_PARAGRAPH.JUSTIFY, after=6):
    p = doc.add_paragraph()
    p.alignment = align
    p.paragraph_format.space_after = Pt(after)
    p.paragraph_format.line_spacing = 1.25
    p.paragraph_format.first_line_indent = Cm(0.74)
    if bold_lead and text.startswith(bold_lead):
        set_run_font(p.add_run(bold_lead), "宋体", 11, bold=True, color=INK)
        set_run_font(p.add_run(text[len(bold_lead):]), "宋体", 11, color=INK)
    else:
        set_run_font(p.add_run(text), "宋体", 11, color=INK)
    return p


def add_note(doc, label, text, fill=LIGHT_BLUE, color=BLUE):
    table = doc.add_table(rows=1, cols=1)
    set_table_geometry(table, [CONTENT_DXA])
    cell = table.cell(0, 0)
    set_cell_shading(cell, fill)
    p = cell.paragraphs[0]
    p.paragraph_format.space_after = Pt(0)
    set_run_font(p.add_run(f"{label}："), "PingFang SC", 10.5, bold=True, color=color)
    set_run_font(p.add_run(text), "宋体", 10.5, color=INK)
    doc.add_paragraph().paragraph_format.space_after = Pt(0)


def add_list(doc, items, numbered=False):
    global NEXT_NUM_ID
    if numbered:
        NEXT_NUM_ID += 1
        num_id = NEXT_NUM_ID
        numbering = doc.part.numbering_part.element
        num = OxmlElement("w:num")
        num.set(qn("w:numId"), str(num_id))
        abstract_num_id = OxmlElement("w:abstractNumId")
        abstract_num_id.set(qn("w:val"), "30")
        num.append(abstract_num_id)
        lvl_override = OxmlElement("w:lvlOverride")
        lvl_override.set(qn("w:ilvl"), "0")
        start_override = OxmlElement("w:startOverride")
        start_override.set(qn("w:val"), "1")
        lvl_override.append(start_override)
        num.append(lvl_override)
        numbering.append(num)
    else:
        num_id = BULLET_NUM_ID
    for item in items:
        p = doc.add_paragraph()
        apply_num(p, num_id)
        p.paragraph_format.space_after = Pt(4)
        p.paragraph_format.line_spacing = 1.25
        set_run_font(p.add_run(item), "宋体", 11, color=INK)


def add_table(doc, headers, rows, widths, font_size=9.5, header_fill=LIGHT_BLUE, aligns=None):
    table = doc.add_table(rows=1, cols=len(headers))
    table.style = "Table Grid"
    set_table_geometry(table, widths)
    hdr = table.rows[0]
    set_repeat_table_header(hdr)
    for i, value in enumerate(headers):
        cell = hdr.cells[i]
        set_cell_shading(cell, header_fill)
        p = cell.paragraphs[0]
        p.alignment = WD_ALIGN_PARAGRAPH.CENTER
        p.paragraph_format.space_after = Pt(0)
        p.paragraph_format.line_spacing = 1.1
        set_run_font(p.add_run(str(value)), "PingFang SC", font_size, bold=True, color=BLUE)
    for row_idx, row in enumerate(rows):
        cells = table.add_row().cells
        for i, value in enumerate(row):
            cell = cells[i]
            if row_idx % 2 == 1:
                set_cell_shading(cell, "FAFBFC")
            p = cell.paragraphs[0]
            p.alignment = aligns[i] if aligns else (WD_ALIGN_PARAGRAPH.CENTER if i == 0 else WD_ALIGN_PARAGRAPH.LEFT)
            p.paragraph_format.space_after = Pt(0)
            p.paragraph_format.line_spacing = 1.15
            set_run_font(p.add_run(str(value)), "宋体", font_size, color=INK)
    doc.add_paragraph().paragraph_format.space_after = Pt(0)
    return table


def add_figure(doc, image_path, caption, width=6.15):
    p = doc.add_paragraph()
    p.alignment = WD_ALIGN_PARAGRAPH.CENTER
    p.paragraph_format.space_after = Pt(4)
    p.paragraph_format.keep_with_next = True
    p.add_run().add_picture(str(image_path), width=Inches(width))
    cp = doc.add_paragraph()
    cp.alignment = WD_ALIGN_PARAGRAPH.CENTER
    cp.paragraph_format.space_before = Pt(0)
    cp.paragraph_format.space_after = Pt(8)
    cp.paragraph_format.keep_with_next = False
    set_run_font(cp.add_run(caption), "宋体", 9.5, color=MUTED)


def draw_box(ax, xy, width, height, title, subtitle="", fill="#E8EEF5", edge="#2E74B5"):
    x, y = xy
    patch = FancyBboxPatch((x, y), width, height, boxstyle="round,pad=0.012,rounding_size=0.02",
                           linewidth=1.2, edgecolor=edge, facecolor=fill)
    ax.add_patch(patch)
    ax.text(x + width / 2, y + height * 0.63, title, ha="center", va="center",
            fontsize=11, fontweight="bold", color="#1F4D78", fontproperties=FONT_PROP)
    if subtitle:
        ax.text(x + width / 2, y + height * 0.28, subtitle, ha="center", va="center",
                fontsize=8.2, color="#44515D", fontproperties=FONT_PROP, wrap=True)


def arrow(ax, start, end, text=""):
    ax.add_patch(FancyArrowPatch(start, end, arrowstyle="-|>", mutation_scale=12,
                                 linewidth=1.1, color="#617889"))
    if text:
        ax.text((start[0] + end[0]) / 2, (start[1] + end[1]) / 2 + 0.025, text,
                ha="center", va="center", fontsize=7.7, color="#526473", fontproperties=FONT_PROP)


def save_diagrams():
    plt.rcParams["axes.unicode_minus"] = False
    # Architecture: browser -> Go app (handlers/services) -> storage roots.
    fig, ax = plt.subplots(figsize=(10.5, 5.7), dpi=170)
    ax.set_xlim(0, 1); ax.set_ylim(0, 1); ax.axis("off")
    draw_box(ax, (0.03, 0.66), 0.21, 0.22, "浏览器客户端", "原生JS + CodeMirror 5\n多标签编辑 / diff / 文件树", "#F2F4F7")
    draw_box(ax, (0.31, 0.62), 0.24, 0.26, "Web服务层（Go单进程）", "net/http 路由 / 会话认证\nCSRF / 限流 / 审计 / 指标", "#E8EEF5")
    draw_box(ax, (0.63, 0.66), 0.18, 0.22, "配置根目录 A...N", "YAML/JSON/TOML/INI\n多根挂载 label=path", "#EAF3EE", "#2F6B5F")
    draw_box(ax, (0.33, 0.22), 0.20, 0.20, "数据目录 data/", "users.json / sessions.json\nprefs / 审计日志", "#FFF8E6", "#8A6A18")
    draw_box(ax, (0.66, 0.20), 0.26, 0.22, "辅助存储", ".config-editor-history 版本快照\n.config-editor-drafts 草稿\ngit 自动备份（可选）", "#F4EDED", "#9B1C1C")
    arrow(ax, (0.24, 0.77), (0.31, 0.77), "HTTP/JSON")
    arrow(ax, (0.55, 0.77), (0.63, 0.77), "原子写/读取")
    arrow(ax, (0.43, 0.62), (0.43, 0.42), "会话/偏好")
    arrow(ax, (0.52, 0.64), (0.70, 0.42), "快照/草稿")
    ax.text(0.5, 0.95, "Oconfig配置文件在线编辑平台总体架构", ha="center", fontsize=15, fontweight="bold",
            color="#172B3A", fontproperties=FONT_PROP)
    fig.tight_layout(); fig.savefig(IMG_DIR / "architecture.png", bbox_inches="tight", facecolor="white"); plt.close(fig)

    # Access-control model: admin / ad / ts.
    fig, ax = plt.subplots(figsize=(10.5, 5.6), dpi=170)
    ax.set_xlim(0, 1); ax.set_ylim(0, 1); ax.axis("off")
    draw_box(ax, (0.36, 0.70), 0.28, 0.17, "管理员 admin", "全部根目录读写、审计查询、指标", "#E8EEF5")
    draw_box(ax, (0.07, 0.42), 0.26, 0.17, "ad 组用户", "仅访问 ad= 根目录", "#EAF3EE", "#2F6B5F")
    draw_box(ax, (0.40, 0.42), 0.26, 0.17, "ts 组用户", "仅访问 ts= 根目录", "#EAF3EE", "#2F6B5F")
    draw_box(ax, (0.60, 0.70), 0.34, 0.17, "服务端统一判定", "登录建立会话时绑定组\n每个API按 label 前缀过滤", "#FFF8E6", "#8A6A18")
    draw_box(ax, (0.10, 0.12), 0.34, 0.15, "路径解析器 PathResolver", "label 白名单 / 绝对路径拒绝\n空字节拒绝 / 符号链接逃逸检查", "#F4EDED", "#9B1C1C")
    draw_box(ax, (0.56, 0.12), 0.34, 0.15, "文件级防护", "原子写 AtomicWrite\nETag 乐观锁 / 校验拦截", "#F4EDED", "#9B1C1C")
    arrow(ax, (0.44, 0.70), (0.22, 0.59), "分配口令")
    arrow(ax, (0.52, 0.70), (0.51, 0.59), "分配口令")
    arrow(ax, (0.64, 0.78), (0.72, 0.78), "")
    arrow(ax, (0.30, 0.42), (0.24, 0.27), "")
    arrow(ax, (0.50, 0.42), (0.68, 0.27), "")
    ax.text(0.5, 0.95, "账户分级与路径安全模型", ha="center", fontsize=15, fontweight="bold",
            color="#172B3A", fontproperties=FONT_PROP)
    fig.tight_layout(); fig.savefig(IMG_DIR / "access.png", bbox_inches="tight", facecolor="white"); plt.close(fig)

    # Save sequence with ETag optimistic lock.
    fig, ax = plt.subplots(figsize=(10.5, 5.7), dpi=170)
    ax.set_xlim(0, 1); ax.set_ylim(0, 1); ax.axis("off")
    xs = [0.12, 0.36, 0.60, 0.84]
    titles = ["编辑器", "保存处理器", "版本/审计", "配置文件"]
    for x, title in zip(xs, titles):
        ax.text(x, 0.92, title, ha="center", fontsize=10.5, fontweight="bold", color="#1F4D78", fontproperties=FONT_PROP)
        ax.plot([x, x], [0.12, 0.86], linestyle="--", linewidth=0.8, color="#AAB8C2")
    events = [
        (0.82, 0, 1, "POST /api/file + If-Match ETag"),
        (0.68, 1, 1, "校验语法 → 比对ETag → 不匹配则412拒绝"),
        (0.54, 1, 2, "生成版本快照 + 审计 + git commit"),
        (0.40, 1, 3, "AtomicWrite 临时文件 + rename"),
        (0.28, 3, 0, "新内容 + 新ETag 返回编辑器"),
        (0.17, 1, 0, "200 OK，草稿清除，定时器复位"),
    ]
    for y, src, dst, label in events:
        if src == dst:
            ax.add_patch(FancyArrowPatch((xs[src], y), (xs[src] + 0.10, y - 0.045),
                                         connectionstyle="arc3,rad=-0.55", arrowstyle="-|>",
                                         mutation_scale=10, linewidth=1.0, color="#617889"))
            ax.text(xs[src] + 0.13, y - 0.02, label, fontsize=8, color="#526473", fontproperties=FONT_PROP)
        else:
            direction = 1 if dst > src else -1
            start_x = xs[src] + 0.015 * direction
            end_x = xs[dst] - 0.015 * direction
            arrow(ax, (start_x, y), (end_x, y), label)
    ax.text(0.5, 0.98, "文件保存与冲突检测时序", ha="center", fontsize=15, fontweight="bold",
            color="#172B3A", fontproperties=FONT_PROP)
    fig.tight_layout(); fig.savefig(IMG_DIR / "sequence.png", bbox_inches="tight", facecolor="white"); plt.close(fig)

    # Deployment.
    fig, ax = plt.subplots(figsize=(10.5, 5.5), dpi=170)
    ax.set_xlim(0, 1); ax.set_ylim(0, 1); ax.axis("off")
    draw_box(ax, (0.03, 0.62), 0.20, 0.20, "运维/开发用户", "Chrome / Edge / Firefox\n内网或VPN访问", "#F2F4F7")
    draw_box(ax, (0.31, 0.52), 0.27, 0.34, "config-editor 服务器", "单个Go二进制（go:embed前端）\nsystemd托管 / TLS或反代终结\n:8080 提供Web与API", "#E8EEF5")
    draw_box(ax, (0.34, 0.12), 0.21, 0.18, "数据目录", "users/sessions/prefs\n审计日志JSONL", "#FFF8E6", "#8A6A18")
    draw_box(ax, (0.68, 0.56), 0.27, 0.24, "配置根目录集群", "应用A /etc/myapp\n应用B /opt/config\n版本快照与草稿随根存储", "#EAF3EE", "#2F6B5F")
    draw_box(ax, (0.68, 0.16), 0.27, 0.20, "可观测性", "/healthz 健康检查\n/version 版本\n/metrics Prometheus", "#F4EDED", "#9B1C1C")
    arrow(ax, (0.23, 0.72), (0.31, 0.72), "HTTPS")
    arrow(ax, (0.58, 0.72), (0.68, 0.72), "读写")
    arrow(ax, (0.44, 0.52), (0.44, 0.30), "读写")
    arrow(ax, (0.56, 0.56), (0.70, 0.36), "抓取")
    ax.text(0.5, 0.95, "推荐生产部署拓扑", ha="center", fontsize=15, fontweight="bold",
            color="#172B3A", fontproperties=FONT_PROP)
    fig.tight_layout(); fig.savefig(IMG_DIR / "deployment.png", bbox_inches="tight", facecolor="white"); plt.close(fig)


def add_heading(doc, text, level=1):
    p = doc.add_paragraph(style=f"Heading {level}")
    set_run_font(p.add_run(text), "PingFang SC", {1: 16, 2: 13, 3: 12}[level], bold=True,
                 color={1: MID_BLUE, 2: MID_BLUE, 3: BLUE}[level])
    return p


def build():
    save_diagrams()
    doc = Document()
    style_document(doc)
    global DECIMAL_NUM_ID, BULLET_NUM_ID, NEXT_NUM_ID
    DECIMAL_NUM_ID, BULLET_NUM_ID = add_numbering(doc)
    NEXT_NUM_ID = 40
    configure_section(doc.sections[0])

    # Cover.
    cover = doc.sections[0]
    cover.header.is_linked_to_previous = False
    cover.footer.is_linked_to_previous = False
    cover.header.paragraphs[0].text = ""
    cover.footer.paragraphs[0].text = ""
    doc.add_paragraph().paragraph_format.space_after = Pt(58)
    kicker = doc.add_paragraph()
    kicker.alignment = WD_ALIGN_PARAGRAPH.CENTER
    set_run_font(kicker.add_run("计算机软件著作权登记技术文档"), "PingFang SC", 13, bold=True, color=GOLD)
    title = doc.add_paragraph(style="Title")
    title.add_run(SOFTWARE_NAME)
    title_ppr = title._p.get_or_add_pPr()
    title_border = title_ppr.find(qn("w:pBdr"))
    if title_border is not None:
        title_ppr.remove(title_border)
    subtitle = doc.add_paragraph(style="Subtitle")
    subtitle.add_run("软件说明书（设计说明书及用户操作手册）")
    version = doc.add_paragraph()
    version.alignment = WD_ALIGN_PARAGRAPH.CENTER
    version.paragraph_format.space_before = Pt(12)
    version.paragraph_format.space_after = Pt(86)
    set_run_font(version.add_run(VERSION), "PingFang SC", 18, bold=True, color=ACCENT)

    meta = doc.add_table(rows=5, cols=2)
    meta.style = "Table Grid"
    set_table_geometry(meta, [2700, 6660])
    cover_rows = [
        ("软件著作权人", RIGHTSHOLDER),
        ("软件版本号", VERSION),
        ("文档类别", "软件鉴别材料 / 技术说明文档"),
        ("编制日期", GEN_DATE),
        ("文档状态", "登记申请稿（主体信息待申请人核定）"),
    ]
    for idx, (label, value) in enumerate(cover_rows):
        set_cell_shading(meta.cell(idx, 0), LIGHT_BLUE)
        p0 = meta.cell(idx, 0).paragraphs[0]; p0.alignment = WD_ALIGN_PARAGRAPH.CENTER
        set_run_font(p0.add_run(label), "PingFang SC", 10.5, bold=True, color=BLUE)
        p1 = meta.cell(idx, 1).paragraphs[0]; p1.alignment = WD_ALIGN_PARAGRAPH.LEFT
        set_run_font(p1.add_run(value), "宋体", 10.5, color=INK)
        for cell in meta.rows[idx].cells:
            set_cell_margins(cell, top=110, bottom=110, start=140, end=140)
    doc.add_paragraph().paragraph_format.space_after = Pt(0)
    cp = doc.add_paragraph()
    cp.alignment = WD_ALIGN_PARAGRAPH.CENTER
    cp.paragraph_format.space_before = Pt(28)
    set_run_font(cp.add_run(RIGHTSHOLDER), "宋体", 12, bold=True, color=MUTED)

    body_section = doc.add_section(WD_SECTION.NEW_PAGE)
    configure_section(body_section)
    set_page_number_start(body_section, 1)
    setup_running_furniture(body_section)

    # ---- 文档控制 ----
    add_heading(doc, "文档控制信息", 1)
    add_body(doc, "本说明书依据Oconfig（config-editor）项目当前仓库中的Go后端源码、内嵌前端脚本、模板、部署配置和接口说明编制，用于说明软件的开发目的、总体结构、主要功能、数据设计、运行环境、操作方法和安全机制。文档内容只陈述能够从项目材料核实的技术事实；著作权人和开发完成日期等客观信息由申请人最终核定。")
    add_table(doc, ["版本", "日期", "编制依据", "说明"], [
        ("V2.0", GEN_DATE, "config-editor项目仓库（Go 1.23，版本2.0.0）", "首次形成软件著作权登记说明书"),
    ], [1200, 1800, 3300, 3060], font_size=9.5)
    add_note(doc, "提交提示", "该文件是登记所需的“文档鉴别材料”之一，不替代在线申请表、申请确认签章页、营业执照等主体证明，也不替代源程序鉴别材料。提交前请先完成附录A和附录B中的核对项。", fill="FFF8E6", color=GOLD)

    add_heading(doc, "编制依据与交存说明", 2)
    add_body(doc, "《计算机软件著作权登记办法》第九条至第十一条规定，登记申请主要包括申请表、软件鉴别材料和相关证明文件；软件鉴别材料包括源程序和任何一种文档。一般交存时，程序和文档分别提交前、后各连续30页；不足60页的提交全部，除特定情况外文档每页不少于30行。官方依据：国家版权局部门规章公开页面（https://www.ncac.gov.cn/xxfb/flfg/bmgz/202410/t20241015_869486.html）。")
    add_list(doc, [
        "本说明书按A4纵向编排，页眉统一标注软件全称和版本号，正文页连续编号。",
        "如果最终文档不足60页，原则上提交全部文档；如果超过60页，可按官方要求整理前、后各连续30页。",
        "源程序材料应另行从最终定版代码中抽取，且软件名称、版本号、权利人和完成日期应与申请表保持一致。",
        "提交机构和在线系统可能更新操作细节，正式提交前应再次核对中国版权保护中心当期要求。",
    ])

    add_heading(doc, "内容目录", 1)
    add_list(doc, [
        "1 引言", "2 软件概述", "3 运行环境", "4 总体设计", "5 功能设计",
        "6 数据设计", "7 用户操作说明", "8 服务API使用说明", "9 安全设计",
        "10 异常处理与日志", "11 安装部署与维护", "12 测试与验收建议",
        "13 技术特点与独创性说明", "附录A 软著申请基础信息核对表", "附录B 提交材料检查清单",
        "附录C 主要接口清单", "附录D 功能与源代码对应关系", "附录E 界面视图清单",
    ], numbered=False)

    # ---- 1 引言 ----
    add_heading(doc, "1 引言", 1)
    add_heading(doc, "1.1 编写目的", 2)
    add_body(doc, "本说明书面向软件著作权登记审查、企业知识产权管理、系统部署人员和最终用户，完整描述Oconfig配置文件在线编辑平台软件的设计与使用方式。通过本说明书，读者可以了解软件解决的问题、技术组成、功能边界、用户角色、主要业务流程、数据存储方式和部署条件，并能够按照操作步骤完成登录、文件浏览、在线编辑、语法校验、搜索替换、版本历史恢复、上传下载、草稿恢复、修改密码和审计查询等操作。")
    add_heading(doc, "1.2 软件命名", 2)
    add_table(doc, ["项目", "拟登记内容"], [
        ("软件全称", SOFTWARE_NAME),
        ("软件简称", "config-editor"),
        ("版本号", VERSION),
        ("软件类别", "应用软件 / 配置管理与运维工具软件"),
        ("开发团队", "由公司运维开发团队进行开发"),
    ], [2100, 7260])
    add_heading(doc, "1.3 术语和缩略语", 2)
    add_table(doc, ["术语", "说明"], [
        ("配置根目录", "软件受管磁盘目录的挂载单位，以label=path形式注册，如demo=/opt/config；所有文件操作限定在根目录之内。"),
        ("B/S架构", "浏览器/服务器结构，客户端只需现代浏览器，无需安装插件。"),
        ("ETag乐观锁", "保存文件时携带读取时获得的实体校验值，服务端比对不一致则拒绝覆盖，用于多人并发编辑冲突检测。"),
        ("原子写", "先写临时文件再调用rename(2)替换的落盘方式，进程中断不会产生半写损坏文件。"),
        ("版本快照", "每次保存、上传、恢复、删除前自动留存的内容副本，按文件保留最近100版，存于根目录隐藏文件夹。"),
        ("草稿", "编辑过程中自动保存的临时内容，正常保存后自动清除，过期时间7天。"),
        ("CSRF", "跨站请求伪造防护机制，会话建立时签发令牌，状态变更请求必须携带。"),
        ("bcrypt", "自适应口令哈希算法，用户口令以摘要形式存储，系统不保存明文。"),
    ], [1800, 7560])

    # ---- 2 软件概述 ----
    add_heading(doc, "2 软件概述", 1)
    add_note(doc, "开发团队", "本软件由北京胤康科技有限公司运维开发团队进行开发。")
    add_heading(doc, "2.1 开发背景", 2)
    add_body(doc, "应用系统的运行参数通常以YAML、JSON、TOML、INI等格式的配置文件保存在服务器上。传统修改方式需要运维人员通过SSH登录主机，使用vi等文本工具编辑，缺少语法校验、容易误改格式，修改后没有留痕，出错难以回退，多人同时编辑还可能互相覆盖。Oconfig为这类场景提供统一的Web管理入口：把一台或多台服务器上的配置目录挂载为受管根目录，在浏览器中完成带语法校验的编辑、全文搜索、批量替换、版本管理与审计追踪，并以单个二进制文件交付，降低部署和运维成本。")
    add_heading(doc, "2.2 建设目标", 2)
    add_list(doc, [
        "建立集中式的配置文件Web编辑入口，替代分散的SSH手工编辑。",
        "提供YAML/JSON/TOML/INI等多种格式的语法校验，保存前拦截格式错误。",
        "每次变更自动生成版本快照，支持对比与一键恢复，误操作可回退。",
        "提供全文搜索与批量替换能力，支持正则、大小写开关和替换前预览。",
        "通过ETag乐观锁、组权限隔离和完整审计日志保障多人协作安全。",
        "以单个Go二进制交付，无运行时依赖，支持容器化和systemd部署。",
    ])
    add_heading(doc, "2.3 适用对象", 2)
    add_table(doc, ["用户类型", "典型职责", "主要使用范围"], [
        ("管理员", "配置管理、账号管理、安全治理", "访问全部根目录，查询审计日志和运行指标"),
        ("ad组用户", "应用运维人员", "仅访问ad标签挂载的根目录，日常编辑与校验"),
        ("ts组用户", "技术支持人员", "仅访问ts标签挂载的根目录，日常编辑与校验"),
        ("外部系统", "监控、发布或巡检集成", "通过/healthz、/version、/metrics端点获取状态"),
    ], [1800, 3000, 4560])
    add_heading(doc, "2.4 软件边界", 2)
    add_body(doc, "本软件负责配置文件的在线浏览、编辑、校验、搜索、替换、版本快照、草稿暂存、上传下载、用户认证、组级权限隔离和操作审计。它不负责执行配置文件（配置由目标应用自身加载），不提供进程管理或服务重启能力，也不替代git等版本控制系统——根目录若是git仓库，软件在每次变更后追加一次自动提交作为辅助备份。软件只读写启动时注册的根目录和数据目录，不访问其他磁盘位置。")

    # ---- 3 运行环境 ----
    add_heading(doc, "3 运行环境", 1)
    add_heading(doc, "3.1 开发环境", 2)
    add_table(doc, ["类别", "技术/工具", "用途"], [
        ("后端语言", "Go 1.23", "实现HTTP服务、业务逻辑与文件操作"),
        ("Web框架", "Go标准库 net/http", "路由、中间件与静态资源服务，不依赖第三方框架"),
        ("前端技术", "原生JavaScript、CodeMirror 5", "语法高亮编辑器、多标签页与diff视图"),
        ("资源嵌入", "go:embed", "将模板与静态资源编入单一二进制"),
        ("解析库", "yaml.v3、encoding/json、BurntSushi/toml", "YAML/JSON/TOML语法校验"),
        ("安全库", "golang.org/x/crypto/bcrypt", "口令哈希存储"),
        ("构建工具", "make、Docker（distroless）", "本地构建、测试与容器镜像"),
        ("部署方式", "systemd单元文件", "生产环境进程托管与沙箱加固"),
    ], [1500, 3600, 4260], font_size=9.2)
    add_heading(doc, "3.2 服务器端运行条件", 2)
    add_list(doc, [
        "操作系统：Linux/Unix服务器，推荐64位Linux；软件为零CGO纯静态编译，亦可运行于macOS等系统。",
        "运行时：无需独立运行时环境，编译产物为单个可执行文件。",
        "存储：至少一个可读写的配置根目录；数据目录（默认./data）需可写，用于用户、会话与偏好数据。",
        "网络：监听地址与端口可配置（默认127.0.0.1:8080），对外服务建议由nginx等反向代理终结TLS。",
        "可选：配置根目录为git仓库时自动启用变更备份提交，可用参数关闭。",
    ])
    add_heading(doc, "3.3 客户端运行条件", 2)
    add_body(doc, "客户端为现代Web浏览器，无需安装任何插件。建议使用当前受支持版本的Chrome、Edge或Firefox，桌面分辨率建议不低于1366×768。浏览器需启用Cookie以维持登录会话，并允许JavaScript运行以使用编辑器、文件树与diff视图等交互功能。")
    add_heading(doc, "3.4 关键启动参数", 2)
    add_table(doc, ["参数/环境变量", "必填", "默认值", "用途"], [
        ("位置参数 / CONFIG_EDITOR_ROOT", "是", "无", "配置根目录，label=path格式，可注册多个"),
        ("-user / CONFIG_EDITOR_USER", "否", "admin", "管理员用户名"),
        ("-pass / CONFIG_EDITOR_PASS", "否", "admin123", "管理员初始口令，首启seed为bcrypt哈希"),
        ("-ad_pass / -ts_pass", "否", "空", "ad组/ts组用户口令，留空则该组不开放"),
        ("-port / CONFIG_EDITOR_PORT", "否", "8080", "HTTP监听端口"),
        ("-host / CONFIG_EDITOR_HOST", "否", "127.0.0.1", "监听地址"),
        ("-data-dir / CONFIG_EDITOR_DATA_DIR", "否", "./data", "用户/会话/偏好持久化目录"),
        ("-audit / CONFIG_EDITOR_AUDIT", "否", "audit.log", "审计日志路径，留空禁用"),
        ("-tls-cert / -tls-key", "否", "空", "内置TLS证书，需成对提供"),
        ("-no-git / -max-body", "否", "false / 10MB", "关闭git备份 / 请求体上限"),
    ], [2700, 900, 1800, 3960], font_size=8.8)

    # ---- 4 总体设计 ----
    add_heading(doc, "4 总体设计", 1)
    add_heading(doc, "4.1 系统架构", 2)
    add_body(doc, "软件采用B/S三层结构：浏览器端以原生JavaScript和CodeMirror组件实现编辑器、文件树、diff视图等交互界面；Go服务进程承载全部业务逻辑，包括会话认证、CSRF校验、限流、路径解析、文件读写、语法校验、搜索替换、版本快照、草稿管理、审计与指标；存储层由配置根目录（受管配置文件与随根存储的版本/草稿数据）和数据目录（用户口令哈希、会话、偏好、审计日志）组成。前端资源通过go:embed嵌入二进制，部署时只有一个可执行文件。")
    add_figure(doc, IMG_DIR / "architecture.png", "图4-1 Oconfig配置文件在线编辑平台总体架构")
    add_heading(doc, "4.2 模块划分", 2)
    add_table(doc, ["层级", "模块", "主要职责"], [
        ("表现层", "登录页、编辑器主界面（文件树/多标签/工具栏/弹窗）", "展示文件树与配置内容，接收编辑、保存、上传等操作"),
        ("接口层", "handlers_files / handlers_search / handlers_history / handlers_transfer / handlers_user / handlers_draft / handlers_validate / handlers_tree / handlers_audit / handlers_ops", "解析请求参数，执行权限与输入校验，编排业务流程"),
        ("安全层", "会话认证、CSRF中间件、登录限流、路径解析器", "验证身份与组权限，拦截目录穿越、空字节与符号链接逃逸"),
        ("服务层", "版本历史存储、草稿存储、搜索执行器、语法校验器、git跟踪器、审计写入器、指标采集", "实现快照、草稿、全文检索、多格式校验等核心业务"),
        ("数据层", "配置根目录 + 数据目录", "配置文件本体与用户/会话/偏好/审计数据落盘"),
    ], [1300, 4200, 3860], font_size=8.7)
    add_heading(doc, "4.3 数据流", 2)
    add_body(doc, "用户登录成功后，服务端创建带组标识的会话并下发HttpOnly Cookie；此后每个请求经会话校验与CSRF校验后进入业务处理器。读取文件时按label定位根目录并返回内容与ETag；保存时先做语法校验，再比对ETag防止并发覆盖，通过后依次写版本快照、审计条目和git提交，最后以原子写方式落盘并清除该文件草稿。搜索请求由文件收集器扫描授权范围内的文件，再交给搜索执行器做字面量或正则匹配；替换支持先以dry-run模式返回diff预览，确认后二次提交执行。编辑过程中前端每30秒将未保存内容以草稿形式暂存到服务端，重新打开文件时提示恢复。")
    add_heading(doc, "4.4 部署拓扑", 2)
    add_figure(doc, IMG_DIR / "deployment.png", "图4-2 推荐生产部署拓扑")

    # ---- 5 功能设计 ----
    add_heading(doc, "5 功能设计", 1)
    add_heading(doc, "5.1 身份认证与账户体系", 2)
    add_body(doc, "登录接口接收用户名和口令，服务端优先与数据目录中users.json保存的bcrypt哈希比对；首次启动时环境变量口令自动seed为哈希，此后以哈希为准。登录成功创建24小时有效会话并绑定组权限。连续失败触发IP限速与账号短时冻结。用户可在界面内自助修改口令：验证旧口令、确认新口令满足最小长度后落盘，并立即吊销该用户的其他会话，仅保留当前会话。会话镜像到数据目录，服务重启后在线用户不掉线。")
    add_heading(doc, "5.2 文件树与多标签编辑", 2)
    add_body(doc, "左侧文件树按注册顺序展示多个根目录，支持目录展开折叠与关键字过滤；右侧为多标签编辑区，可同时打开多个文件并行编辑。编辑器基于CodeMirror实现YAML/JSON语法高亮、行号、撤销重做和括号匹配，并提供深浅两种主题。收藏与最近访问列表按用户保存在服务端，跨设备一致。")
    add_heading(doc, "5.3 语法校验", 2)
    add_body(doc, "校验器覆盖九类扩展名：YAML（yaml.v3）、JSON（encoding/json）、TOML（BurntSushi/toml）以及INI风格（.ini/.conf/.cfg/.env/.properties，自研行级解析）。保存与上传前强制校验，错误信息带行号定位，前端行内标红提示；用户也可单独触发校验而不保存。")
    add_heading(doc, "5.4 版本历史与恢复", 2)
    add_body(doc, "每次保存、上传、恢复和删除操作前，服务端自动将原内容留存为版本快照，每文件滚动保留最近100版。历史窗口以表格列出各版本的时间、操作者、动作与说明；点击版本可在双栏diff视图中与当前内容比对；确认后一键恢复到任意历史版本，恢复动作本身也会生成新快照，保证操作可追溯、可再次回退。")
    add_figure(doc, IMG_DIR / "sequence.png", "图5-1 文件保存与冲突检测时序")
    add_heading(doc, "5.5 搜索与批量替换", 2)
    add_body(doc, "搜索范围限定在当前用户有权访问的根目录内，支持字面量与正则两种模式、大小写开关，以及按文件名glob过滤。批量替换提供dry-run预览：服务端返回每处替换的前后diff，用户确认后二次提交才真正写入；每次写入同样经过语法校验、快照、审计与原子写流程。")
    add_heading(doc, "5.6 上传与下载", 2)
    add_body(doc, "上传以multipart表单批量提交，目标目录由参数指定；服务端对每个文件名做净化处理（仅保留basename），逐个执行语法校验后原子写入，校验失败的文件被拒绝并逐条反馈。下载支持单文件直接下载与目录递归打包ZIP流式下载，打包时自动跳过版本快照、草稿等内部目录。")
    add_heading(doc, "5.7 自动保存与草稿恢复", 2)
    add_body(doc, "编辑器内容变更30秒后自动将当前内容以草稿形式PUT到服务端（绑定用户与文件路径），窗口失焦时立即保存。重新打开文件时若存在草稿且与磁盘内容不同，弹窗提示恢复或丢弃；正常保存成功后服务端自动清除草稿。草稿按文件路径散列存储于根目录隐藏文件夹，7天过期，由后台协程周期清理。")
    add_heading(doc, "5.8 审计与可观测性", 2)
    add_body(doc, "所有敏感操作（登录、保存、删除、重命名、复制、上传、下载、恢复、替换、改密）写入JSONL审计日志，字段含时间、用户、动作、路径、来源IP、会话与请求标识；管理员可按用户、动作、路径过滤查询。运行指标以Prometheus格式经/metrics暴露（仅管理员），健康检查/healthz与版本/version端点供负载均衡和监控编排使用。")
    add_figure(doc, IMG_DIR / "access.png", "图5-2 账户分级与路径安全模型")

    # ---- 6 数据设计 ----
    add_heading(doc, "6 数据设计", 1)
    add_heading(doc, "6.1 存储模式", 2)
    add_body(doc, "软件不依赖数据库服务，全部数据以文件形式落盘，分为两类位置：配置根目录保存配置文件本体，以及随根存储的版本快照（.config-editor-history）与草稿（.config-editor-drafts）隐藏目录；数据目录保存跨根共享的运行数据，包括用户口令哈希（users.json）、会话镜像（sessions.json）、按用户散列命名的偏好文件和JSONL审计日志。所有写入均采用临时文件加rename的原子写方式。")
    add_heading(doc, "6.2 核心数据实体", 2)
    add_table(doc, ["实体", "关键字段", "用途"], [
        ("Session", "Username、Groups、CSRFToken、CreatedAt", "登录会话，含组权限与CSRF令牌，24小时过期"),
        ("UserStore", "username → bcrypt哈希", "账户口令摘要表，支持运行时修改"),
        ("UserPrefs", "Favorites、Recents、Theme", "用户收藏、最近访问与主题偏好"),
        ("FileVersion", "ID、Path、Action、User、CreatedAt、Size、Checksum、Content", "版本快照元数据与内容，每文件保留100版"),
        ("Draft", "Path、User、Content、UpdatedAt", "自动保存草稿，7天过期"),
        ("AuditEntry", "Time、User、Action、Path、IP、SessionID、RequestID、LinesChanged", "操作审计条目，JSONL追加"),
        ("Metrics", "请求计数、操作计数、审计写入计数", "运行指标，Prometheus格式暴露"),
    ], [1800, 4000, 3560], font_size=8.9)
    add_heading(doc, "6.3 关键约束", 2)
    add_list(doc, [
        "口令只存bcrypt摘要，users.json权限0600，任何路径不保存明文口令。",
        "会话令牌与CSRF令牌均为加密随机数；会话文件重启后恢复，过期会话由后台协程清除。",
        "版本快照按文件路径散列索引，滚动保留最近100版，超出自动淘汰最旧版本。",
        "草稿与快照目录列入下载打包与搜索的排除清单，不会泄露内部数据。",
        "所有落盘走原子写（临时文件+rename），断电或进程中断不产生半写文件。",
    ])
    add_heading(doc, "6.4 程序标识", 2)
    add_body(doc, "系统使用label/path形式的相对路径标识受管文件（如demo/app.yaml）：label定位根目录，余下部分为根内路径。路径解析器在每个文件操作前执行统一校验——label必须在注册白名单内、拒绝绝对路径与..穿越、拒绝空字节、符号链接经真实路径解析后必须仍位于根目录内。组权限按label前缀判定，受限用户只能访问本组根目录下的路径。")

    # ---- 7 用户操作说明 ----
    add_heading(doc, "7 用户操作说明", 1)
    add_heading(doc, "7.1 首次启动与初始账户", 2)
    add_body(doc, "首次启动时以位置参数注册至少一个配置根目录，并通过环境变量或命令行参数设定管理员初始口令。服务首次启动会把初始口令seed为bcrypt哈希写入数据目录，此后以哈希文件为准，修改口令也在界面内完成。生产环境应使用强口令，并通过反向代理或参数关闭默认监听以外的暴露面。")
    add_heading(doc, "7.2 登录系统", 2)
    add_list(doc, [
        "在浏览器中打开系统地址，例如https://config.internal.example:8080。",
        "在登录页输入用户名和口令。",
        "单击“登录”按钮。验证成功后进入编辑器主界面。",
        "若连续多次输入错误，系统触发IP限速与账号短时冻结，应稍后重试并核对账户状态。",
    ], numbered=True)
    add_heading(doc, "7.3 主界面布局", 2)
    add_body(doc, "主界面由左侧文件树、顶部工具区、多标签编辑区和底部状态栏组成。左侧文件树按根目录组织，提供收藏、最近访问与目录过滤；顶部区域提供保存、校验、格式化、搜索替换、历史版本、上传下载入口和用户菜单；编辑区支持同时打开多个文件；状态栏显示当前文件路径、光标位置与保存状态。")
    add_table(doc, ["区域", "显示内容", "常用操作"], [
        ("文件树", "根目录、文件夹、配置文件", "展开目录、打开文件、收藏、上传、下载"),
        ("编辑区", "语法高亮的配置内容（多标签）", "编辑、撤销重做、格式化JSON、切换主题"),
        ("工具栏", "保存、校验、历史、搜索替换入口", "保存当前文件、查看版本、全局搜索"),
        ("用户菜单", "当前用户与偏好", "修改密码、退出登录"),
    ], [1700, 3700, 3960])
    add_heading(doc, "7.4 浏览与打开文件", 2)
    add_list(doc, [
        "在左侧文件树中按根目录与文件夹逐层展开。",
        "在过滤框输入关键字可快速定位文件名。",
        "单击文件在编辑区新标签打开；重复点击切换到已开标签。",
        "星标按钮可将常用文件加入收藏，收藏与最近访问按账户在服务端同步。",
    ], numbered=True)
    add_heading(doc, "7.5 编辑与保存", 2)
    add_list(doc, [
        "在编辑区修改内容；编辑器提供YAML/JSON语法高亮与行号。",
        "单击“校验”可随时检查语法，错误行内标红并给出行号。",
        "单击“保存”（或快捷键Ctrl/Cmd+S）提交修改。",
        "若他人已先修改该文件，系统返回冲突提示，应刷新后重试，避免覆盖他人改动。",
        "保存成功后状态栏更新，未保存标记消失，草稿自动清除。",
    ], numbered=True)
    add_note(doc, "操作风险", "保存操作直接作用于受管配置文件，目标应用通常在下一次加载时读取新内容。生产环境修改前应确认影响范围，利用版本历史保留回退能力。", fill="F4EDED", color=RED)
    add_heading(doc, "7.6 语法校验", 2)
    add_body(doc, "校验功能覆盖YAML、JSON、TOML以及.ini/.conf/.cfg/.env/.properties九类文件。保存与上传前系统强制校验，格式错误将被拒绝落盘；用户也可在不保存的情况下手动触发校验，错误信息包含行号，编辑器同步标红定位，便于快速修复缩进、缺引号、重复键等常见问题。")
    add_heading(doc, "7.7 搜索与批量替换", 2)
    add_list(doc, [
        "从工具栏打开搜索面板，输入关键字或正则表达式。",
        "按需开启大小写敏感、正则模式与文件名glob过滤。",
        "结果列表按文件分组显示命中行；单击跳转到对应位置。",
        "批量替换先执行“预览”：系统返回每处替换的前后对照。",
        "确认无误后提交执行；每处写入均经过校验、快照与审计流程。",
    ], numbered=True)
    add_heading(doc, "7.8 历史版本与恢复", 2)
    add_list(doc, [
        "打开目标文件后单击“历史”按钮，系统列出该文件的全部版本快照。",
        "版本表显示时间、操作者、动作（保存/上传/恢复/删除）与说明。",
        "单击某版本，双栏视图对比所选版本与当前内容，差异行高亮。",
        "确认后单击“恢复”，系统以该版本内容生成新的保存动作。",
        "恢复本身也会留存快照，因此恢复操作同样可以再次回退。",
    ], numbered=True)
    add_heading(doc, "7.9 上传与下载", 2)
    add_list(doc, [
        "上传：在文件树中选择目标目录，单击上传按钮并选择一个或多个文件。",
        "服务端逐个校验语法并原子写入，失败文件逐条反馈原因。",
        "下载：文件右键菜单选择下载，直接获取单个文件。",
        "目录右键菜单选择下载，系统将目录递归打包为ZIP流式传输。",
    ], numbered=True)
    add_heading(doc, "7.10 草稿恢复", 2)
    add_body(doc, "编辑过程中系统每30秒自动保存草稿到服务端。如果浏览器异常关闭或会话中断，下次打开同一文件时系统检测到未恢复的草稿并弹窗提示：选择“恢复”将草稿内容载入编辑器继续编辑，选择“丢弃”则删除服务端草稿。文件正常保存后草稿自动清除，无需手工清理。")
    add_heading(doc, "7.11 修改密码与退出", 2)
    add_body(doc, "用户从右上角菜单打开修改密码窗口，输入旧口令与新口令（至少8位）提交。修改成功后系统吊销该用户在其他设备上的会话，仅保留当前会话。完成操作后应退出登录，尤其是在共享终端上；退出后访问受保护页面会重新跳转到登录页。")

    # ---- 8 服务API ----
    add_heading(doc, "8 服务API使用说明", 1)
    add_heading(doc, "8.1 适用场景", 2)
    add_body(doc, "除浏览器界面外，软件以JSON over HTTP形式暴露全部核心能力的编程接口，适用于发布系统自动更新配置、巡检脚本批量检查配置漂移、监控平台拉取健康与指标数据等集成场景。完整清单见附录C。")
    add_heading(doc, "8.2 认证方式", 2)
    add_list(doc, [
        "调用方先POST /login获取会话Cookie（HttpOnly）与CSRF令牌。",
        "后续请求携带Cookie，状态变更请求（POST/PUT/DELETE）需附加CSRF请求头。",
        "GET /api/file支持If-Match头实现与界面一致的乐观锁。",
        "会话24小时过期，过期后重新登录即可。",
    ], numbered=True)
    add_heading(doc, "8.3 响应约定", 2)
    add_body(doc, "成功请求返回2xx状态码与JSON正文；失败返回4xx/5xx与简短错误说明。常见状态码：401未登录或会话过期，403越权访问或CSRF校验失败，404路径不存在，412乐观锁冲突（他人已修改），413请求体超限，415不支持的文件类型。调用方应依据状态码处理失败，不依赖错误正文的措辞。")
    add_heading(doc, "8.4 运维端点", 2)
    add_table(doc, ["端点", "权限", "用途"], [
        ("/healthz", "公开", "健康检查，供负载均衡与探活"),
        ("/version", "公开", "返回软件版本号，供发布核对"),
        ("/metrics", "管理员", "Prometheus指标：请求计数、操作计数、审计写入"),
        ("/api/audit", "管理员", "审计日志查询，按用户/动作/路径过滤"),
    ], [2200, 1500, 5660])

    # ---- 9 安全设计 ----
    add_heading(doc, "9 安全设计", 1)
    add_heading(doc, "9.1 身份与口令安全", 2)
    add_body(doc, "用户口令以bcrypt哈希存储于数据目录（权限0600），系统任何位置不保存明文。首次启动时将环境变量设定的初始口令自动转换为哈希，此后以哈希文件为准、不再回退环境变量，删除哈希文件并重启即可重置为环境变量口令——这是有意的运维恢复路径。登录失败按IP限速并对账号短时冻结；口令修改立即吊销该用户其他会话。")
    add_heading(doc, "9.2 路径与文件安全", 2)
    add_list(doc, [
        "所有文件操作经统一路径解析器：label白名单、拒绝绝对路径与..穿越、拒绝空字节。",
        "符号链接先解析真实路径，解析结果必须仍位于根目录内，防止链接逃逸。",
        "落盘一律采用临时文件加rename的原子写，避免半写损坏。",
        "上传文件名净化为basename，请求体大小受max-body上限约束。",
        "搜索、替换、上传、下载、历史、草稿全部复用同一权限与路径校验，无绕过通道。",
    ])
    add_heading(doc, "9.3 会话与传输安全", 2)
    add_body(doc, "会话标识与CSRF令牌均为加密随机数；会话Cookie为HttpOnly属性，降低XSS窃取风险。状态变更请求强制携带CSRF令牌，防御跨站请求伪造。软件可内建TLS（成对提供证书与私钥），生产环境亦可在前置反向代理终结TLS；默认监听127.0.0.1，不主动暴露公网。")
    add_heading(doc, "9.4 权限判定", 2)
    add_body(doc, "账户分为管理员与ad、ts两个受限组。登录成功即将会话与组绑定，此后每个请求在业务处理器入口统一执行组权限判定：受限组只能访问本组label下的路径，管理员可访问全部根目录并独占审计查询与指标端点。前端对受限用户隐藏越权入口只是体验优化，最终以服务端判定为准。")
    add_heading(doc, "9.5 审计与可追溯", 2)
    add_body(doc, "登录、保存、删除、重命名、复制、上传、下载、恢复、替换、改密等敏感操作全部写入JSONL审计日志，记录时间、用户、动作、路径、来源IP、会话哈希与请求标识；配合版本快照与可选git自动提交，任一次配置变更均可回答“谁在何时改了什么、改之前是什么”。")
    add_heading(doc, "9.6 安全运维建议", 2)
    add_list(doc, [
        "以反向代理终结TLS，服务本身监听内网或本机地址。",
        "使用systemd沙箱单元（项目已提供）限制文件系统与网络访问面。",
        "初始口令仅作首次登录用途，上线后立即在界面内修改为强口令。",
        "定期备份配置根目录与数据目录；根目录启用git可获得额外一层变更历史。",
        "审计日志按企业要求归档轮转，纳入集中日志平台。",
        "为不同团队分配不同组账号与根目录，遵循最小授权原则。",
    ])

    # ---- 10 异常处理与日志 ----
    add_heading(doc, "10 异常处理与日志", 1)
    add_heading(doc, "10.1 统一错误处理", 2)
    add_body(doc, "处理器对可预期错误返回明确的4xx状态码与简短说明；未预期异常记录服务日志并返回受控的500响应，不向客户端泄露内部路径或堆栈。前端对401统一跳转登录，对412冲突提示刷新后重试，对校验错误定位到具体行号。")
    add_heading(doc, "10.2 常见异常", 2)
    add_table(doc, ["现象", "可能原因", "处理建议"], [
        ("无法登录", "口令错误、限速冻结、哈希文件与初始口令不一致", "核对口令；稍后重试；必要时删除users.json重启重置"),
        ("保存返回412", "他人已先修改该文件（ETag不匹配）", "刷新文件内容，合并改动后重新保存"),
        ("保存被拒：语法错误", "YAML缩进、JSON逗号、TOML格式等错误", "按错误行号修复后再保存"),
        ("403越权提示", "受限组访问了非本组根目录", "确认登录账号与目标label匹配"),
        ("上传失败415/413", "文件类型不在校验白名单或超过请求体上限", "核对扩展名与max-body设置"),
        ("草稿未出现", "编辑未满30秒或文件已正常保存", "草稿在保存成功后自动清除，属正常行为"),
        ("历史版本为空", "该文件尚无变更记录", "首次保存后即产生快照"),
    ], [2100, 3500, 3760], font_size=8.8)
    add_heading(doc, "10.3 日志分类", 2)
    add_body(doc, "软件产生三类留痕：标准错误上的运行日志（启动参数、监听地址、错误）；JSONL审计日志（用户操作流水，管理员可经界面查询）；Prometheus指标（请求与操作计数）。生产环境应将运行日志纳入journald或容器日志驱动，审计日志定期归档，并确保日志中不出现口令等敏感值。")

    # ---- 11 安装部署与维护 ----
    add_heading(doc, "11 安装部署与维护", 1)
    add_heading(doc, "11.1 安装准备", 2)
    add_list(doc, [
        "准备一台Linux服务器（或macOS主机），无需数据库与运行时环境。",
        "规划配置根目录：待管理配置文件的父目录，可多个；建议初始化为git仓库以获得自动备份。",
        "规划数据目录（默认./data）：存放用户哈希、会话与偏好，需可写并限制访问。",
        "确定管理员与各组用户初始口令，通过环境变量或参数注入。",
        "确定网络策略：直接暴露端口或由nginx/caddy终结TLS后反代到本服务。",
    ], numbered=True)
    add_heading(doc, "11.2 构建与本地运行", 2)
    add_list(doc, [
        "安装Go 1.23及以上工具链，执行make build生成可执行文件。",
        "创建演示根目录：mkdir -p demo-data。",
        "启动：./config-editor -pass 强口令 demo=./demo-data。",
        "浏览器访问http://127.0.0.1:8080，使用设定的账户登录。",
        "开发调试可执行make test（65个自动化测试）、make vet与make fuzz。",
    ], numbered=True)
    add_heading(doc, "11.3 生产模式部署", 2)
    add_list(doc, [
        "推荐systemd：使用项目提供的config-editor.service单元，凭据经EnvironmentFile注入。",
        "单元已含沙箱加固：低权限用户运行、只读访问系统目录、限定可写路径。",
        "容器部署：make docker生成distroless镜像，非root运行。",
        "在反向代理配置HTTPS，服务监听127.0.0.1，仅代理转发。",
        "首次登录后立即修改初始口令；按团队划分组账号与根目录。",
        "将/healthz接入探活，/metrics接入Prometheus，审计日志接入归档。",
    ], numbered=True)
    add_heading(doc, "11.4 备份与恢复", 2)
    add_body(doc, "备份对象为配置根目录与数据目录：根目录包含配置文件、版本快照与草稿，数据目录包含口令哈希、会话与偏好、审计日志。根目录若为git仓库，可直接以git方式备份或镜像。恢复时按原路径还原两个目录并重启服务；会话文件还原后在线用户不掉线。丢失users.json时系统会在下次启动重新seed环境变量口令，属预期恢复路径。")
    add_heading(doc, "11.5 升级维护", 2)
    add_body(doc, "升级流程：备份两个目录→替换二进制→重启→以/healthz与/version验证→抽查核心功能（登录、打开、保存、历史恢复）。版本数据格式向前兼容，快照与草稿目录按散列命名，跨版本可直接沿用。若用于软著新版本登记，应另行确认版本功能变化、完成日期和权利信息，保持申请材料与代码版本一致。")

    # ---- 12 测试与验收建议 ----
    add_heading(doc, "12 测试与验收建议", 1)
    add_heading(doc, "12.1 功能测试", 2)
    add_table(doc, ["测试域", "关键检查点", "期望结果"], [
        ("登录认证", "正确/错误口令、限流冻结、会话过期、重启不掉线", "身份判定正确，未登录无法访问受保护接口"),
        ("文件操作", "打开、保存、新建、重命名、复制、删除", "内容一致，操作均留快照与审计"),
        ("语法校验", "YAML/JSON/TOML/INI各类错误样例", "错误带行号，保存与上传被正确拦截"),
        ("搜索替换", "字面量/正则、大小写、glob、dry-run预览", "命中准确，替换经确认后写入"),
        ("版本历史", "列表、双栏diff、恢复、恢复再回退", "快照完整，恢复生成新版本"),
        ("上传下载", "多文件上传、类型拒绝、文件/目录ZIP下载", "上传逐件校验，ZIP不含内部目录"),
        ("草稿恢复", "30秒自动保存、异常关闭恢复、保存后清除", "草稿生命周期符合设计"),
        ("用户体系", "改密、旧会话吊销、偏好跨端同步", "改密后其他会话立即失效"),
    ], [1700, 3900, 3760], font_size=8.5)
    add_heading(doc, "12.2 安全测试", 2)
    add_list(doc, [
        "路径穿越：构造../、绝对路径、空字节、符号链接指向根外等请求，期望全部拒绝。",
        "越权：ad组账号访问ts组与非组内路径，期望403；审计与指标端点期望403。",
        "CSRF：状态变更请求不携带令牌，期望403。",
        "限流：连续错误登录触发IP限速与账号冻结。",
        "口令存储：检查users.json不含明文；改密后旧口令登录失败。",
        "并发冲突：双会话先后保存同一文件，后保存方收到412。",
    ])
    add_heading(doc, "12.3 兼容性与性能测试", 2)
    add_body(doc, "浏览器兼容应覆盖企业标准浏览器（Chrome/Edge/Firefox）的受支持版本。性能测试建议覆盖：大文件打开与保存（数MB级YAML）、多根目录数千文件的树加载与全文搜索耗时、批量上传下载、多用户并发编辑的乐观锁行为，以及长时间运行后的内存与句柄占用。软件各操作均为无状态文件读写加内存缓存，容量上限主要取决于磁盘与根目录规模，应在目标规模数据下实测确认。")
    add_heading(doc, "12.4 验收标准建议", 2)
    add_list(doc, [
        "安装与初始化流程可重复执行，启动参数有明确校验与错误提示。",
        "各账户角色只能访问授权范围内的根目录，越权请求全部返回403。",
        "保存、恢复、替换后的文件内容与预期一致，快照与审计记录完整。",
        "并发编辑冲突被乐观锁正确拦截，无静默覆盖。",
        "服务重启后会话与偏好保持，在线用户不掉线。",
        "使用说明、接口文档、版本号和最终交存代码保持一致。",
    ])

    # ---- 13 技术特点 ----
    add_heading(doc, "13 技术特点与独创性说明", 1)
    add_body(doc, "Oconfig围绕“配置文件集中治理”场景形成了完整的安全编辑工作流：把分散在多台主机上的手工编辑转换为带语法校验、版本快照、冲突检测和审计追踪的浏览器工作流。软件的技术特点不是单一的文件读写，而是对路径安全、数据完整性、并发协作和可追溯性的组合设计。")
    add_heading(doc, "13.1 单二进制交付与零依赖运行", 2)
    add_body(doc, "后端以Go标准库net/http实现全部Web能力，前端资源经go:embed编入二进制，零CGO编译为单个可执行文件：无运行时依赖、无外部数据库、镜像可为distroless。这使软件可以部署在最小化服务器与容器环境中，显著降低交付与升级成本。")
    add_heading(doc, "13.2 纵深路径安全模型", 2)
    add_body(doc, "所有文件操作收敛于统一路径解析器：label白名单、绝对路径与穿越拒绝、空字节拒绝、符号链接真实路径回根校验、上传文件名净化，配合组权限的label前缀判定，形成从请求参数到磁盘位置的全链路约束。搜索、替换、上传、下载、历史、草稿全部复用该校验，不留绕过通道。")
    add_heading(doc, "13.3 写路径完整性组合", 2)
    add_body(doc, "每次落盘由五道机制串联：语法校验拦截格式错误→ETag乐观锁拦截并发覆盖→版本快照保留回退点→原子写保证不会半写损坏→审计与可选git提交完成留痕。该组合使每一次配置变更都可校验、可回退、可追溯，是软件区别于通用文本编辑工具的核心价值。")
    add_heading(doc, "13.4 面向协作的账户与会话设计", 2)
    add_body(doc, "账户分为管理员与受限组，会话与组绑定并在服务端统一判定；口令bcrypt存储、修改即吊销其他会话、会话跨重启持久化；编辑中的草稿按用户与文件绑定暂存于服务端，异常关闭后可恢复。该设计同时满足多人共用平台的隔离性与连续性需求。")

    # ---- 附录A ----
    add_heading(doc, "附录A 软著申请基础信息核对表", 1)
    add_note(doc, "填写规则", "方括号字段必须由申请人依据营业执照、项目立项和实际发表情况填写。所有名称、版本、日期和权利信息应与在线申请表、源程序页眉和本说明书完全一致。", fill="FFF8E6", color=GOLD)
    add_table(doc, ["申请项", "建议/待填内容", "核对状态"], [
        ("软件全称", SOFTWARE_NAME, "建议确认"),
        ("软件简称", "config-editor", "建议确认"),
        ("版本号", VERSION, "仓库版本为2.0.0"),
        ("著作权人", RIGHTSHOLDER, "必须填写"),
        ("统一社会信用代码", "[请填写]", "必须填写"),
        ("开发完成日期", "[YYYY年MM月DD日]", "必须按事实填写"),
        ("开发团队", "公司运维开发团队", "已按申请人说明修改"),
        ("开发目的", "集中管理服务器配置文件，提供安全编辑、校验、版本管理与审计能力", "建议确认"),
        ("面向行业", "信息技术服务、互联网运维、企业IT管理", "可按业务调整"),
        ("主要功能", "在线编辑、语法校验、搜索替换、版本历史、上传下载、草稿恢复、审计追踪", "已核实"),
        ("编程语言", "Go、JavaScript、CSS、HTML", "已核实"),
        ("源程序规模", "约8,900行 / 47个Go、JS、CSS、HTML文件（申请前重新统计）", "参考值"),
        ("开发硬件环境", "[请填写实际开发设备CPU、内存、硬盘]", "必须按事实填写"),
        ("运行硬件环境", "Linux服务器；客户端为可联网的桌面电脑", "按实际部署调整"),
        ("开发操作系统", "[请填写实际开发操作系统]", "必须按事实填写"),
        ("运行平台", "Linux/Unix + Go静态二进制；现代Web浏览器", "按实际部署调整"),
    ], [1900, 5800, 1660], font_size=8.4)

    # ---- 附录B ----
    add_heading(doc, "附录B 提交材料检查清单", 1)
    checklist = [
        ("申请表", "已在中国版权保护中心系统填写，软件全称、简称、版本、日期、权利人一致"),
        ("签章页", "在线生成的申请确认签章页已按要求签章并扫描"),
        ("主体证明", "营业执照副本或统一社会信用代码证书扫描件清晰有效"),
        ("权属证明", "如为合作、委托、任务开发或继受取得，已准备对应合同/任务书/证明"),
        ("源程序材料", "按最终版本提取，页眉包含软件名和版本号，页码连续，满足交存页数和行数"),
        ("文档材料", "本说明书主体字段已填，页眉、版本、页码、内容和交存方式符合要求"),
        ("一致性", "申请表、源程序、说明书、权属证明中的名称、版本、权利人和日期一致"),
        ("敏感信息", "源代码和文档已检查口令、密钥、真实主机地址和不必要个人信息"),
        ("最终复核", "提交前已核对中国版权保护中心当前在线要求和格式提示"),
    ]
    add_table(doc, ["材料", "检查内容", "完成"], [(a, b, "□") for a, b in checklist], [1700, 6900, 760], font_size=8.9,
              aligns=[WD_ALIGN_PARAGRAPH.CENTER, WD_ALIGN_PARAGRAPH.LEFT, WD_ALIGN_PARAGRAPH.CENTER])
    add_heading(doc, "源程序材料建议", 2)
    add_body(doc, "源程序鉴别材料建议从最终定版分支生成，排除vendor、第三方库、静态资源vendor目录（CodeMirror）、构建产物和运行数据。建议优先选择能够连续体现核心业务的代码：路径解析与安全校验（files.go）、保存与乐观锁（handlers_files.go）、版本快照（history.go）、草稿（draft.go）、语法校验（validate.go）、搜索替换（search.go、search_exec.go）、账户与会话（passwords.go、auth.go）、审计（audit.go）与前端主脚本（app.js）。一般交存方式应按官方规则组织前、后各连续30页；不足60页时提交全部。")

    # ---- 附录C ----
    add_heading(doc, "附录C 主要接口清单", 1)
    api_rows = [
        ("页面", "GET/POST", "/login /logout", "登录页与登录/退出"),
        ("页面", "GET", "/", "编辑器主界面"),
        ("文件", "GET/POST", "/api/file?path=", "读取/保存文件（POST支持If-Match乐观锁）"),
        ("文件", "DELETE", "/api/file?path=", "删除文件（先留快照）"),
        ("文件", "POST", "/api/file/new", "新建文件"),
        ("文件", "POST", "/api/file/rename", "重命名/移动"),
        ("文件", "POST", "/api/dir/new", "新建目录"),
        ("文件", "POST", "/api/copy", "复制文件"),
        ("校验", "POST", "/api/validate", "语法校验（YAML/JSON/TOML/INI族）"),
        ("树", "GET", "/api/tree", "文件树（按组过滤）"),
        ("搜索", "GET/POST", "/api/search /api/replace", "搜索/批量替换（?dry_run=1预览）"),
        ("历史", "GET", "/api/history?path=[&id=]", "版本列表/单版本内容"),
        ("历史", "POST", "/api/history/restore", "恢复到指定版本"),
        ("传输", "GET", "/api/download?path=", "下载文件/目录ZIP"),
        ("传输", "POST", "/api/upload", "批量上传（multipart）"),
        ("草稿", "PUT/GET/DELETE", "/api/draft", "草稿保存/读取/丢弃"),
        ("用户", "POST", "/api/user/password", "修改密码（吊销其他会话）"),
        ("用户", "GET/PUT", "/api/user/prefs", "收藏/最近访问偏好同步"),
        ("审计", "GET", "/api/audit", "审计查询（管理员）"),
        ("运维", "GET", "/healthz /version /metrics", "健康/版本/指标（metrics管理员）"),
    ]
    add_table(doc, ["模块", "方法", "路径", "说明"], api_rows, [1100, 1400, 3600, 3260], font_size=7.8,
              aligns=[WD_ALIGN_PARAGRAPH.CENTER, WD_ALIGN_PARAGRAPH.CENTER, WD_ALIGN_PARAGRAPH.LEFT, WD_ALIGN_PARAGRAPH.LEFT])

    # ---- 附录D ----
    add_heading(doc, "附录D 功能与源代码对应关系", 1)
    mapping_rows = [
        ("应用装配与路由", "internal/app/app.go", "依赖装配、路由注册、口令验证与组映射"),
        ("配置解析", "internal/config/config.go", "命令行/环境变量解析与校验"),
        ("HTTP服务与TLS", "internal/server/server.go", "监听、超时与TLS配置"),
        ("版本信息", "internal/version/version.go", "版本号常量"),
        ("路径安全", "internal/app/files.go", "PathResolver：label白名单、穿越/空字节/符号链接防护、原子写"),
        ("文件读写接口", "internal/app/handlers_files.go", "读取/保存（If-Match）、新建、重命名、删除、复制、目录"),
        ("语法校验", "internal/app/validate.go + handlers_validate.go", "YAML/JSON/TOML/INI族校验与接口"),
        ("搜索替换", "internal/app/search.go + search_exec.go + handlers_search.go", "文件收集、字面量/正则匹配、dry-run与执行"),
        ("版本历史", "internal/app/history.go + handlers_history.go", "快照存储、版本列表、内容比对与恢复"),
        ("上传下载", "internal/app/handlers_transfer.go", "multipart上传、单文件与目录ZIP下载"),
        ("草稿", "internal/app/draft.go + handlers_draft.go", "自动保存草稿、恢复与TTL清理"),
        ("账户体系", "internal/app/passwords.go + handlers_user.go", "bcrypt存储、改密、用户偏好同步"),
        ("会话认证", "internal/app/auth.go", "会话创建校验、持久化、按用户吊销、登录限流"),
        ("中间件", "internal/app/middleware.go", "会话/CSRF/限流/请求日志"),
        ("审计", "internal/app/audit.go + handlers_audit.go", "JSONL审计写入与查询"),
        ("指标与健康", "internal/app/metrics.go + handlers_ops.go", "Prometheus指标、healthz、version"),
        ("文件树", "internal/app/tree.go + handlers_tree.go", "多根目录树构建与组过滤"),
        ("git自动备份", "internal/app/git.go", "变更后best-effort自动提交"),
        ("前端主脚本", "internal/app/templates/static/app.js", "编辑器、文件树、diff、历史弹窗、上传下载、草稿"),
        ("前端样式与模板", "internal/app/templates/editor.html、login.html、app.css", "界面结构与样式"),
    ]
    add_table(doc, ["功能", "源文件", "对应说明"], mapping_rows, [2000, 3900, 3460], font_size=7.7)

    # ---- 附录E ----
    add_heading(doc, "附录E 界面视图清单", 1)
    add_body(doc, "本说明书根据前端页面与组件源码编写。正式提交时，如果登记受理系统或代理机构要求提供界面截图，可从最终定版系统按以下清单采集，并确保截图中不出现真实口令、主机地址、内网域名或其他敏感数据。截图应与登记版本保持一致。")
    add_table(doc, ["序号", "建议视图", "应体现的功能"], [
        ("1", "登录页", "软件标识、用户名/口令输入和登录入口"),
        ("2", "编辑器主界面", "文件树、多标签编辑区、工具栏与状态栏"),
        ("3", "语法校验提示", "错误行内标红与行号定位"),
        ("4", "搜索与替换面板", "正则/大小写开关、结果分组、dry-run预览"),
        ("5", "历史版本弹窗", "版本表格、双栏diff对比与恢复按钮"),
        ("6", "上传对话框", "多文件选择与逐文件校验反馈"),
        ("7", "下载菜单", "单文件下载与目录ZIP打包入口"),
        ("8", "草稿恢复弹窗", "检测到草稿时的恢复/丢弃选择"),
        ("9", "修改密码窗口", "旧口令验证与新口令策略提示"),
        ("10", "审计查询界面", "按用户/动作/路径过滤的审计记录（管理员）"),
    ], [900, 2600, 5860], font_size=8.8)

    add_heading(doc, "结束语", 1)
    add_body(doc, "Oconfig通过单二进制交付、纵深路径安全、语法校验与乐观锁、版本快照与草稿恢复、组级权限隔离和完整审计留痕，为服务器配置文件治理提供了安全、可回退、可追溯的在线编辑工作流。本说明书覆盖软件的技术设计和用户操作，可作为软件著作权登记中的文档鉴别材料草稿。正式提交前，申请人应完成主体字段、权属事实、日期、截图和最终版本一致性核对。")

    props = doc.core_properties
    props.title = f"{SOFTWARE_NAME} {VERSION} 软件著作权登记说明书"
    props.subject = "计算机软件著作权登记文档鉴别材料"
    props.author = RIGHTSHOLDER
    props.keywords = "配置文件, 在线编辑, Go, 软件著作权"
    props.comments = "基于项目仓库生成；提交前需核定申请人主体信息。"
    doc.save(OUT)
    print(OUT)


if __name__ == "__main__":
    build()
