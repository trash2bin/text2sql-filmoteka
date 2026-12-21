#!/usr/bin/env python3
"""Сборка пояснительной записки: markdown из text/ -> docx по эталонному шаблону.

Стили, поля, нумерация заголовков и колонтитул берутся из template.docx (эталон
кафедры), поэтому в Word всё остаётся штатными стилями и правится руками.
"""

from __future__ import annotations

import re
import shutil
import subprocess
import sys
import tempfile
import zipfile
from dataclasses import dataclass, field
from pathlib import Path

from docx import Document
from docx.enum.style import WD_STYLE_TYPE
from docx.enum.table import WD_TABLE_ALIGNMENT
from docx.enum.text import WD_ALIGN_PARAGRAPH, WD_TAB_ALIGNMENT, WD_TAB_LEADER
from docx.oxml import OxmlElement
from docx.oxml.ns import qn
from docx.shared import Cm, Pt

ROOT = Path(__file__).resolve().parents[1]
TEMPLATE = ROOT / "template.docx"
TEXT = ROOT / "text"
OUT = ROOT / "out"
DOCX = OUT / "КУРСАЧ.docx"
PDF = OUT / "КУРСАЧ.pdf"

FIGURE_WIDTH = Cm(16)
TOC_TAB_POS = Cm(16.5)
CODE_FONT = "Courier New"
TOTAL_PAGES = 0


@dataclass
class TocEntry:
    level: int
    title: str
    bookmark: str
    number: str = ""
    page: int = 0

    @property
    def label(self) -> str:
        return f"{self.number}. {self.title}" if self.number else self.title


@dataclass
class Builder:
    doc: Document
    toc: list[TocEntry] = field(default_factory=list)
    figures: int = 0
    tables: int = 0
    listings: int = 0
    bookmark_id: int = 0
    numbers: list[int] = field(default_factory=lambda: [0, 0, 0])
    pages: int = 0

    def next_bookmark(self) -> tuple[str, int]:
        self.bookmark_id += 1
        return f"_Toc{self.bookmark_id:09d}", self.bookmark_id


_STYLES: dict[tuple[int, str], object] = {}


def style_of(doc: Document, name: str):
    """Шаблон собран LibreOffice, поэтому имена стилей не совпадают с внутренними
    именами Word, и обращение по имени через doc.styles падает."""
    key = (id(doc), name)
    if key not in _STYLES:
        for candidate in doc.styles:
            if candidate.name == name:
                _STYLES[key] = candidate
                break
        else:
            raise KeyError(name)
    return _STYLES[key]


def paragraph(doc: Document, style: str):
    p = doc.add_paragraph()
    p.style = style_of(doc, style)
    return p


def strip_body(doc: Document) -> None:
    body = doc.element.body
    for child in list(body):
        if child.tag == qn("w:sectPr"):
            continue
        body.remove(child)


def ensure_styles(doc: Document) -> None:
    normal = style_of(doc, "Normal")
    rpr = normal.element.get_or_add_rPr()
    if rpr.find(qn("w:rFonts")) is None:
        fonts = OxmlElement("w:rFonts")
        for attr in ("w:ascii", "w:hAnsi", "w:cs", "w:eastAsia"):
            fonts.set(qn(attr), "Times New Roman")
        rpr.insert(0, fonts)

    names = {s.name for s in doc.styles}
    if "Code" not in names:
        style = doc.styles.add_style("Code", WD_STYLE_TYPE.PARAGRAPH)
        style.base_style = style_of(doc, "Normal")
        style.font.name = CODE_FONT
        style.font.size = Pt(12)
        fmt = style.paragraph_format
        fmt.first_line_indent = Cm(0)
        fmt.left_indent = Cm(0)
        fmt.line_spacing = 1.0
        fmt.space_before = Pt(0)
        fmt.space_after = Pt(0)
        fmt.alignment = WD_ALIGN_PARAGRAPH.LEFT
        fmt.keep_together = True
        ppr = style.element.get_or_add_pPr()
        border = OxmlElement("w:pBdr")
        for side in ("top", "left", "bottom", "right"):
            line = OxmlElement(f"w:{side}")
            line.set(qn("w:val"), "single")
            line.set(qn("w:sz"), "4")
            line.set(qn("w:space"), "4")
            line.set(qn("w:color"), "808080")
            border.append(line)
        ppr.append(border)
        shd = OxmlElement("w:shd")
        shd.set(qn("w:val"), "clear")
        shd.set(qn("w:fill"), "F5F5F5")
        ppr.append(shd)

    if "Numbered" not in names:
        style = doc.styles.add_style("Numbered", WD_STYLE_TYPE.PARAGRAPH)
        style.base_style = style_of(doc, "Normal")
        fmt = style.paragraph_format
        fmt.left_indent = Cm(1)
        fmt.first_line_indent = Cm(-1)
        fmt.alignment = WD_ALIGN_PARAGRAPH.LEFT

    fix_heading_suffix(doc)


