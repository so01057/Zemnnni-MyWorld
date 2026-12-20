"""초안 블록을 에디터에 넣을 HTML·글자로, 넣은 뒤 비교할 줄 목록으로 바꾼다.

블록 포맷은 docs/reference/services/yuunnmy.md "블록 포맷"이다. 허용 서식(p, b, strong, br, span)만 다룬다.
"""

from __future__ import annotations

import html as html_lib
import re
from dataclasses import dataclass, field

# 앱이 넣는 종류. 나머지(sticker, link, video, legacy, other, 모르는 것)는 건너뛰고 보고서에 적는다.
KIND_BY_TYPE = {
    "text": "text",
    "heading": "heading",
    "quote": "quote",
    "quotation": "quote",
    "divider": "divider",
    "image": "image",
    "imageGroup": "image",
    "imageStrip": "image",
    "place": "place",
}

_PARAGRAPH = re.compile(r"(?is)<p\b[^>]*>(.*?)</p>")
_BREAK = re.compile(r"(?i)<br\s*/?>")
_TAG = re.compile(r"(?s)<[^>]*>")
_SPACES = re.compile(r"\s+")
_ALIGN = re.compile(r"(?i)text-align\s*:\s*(center|right|justify)")
_BOLD = re.compile(r"(?i)<(b|strong)\b")
_COLOR = re.compile(r"(?i)<span\b[^>]*\bstyle\s*=\s*\"[^\"]*(?<![-\w])color\s*:")


@dataclass
class Draft:
    review_id: str
    version: int
    title: str
    blocks: list[dict] = field(default_factory=list)


def kind(block: dict) -> str | None:
    """협찬 코드가 든 sponsorBanner는 sponsorCode. 코드 없는 배너는 None(건너뜀, 블로그 주인이 직접 올린다)."""
    if block.get("type") == "sponsorBanner":
        return "sponsorCode" if sponsor_code(block) else None
    return KIND_BY_TYPE.get(str(block.get("type") or ""))


def sponsor_code(block: dict) -> str:
    """서버가 거른 협찬 코드 HTML(T-40ba). 없으면 빈 문자열."""
    code = block.get("code")
    return code.strip() if isinstance(code, str) else ""


_IMG_SRC = re.compile(r"(?is)<img\b[^>]*?\bsrc\s*=\s*(\"[^\"]*\"|'[^']*'|[^\s>]+)")
_A_HREF = re.compile(r"(?is)<a\b[^>]*?\bhref\s*=\s*(\"[^\"]*\"|'[^']*'|[^\s>]+)")


def _attr_values(pattern: re.Pattern, source: str) -> list[str]:
    return [html_lib.unescape(m.group(1).strip("\"'")) for m in pattern.finditer(source)]


def code_images(block: dict) -> list[str]:
    """협찬 코드 속 이미지 주소(브라우저가 읽는 값, &amp;는 &로). 넣은 뒤 이 주소 그대로인지 본다."""
    return _attr_values(_IMG_SRC, sponsor_code(block))


def code_links(block: dict) -> list[str]:
    return _attr_values(_A_HREF, sponsor_code(block))


def code_text(block: dict) -> str:
    """클립보드 text/plain에 같이 올릴 글(코드 속 문구). 이미지·링크뿐이면 빈 문자열."""
    return _clean(_TAG.sub(" ", sponsor_code(block)))


def image_files(block: dict) -> list[str]:
    """image는 file 하나, 묶음(imageGroup·imageStrip)은 files 또는 images[].file."""
    files: list[str] = []
    if isinstance(block.get("files"), list):
        files += [str(f) for f in block["files"] if f]
    if isinstance(block.get("images"), list):
        files += [str(i.get("file")) for i in block["images"] if isinstance(i, dict) and i.get("file")]
    if block.get("file"):
        files.append(str(block["file"]))
    return files


def _clean(text: str) -> str:
    return _SPACES.sub(" ", html_lib.unescape(text).replace(" ", " ")).strip()


def _add_paragraph(result: list[list[str]], inner: str) -> None:
    lines = [line for line in (_clean(_TAG.sub("", piece)) for piece in _BREAK.split(inner)) if line]
    if lines:
        result.append(lines)


def paragraphs(block: dict) -> list[list[str]]:
    """문단마다 줄 목록. 문단 사이는 Enter, 문단 안 br은 Shift+Enter로 친다."""
    result: list[list[str]] = []
    k = kind(block)
    if k == "text":
        source = str(block.get("html") or "")
        found = False
        for m in _PARAGRAPH.finditer(source):
            found = True
            _add_paragraph(result, m.group(1))
        if not found:
            _add_paragraph(result, source)
    elif k in ("quote", "heading"):
        text = _clean(str(block.get("text") or ""))
        if text:
            result.append([text])
    return result


def lines(block: dict) -> list[str]:
    return [line for paragraph in paragraphs(block) for line in paragraph]


def plain_text(block: dict) -> str:
    return "\n".join(lines(block))


def char_count(block: dict) -> int:
    return sum(len(line) for line in lines(block))


def formats(block: dict) -> set[str]:
    """글 블록 HTML이 요구하는 서식 이름(bold, color, align:*). 보고서에는 이 이름만 남긴다."""
    if kind(block) != "text":
        return set()
    source = str(block.get("html") or "")
    found = {"align:" + m.group(1).lower() for m in _ALIGN.finditer(source)}
    if _BOLD.search(source):
        found.add("bold")
    if _COLOR.search(source):
        found.add("color")
    return found


def first_alignment(block: dict) -> str:
    """글 블록 첫 문단의 정렬(left·center·right·justify). 정렬이 없으면 left. 다른 블록도 left."""
    if kind(block) != "text":
        return "left"
    source = str(block.get("html") or "")
    first = _PARAGRAPH.search(source)
    m = _ALIGN.search(first.group(0) if first else source)
    return m.group(1).lower() if m else "left"


def escape(text: str) -> str:
    return html_lib.escape(text, quote=True).replace("&#x27;", "'")


def to_html(block: dict) -> str:
    k = kind(block)
    if k == "sponsorCode":
        return sponsor_code(block)
    if k == "text":
        return str(block.get("html") or "")
    if k == "heading":
        return "<h3>" + escape(plain_text(block)) + "</h3>"
    if k == "quote":
        return "<blockquote><p>" + escape(plain_text(block)) + "</p></blockquote>"
    if k == "divider":
        return "<hr>"
    return ""


def place_query(block: dict) -> tuple[str, str]:
    """(가게 이름, 검색어). 검색어는 가게 이름 + 도로명 주소(블록 address는 도로명, 없으면 지번)."""
    name = _clean(str(block.get("name") or ""))
    address = _clean(str(block.get("address") or ""))
    return name, (name + " " + address).strip()


def same_place_name(expected: str, found: str) -> bool:
    norm = lambda s: re.sub(r"\s+", "", html_lib.unescape(s or "")).lower()
    return bool(norm(expected)) and norm(expected) == norm(found)