def fix_heading_suffix(doc: Document) -> None:
    """Разделитель номера заголовка — пробел: с табуляцией двузначный номер
    вида «10.1.» перекрывает позицию табуляции и слипается с текстом."""
    heading_styles = {
        style_of(doc, name).style_id for name in ("Heading 1", "Heading 2", "Heading 3")
    }
    numbering = doc.part.numbering_part.element
    for level in numbering.iter(qn("w:lvl")):
        style = level.find(qn("w:pStyle"))
        if style is None or style.get(qn("w:val")) not in heading_styles:
            continue
        suff = level.find(qn("w:suff"))
        if suff is None:
            suff = OxmlElement("w:suff")
            level.find(qn("w:rPr")).addprevious(suff)
        suff.set(qn("w:val"), "space")


def new_section(doc: Document, landscape: bool) -> None:
    """Рисунок на всю страницу: альбомный лист, поля как в шаблоне."""
    from docx.enum.section import WD_ORIENT, WD_SECTION

    section = doc.add_section(WD_SECTION.NEW_PAGE)
    section.orientation = WD_ORIENT.LANDSCAPE if landscape else WD_ORIENT.PORTRAIT
    width, height = (Cm(29.7), Cm(21.0)) if landscape else (Cm(21.0), Cm(29.7))
    section.page_width, section.page_height = width, height
    section.top_margin = Cm(2)
    section.bottom_margin = Cm(2)
    section.left_margin = Cm(3)
    section.right_margin = Cm(1.5)


def add_bookmark(paragraph, name: str, bid: int) -> None:
    start = OxmlElement("w:bookmarkStart")
    start.set(qn("w:id"), str(bid))
    start.set(qn("w:name"), name)
    end = OxmlElement("w:bookmarkEnd")
    end.set(qn("w:id"), str(bid))
    paragraph._p.insert(0, start)
    paragraph._p.append(end)


def add_field(paragraph, instruction: str, cached: str) -> None:
    run = paragraph.add_run()
    begin = OxmlElement("w:fldChar")
    begin.set(qn("w:fldCharType"), "begin")
    run._r.append(begin)

    run = paragraph.add_run()
    instr = OxmlElement("w:instrText")
    instr.set(qn("xml:space"), "preserve")
    instr.text = instruction
    run._r.append(instr)

    run = paragraph.add_run()
    separate = OxmlElement("w:fldChar")
    separate.set(qn("w:fldCharType"), "separate")
    run._r.append(separate)

    paragraph.add_run(cached)

    run = paragraph.add_run()
    end = OxmlElement("w:fldChar")
    end.set(qn("w:fldCharType"), "end")
    run._r.append(end)


def add_anchor_link(paragraph, text: str, anchor: str) -> None:
    link = OxmlElement("w:hyperlink")
    link.set(qn("w:anchor"), anchor)
    link.set(qn("w:history"), "1")
    run = OxmlElement("w:r")
    node = OxmlElement("w:t")
    node.set(qn("xml:space"), "preserve")
    node.text = text
    run.append(node)
    link.append(run)
    paragraph._p.append(link)


def add_external_link(paragraph, text: str, url: str) -> None:
    part = paragraph.part
    r_id = part.relate_to(
        url,
        "http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink",
        is_external=True,
    )
    link = OxmlElement("w:hyperlink")
    link.set(qn("r:id"), r_id)
    run = OxmlElement("w:r")
    node = OxmlElement("w:t")
    node.set(qn("xml:space"), "preserve")
    node.text = text
    run.append(node)
    link.append(run)
    paragraph._p.append(link)


def number_off(paragraph) -> None:
    ppr = paragraph._p.get_or_add_pPr()
    numpr = OxmlElement("w:numPr")
    num_id = OxmlElement("w:numId")
    num_id.set(qn("w:val"), "0")
    numpr.append(num_id)
    ppr.append(numpr)


def outline_hidden(paragraph) -> None:
    ppr = paragraph._p.get_or_add_pPr()
    level = OxmlElement("w:outlineLvl")
    level.set(qn("w:val"), "9")
    ppr.append(level)


INLINE = re.compile(r"(\*\*[^*]+\*\*|\*[^*]+\*|`[^`]+`|\[[^\]]+\]\([^)]+\))")
NUMBERED = re.compile(r"^\d+\.\s")

DIRECTIVES: dict[str, dict] = {
    "[[center]]": {"align": WD_ALIGN_PARAGRAPH.CENTER},
    "[[right]]": {"align": WD_ALIGN_PARAGRAPH.RIGHT},
    "[[left]]": {"align": WD_ALIGN_PARAGRAPH.LEFT},
    "[[big]]": {"align": WD_ALIGN_PARAGRAPH.CENTER, "bold": True, "size": 25},
    "[[mid]]": {"align": WD_ALIGN_PARAGRAPH.CENTER, "bold": True, "size": 20},
    "[[bold]]": {"align": WD_ALIGN_PARAGRAPH.CENTER, "bold": True},
    "[[rightblock]]": {"align": WD_ALIGN_PARAGRAPH.RIGHT, "left": Cm(8.5)},
}


def add_inline(paragraph, text: str) -> None:
    if "__NUMPAGES__" in text:
        head, _, tail = text.partition("__NUMPAGES__")
        if head:
            paragraph.add_run(head)
        add_field(paragraph, " NUMPAGES ", str(TOTAL_PAGES or 1))
        if tail:
            add_inline(paragraph, tail)
        return
    for chunk in INLINE.split(text):
        if not chunk:
            continue
        if chunk.startswith("**") and chunk.endswith("**"):
            paragraph.add_run(chunk[2:-2]).bold = True
        elif chunk.startswith("*") and chunk.endswith("*"):
            paragraph.add_run(chunk[1:-1]).italic = True
        elif chunk.startswith("`") and chunk.endswith("`"):
            run = paragraph.add_run(chunk[1:-1])
            run.font.name = CODE_FONT
            run.font.size = Pt(11)
        elif chunk.startswith("[") and "](" in chunk:
            label, url = chunk[1:-1].split("](", 1)
            add_external_link(paragraph, label, url)
        else:
            paragraph.add_run(chunk)


def parse_table(lines: list[str]) -> list[list[str]]:
    rows = []
    for line in lines:
        cells = [c.strip() for c in line.strip().strip("|").split("|")]
        if all(re.fullmatch(r":?-{2,}:?", c) for c in cells if c):
            continue
        rows.append(cells)
    return rows


class Markdown:
    def __init__(self, builder: Builder, base: Path):
        self.b = builder
        self.doc = builder.doc
        self.base = base

    def render(self, text: str) -> None:
        lines = text.splitlines()
        i = 0
        pending_caption: str | None = None
        while i < len(lines):
            line = lines[i]
            stripped = line.strip()

            if not stripped:
                i += 1
                continue

            if stripped.startswith("```"):
                i = self.code(lines, i)
                continue

            if stripped == "[[TOC]]":
                i += 1
                continue

            if stripped.startswith("|"):
                block = []
                while i < len(lines) and lines[i].strip().startswith("|"):
                    block.append(lines[i])
                    i += 1
                self.table(parse_table(block), pending_caption)
                pending_caption = None
                continue

            if stripped.startswith("!tab "):
                pending_caption = stripped[5:].strip()
                i += 1
                continue

            if stripped.startswith("!fig "):
                self.figure(stripped[5:])
                i += 1
                continue

            if stripped.startswith("#"):
                self.heading(stripped)
                i += 1
                continue

            if NUMBERED.match(stripped):
                while i < len(lines) and NUMBERED.match(lines[i].strip()):
                    p = paragraph(self.doc, "Numbered")
                    add_inline(p, lines[i].strip())
                    i += 1
                continue

            if stripped.startswith("- "):
                block = []
                while i < len(lines) and lines[i].strip().startswith("- "):
                    block.append(lines[i].strip()[2:])
                    i += 1
                for item in block:
                    p = paragraph(self.doc, "List Bullet")
                    add_inline(p, item)
                continue

            if stripped.startswith("[[landscape]]"):
                new_section(self.doc, True)
                i += 1
                continue

            if stripped.startswith("[[portrait]]"):
                new_section(self.doc, False)
                i += 1
                continue

            if stripped.startswith("[[pagebreak]]"):
                self.doc.add_page_break()
                i += 1
                continue

            if stripped.startswith("[[gap"):
                count = 1
                match = re.search(r"\[(\d+)\]", stripped)
                if match:
                    count = int(match.group(1))
                for _ in range(count):
                    self.doc.add_paragraph()
                i += 1
                continue

            matched = next((d for d in DIRECTIVES if stripped.startswith(d)), None)
            if matched:
                spec = DIRECTIVES[matched]
                p = self.doc.add_paragraph()
                p.alignment = spec["align"]
                p.paragraph_format.first_line_indent = Cm(0)
                if spec.get("left"):
                    p.paragraph_format.left_indent = spec["left"]
                add_inline(p, stripped[len(matched) :].strip())
                for run in p.runs:
                    if spec.get("bold"):
                        run.bold = True
                    if spec.get("size"):
                        run.font.size = Pt(spec["size"])
            else:
                block = []
                while i < len(lines) and lines[i].strip() and not self.is_block(lines[i]):
                    block.append(lines[i].strip())
                    i += 1
                p = self.doc.add_paragraph()
                if stripped.startswith(">"):
                    add_inline(p, " ".join(block).lstrip("> ").strip())
                    for run in p.runs:
                        run.italic = True
                else:
                    add_inline(p, " ".join(block))
                continue
            i += 1

    def is_block(self, line: str) -> bool:
        s = line.strip()
        return (
            s.startswith(("#", "|", "- ", "```", "!fig ", "!tab ", "[["))
            or bool(NUMBERED.match(s))
            or s == ""
        )

    def heading(self, line: str) -> None:
        level = len(line) - len(line.lstrip("#"))
        title = line[level:].strip()
        unnumbered = title.endswith("{-}")
        if unnumbered:
            title = title[:-3].strip()
        style = {1: "Heading 1", 2: "Heading 2", 3: "Heading 3"}.get(level)
        if style is None:
            raise ValueError(f"неизвестный уровень заголовка: {line}")
        p = paragraph(self.doc, style)
        p.add_run(title)
        number = ""
        if unnumbered:
            number_off(p)
        else:
            self.b.numbers[level - 1] += 1
            for deeper in range(level, len(self.b.numbers)):
                self.b.numbers[deeper] = 0
            number = ".".join(str(n) for n in self.b.numbers[:level])
        if title.strip().lower() in ("содержание", "оглавление"):
            outline_hidden(p)
            return
        name, bid = self.b.next_bookmark()
        add_bookmark(p, name, bid)
        if level <= 3:
            self.b.toc.append(TocEntry(level, title, name, number))

    def figure(self, spec: str) -> None:
        path_part, _, rest = spec.partition("|")
        caption, _, width = rest.partition("|")
        figure_width = Cm(float(width)) if width.strip() else FIGURE_WIDTH
        path = (self.base / path_part.strip()).resolve()
        if not path.exists():
            raise FileNotFoundError(path)
        p = self.doc.add_paragraph()
        p.alignment = WD_ALIGN_PARAGRAPH.CENTER
        p.paragraph_format.first_line_indent = Cm(0)
        p.paragraph_format.keep_with_next = True
        p.add_run().add_picture(str(path), width=figure_width)
        self.b.figures += 1
        cap = paragraph(self.doc, "Caption")
        cap.add_run(f"Рис. {self.b.figures} {caption.strip()}").font.size = Pt(14)

    def table(self, rows: list[list[str]], caption: str | None) -> None:
        if caption:
            self.b.tables += 1
            cap = paragraph(self.doc, "Caption")
            cap.paragraph_format.first_line_indent = Cm(0)
            cap.paragraph_format.alignment = WD_ALIGN_PARAGRAPH.LEFT
            cap.paragraph_format.keep_with_next = True
            cap.add_run(f"Таблица {self.b.tables} — {caption}").font.size = Pt(14)
        width = max(len(r) for r in rows)
        table = self.doc.add_table(rows=len(rows), cols=width)
        table.style = style_of(self.doc, "Table Grid")
        table.alignment = WD_TABLE_ALIGNMENT.CENTER
        for r, row in enumerate(rows):
            tr_pr = table.rows[r]._tr.get_or_add_trPr()
            tr_pr.append(OxmlElement("w:cantSplit"))
            if r == 0:
                tr_pr.append(OxmlElement("w:tblHeader"))
            for c in range(width):
                cell = table.cell(r, c)
                cell.text = ""
                p = cell.paragraphs[0]
                p.paragraph_format.first_line_indent = Cm(0)
                p.paragraph_format.line_spacing = 1.0
                p.paragraph_format.space_after = Pt(0)
                text = row[c] if c < len(row) else ""
                if r == 0:
                    p.alignment = WD_ALIGN_PARAGRAPH.CENTER
                    run = p.add_run(text)
                    run.bold = True
                else:
                    p.alignment = WD_ALIGN_PARAGRAPH.LEFT
                    add_inline(p, text)
                for run in p.runs:
                    run.font.size = Pt(14)
        if caption is None:
            self.b.tables += 1
        self.doc.add_paragraph()

    def code(self, lines: list[str], i: int) -> int:
        header = lines[i].strip()[3:].strip()
        body = []
        i += 1
        while i < len(lines) and not lines[i].strip().startswith("```"):
            body.append(lines[i].rstrip())
            i += 1
        i += 1
        caption = ""
        if "|" in header:
            caption = header.split("|", 1)[1].strip()
        if caption:
            self.b.listings += 1
            cap = paragraph(self.doc, "Caption")
            cap.paragraph_format.first_line_indent = Cm(0)
            cap.paragraph_format.alignment = WD_ALIGN_PARAGRAPH.LEFT
            cap.paragraph_format.keep_with_next = True
            cap.add_run(f"Листинг {self.b.listings} — {caption}").font.size = Pt(14)
        for line in body:
            p = paragraph(self.doc, "Code")
            p.add_run(line.replace("\t", "    ") if line else " ")
        self.doc.add_paragraph()
        return i


def add_toc(doc: Document, entries: list[TocEntry]) -> None:
    if not entries:
        return
    first = paragraph(doc, f"toc {entries[0].level}")
    run = first.add_run()
    begin = OxmlElement("w:fldChar")
    begin.set(qn("w:fldCharType"), "begin")
    run._r.append(begin)
    run = first.add_run()
    instr = OxmlElement("w:instrText")
    instr.set(qn("xml:space"), "preserve")
    instr.text = ' TOC \\o "1-3" \\h \\z \\u '
    run._r.append(instr)
    run = first.add_run()
    separate = OxmlElement("w:fldChar")
    separate.set(qn("w:fldCharType"), "separate")
    run._r.append(separate)

    for index, entry in enumerate(entries):
        p = first if index == 0 else paragraph(doc, f"toc {entry.level}")
        p.paragraph_format.tab_stops.add_tab_stop(
            TOC_TAB_POS, WD_TAB_ALIGNMENT.RIGHT, WD_TAB_LEADER.DOTS
        )
        add_anchor_link(p, entry.label, entry.bookmark)
        p.add_run("\t")
        add_field(p, f" PAGEREF {entry.bookmark} \\h ", str(entry.page or 1))

    last = doc.paragraphs[-1]
    run = last.add_run()
    end = OxmlElement("w:fldChar")
    end.set(qn("w:fldCharType"), "end")
    run._r.append(end)


def enable_field_update(doc: Document) -> None:
    settings = doc.settings.element
    node = settings.find(qn("w:updateFields"))
    if node is None:
        node = OxmlElement("w:updateFields")
        settings.append(node)
    node.set(qn("w:val"), "true")


def prune_media(path: Path) -> None:
    """Выкидывает картинки шаблона, на которые больше никто не ссылается.

    Без этого в файле остаются все изображения эталона: документ тяжелее на
    пару мегабайт, а вставленные рисунки легко удалить по ошибке вместе с ними.
    """
    tmp = path.with_suffix(".tmp")
    with zipfile.ZipFile(path) as src, zipfile.ZipFile(tmp, "w", zipfile.ZIP_DEFLATED) as dst:
        document = src.read("word/document.xml").decode("utf-8")
        used = set(re.findall(r'r:(?:embed|link)="(rId\d+)"', document))
        rels_name = "word/_rels/document.xml.rels"
        rels = src.read(rels_name).decode("utf-8")

        kept: list[str] = []
        keep_targets: set[str] = set()
        for rel in re.findall(r"<Relationship [^>]+/>", rels):
            r_id = re.search(r'Id="(rId\d+)"', rel).group(1)
            target = re.search(r'Target="([^"]+)"', rel).group(1)
            is_image = "/image" in rel
            if is_image and r_id not in used:
                continue
            if is_image:
                keep_targets.add("word/" + target.lstrip("/"))
            kept.append(rel)

        for item in src.infolist():
            if item.filename == rels_name:
                data = (
                    '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                    '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
                    + "".join(kept)
                    + "</Relationships>"
                ).encode("utf-8")
                dst.writestr(item, data)
                continue
            if item.filename.startswith("word/media/") and item.filename not in keep_targets:
                continue
            dst.writestr(item, src.read(item.filename))
    tmp.replace(path)


def markdown_files() -> list[Path]:
    return sorted(p for p in TEXT.glob("*.md"))


def collect_entries() -> list[TocEntry]:
    doc = Document(TEMPLATE)
    strip_body(doc)
    ensure_styles(doc)
    builder = Builder(doc=doc)
    for path in markdown_files():
        Markdown(builder, ROOT).render(path.read_text(encoding="utf-8"))
    return builder.toc


def build(pages: dict[str, int] | None = None) -> list[TocEntry]:
    entries = collect_entries()
    for entry in entries:
        entry.page = (pages or {}).get(entry.bookmark, 1)

    doc = Document(TEMPLATE)
    strip_body(doc)
    ensure_styles(doc)
    builder = Builder(doc=doc)
    total = 0
    if PDF.exists():
        import pymupdf

        total = pymupdf.open(PDF).page_count
    global TOTAL_PAGES
    TOTAL_PAGES = total
    for path in markdown_files():
        text = path.read_text(encoding="utf-8").replace("{{листов}}", "__NUMPAGES__")
        md = Markdown(builder, ROOT)
        if "[[TOC]]" in text:
            head, _, tail = text.partition("[[TOC]]")
            md.render(head)
            add_toc(doc, entries)
            md.render(tail)
        else:
            md.render(text)

    enable_field_update(doc)
    doc.core_properties.title = "Информационная система «Фильмотека»"
    doc.core_properties.author = "И.А. Школин"
    doc.core_properties.comments = ""
    OUT.mkdir(parents=True, exist_ok=True)
    doc.save(DOCX)
    prune_media(DOCX)
    return entries


def to_pdf() -> Path:
    subprocess.run(
        ["soffice", "--headless", "-env:UserInstallation=file:///tmp/lo_profile", "--convert-to", "pdf", "--outdir", str(OUT), str(DOCX)],
        check=True,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )
    return PDF


def page_map(entries: list[TocEntry], pdf: Path) -> dict[str, int]:
    import pymupdf

    document = pymupdf.open(pdf)
    pages = [re.sub(r"\s+", "", page.get_text()).casefold() for page in document]
    # номер страницы стоит первым в извлечённом тексте: без него не отличить
    # заголовок первого уровня от упоминания того же слова в абзаце
    bodies = [re.sub(r"^[\d.]*", "", text) for text in pages]
    titles = [
        re.sub(r"\s+", "", entry.title).casefold() for entry in entries
    ]
    labels = [re.sub(r"\s+", "", entry.label).casefold() for entry in entries]

    start = 0
    for index, text in enumerate(pages):
        if "содержание" in text:
            start = index
            break
    while start + 1 < len(pages) and "." * 5 in pages[start + 1]:
        start += 1
    start += 1

    result: dict[str, int] = {}
    for entry, title, label in zip(entries, titles, labels):
        for index in range(start, len(pages)):
            found = (
                bodies[index].startswith(title)
                if entry.level == 1
                else label in pages[index]
            )
            if found:
                result[entry.bookmark] = index + 1
                start = index
                break
    return result


def main() -> int:
    entries = build()
    if shutil.which("soffice") is None:
        print("soffice не найден, оглавление остаётся с номером 1")
        return 0
    previous: dict[str, int] = {}
    for attempt in range(4):
        pdf = to_pdf()
        pages = page_map(entries, pdf)
        if pages == previous:
            import pymupdf

            print(
                f"оглавление сошлось за {attempt + 1} прохода(ов), "
                f"страниц: {pymupdf.open(pdf).page_count}"
            )
            break
        previous = pages
        entries = build(pages)
    to_pdf()
    print(f"готово: {DOCX}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
