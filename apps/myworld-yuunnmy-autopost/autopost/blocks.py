"""초안 블록을 에디터에 넣을 HTML·글자로, 넣은 뒤 비교할 줄 목록으로 바꾼다.

블록 포맷은 docs/reference/services/yuunnmy.md "블록 포맷"이다. 허용 서식(p, b, strong, br, span)만 다룬다.
"""

from __future__ import annotations

import html as html_lib
import re
from dataclasses import dataclass, field
from html.parser import HTMLParser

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
_STYLE_COLOR = re.compile(r"(?i)(?<![-\w])color\s*:")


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


class _MarkCounter(HTMLParser):
    """b·strong 안 글자는 bold, color가 든 span 안 글자는 color로 센다(공백 빼고). 허용 서식에 다른 인라인 서식은 없다."""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.stack: list[str | None] = []
        self.counts = {"bold": 0, "color": 0}

    def handle_starttag(self, tag, attrs):
        if tag in ("br", "img", "hr"):
            return
        if tag in ("b", "strong"):
            self.stack.append("bold")
        elif tag == "span" and _STYLE_COLOR.search(dict(attrs).get("style") or ""):
            self.stack.append("color")
        else:
            self.stack.append(None)

    def handle_endtag(self, tag):
        if tag not in ("br", "img", "hr") and self.stack:
            self.stack.pop()

    def handle_data(self, data):
        n = len(_SPACES.sub("", data.replace("\u200b", "")))
        for name in set(m for m in self.stack if m):
            self.counts[name] += n


def mark_counts(block: dict) -> dict[str, int]:
    """글 블록 HTML에서 서식마다 그 서식이 걸린 글자 수(공백 빼고). 인용구는 서식이 없고, 소제목은 에디터 기본 굵기로
    글자 전부가 굵을 수 있어(굵기가 문단이 아닌 글자에 걸려도 오탐이 없게) 굵게를 글자 수만큼 허용한다."""
    k = kind(block)
    if k == "quote":
        return {}
    if k == "heading":
        return {"bold": len(_SPACES.sub("", plain_text(block)))}
    if k != "text":
        return {}
    counter = _MarkCounter()
    counter.feed(str(block.get("html") or ""))
    counter.close()
    return dict(counter.counts)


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


PLACE_STAGES = ("이름", "괄호 뺀 이름", "이름+주소")

_BRACKETED = re.compile(r"\([^()]*\)|\[[^\[\]]*\]|（[^（）]*）")
_NAME_IGNORED = re.compile(r"[\s()\[\]（）]+")
_PROVINCE = re.compile(r"^(\S+?)(특별자치시|특별자치도|특별시|광역시)(?=\s|$)")
_PROVINCE_DO = re.compile(r"^(\S{2,})도(?=\s)")
# 건물 번호·번지. 길 이름(세종대로14길, 3번길)·동 이름(을지로3가, 제2동)·도로 이름(1로) 속 숫자는 번호가 아니다.
_BUILDING_NO = re.compile(r"(?<![\d-])(\d+(?:-\d+)?)(?![\d-]|번?길|가|동|로)")


@dataclass(frozen=True)
class PlaceStage:
    """장소 검색 한 단계의 결과. 보고서에는 단계 이름, 결과 수, 첫 결과 이름만 남긴다."""

    label: str
    count: int
    first: str | None = None


def place_target(block: dict) -> tuple[str, str]:
    """(가게 이름, 주소). 블록 address는 도로명 주소, 없으면 지번 주소다."""
    return _clean(str(block.get("name") or "")), _clean(str(block.get("address") or ""))


def place_queries(name: str, address: str) -> list[tuple[str, str]]:
    """장소 검색어 단계: 이름만 → 괄호 뺀 이름 → 이름 + 주소. 같은 검색어는 한 번만.

    역처럼 이름 + 주소로 찾으면 그 주소의 주변 가게가 먼저 나오는 곳이 있어 이름만부터 찾는다.
    """
    bare = _clean(_BRACKETED.sub(" ", name))
    candidates = zip(PLACE_STAGES, (name, bare, (name + " " + address).strip()))
    out: list[tuple[str, str]] = []
    for label, query in candidates:
        if query and query not in (q for _, q in out):
            out.append((label, query))
    return out


def _place_name_key(name: str) -> str:
    return _NAME_IGNORED.sub("", html_lib.unescape(name or "")).lower()


def same_place_name(expected: str, found: str) -> bool:
    """공백·괄호를 무시하고 같은 이름인지."""
    return bool(_place_name_key(expected)) and _place_name_key(expected) == _place_name_key(found)


def address_key(address: str) -> str:
    """주소의 앞부분(시·도, 구, 길·동 이름, 건물 번호·번지까지)을 공백 없이. 층·호·건물 이름은 뺀다."""
    text = _clean(html_lib.unescape(address or "").replace(",", " "))
    text = _PROVINCE_DO.sub(r"\1", _PROVINCE.sub(r"\1", text))
    match = _BUILDING_NO.search(text)
    return _SPACES.sub("", text[:match.end()] if match else text)


def same_place_address(expected: str, found: str) -> bool:
    """도로명이든 지번이든 앞부분(번호까지)이 같은지. 블록에 주소가 없으면 이름만 본다."""
    if not _clean(expected or ""):
        return True
    return bool(address_key(found)) and address_key(expected) == address_key(found)


def pick_place(name: str, address: str, results: list[tuple[str, str]]) -> int | None:
    """검색 결과 (이름, 주소) 가운데 이름과 주소가 모두 맞는 첫 항목의 번호."""
    for i, (found_name, found_address) in enumerate(results):
        if same_place_name(name, found_name) and same_place_address(address, found_address):
            return i
    return None


def _short(text: str | None, limit: int = 40) -> str:
    one = _clean(re.sub(r"[\x00-\x1f\x7f]", " ", text or ""))
    return one if len(one) <= limit else one[:limit] + "…"


def place_skip_reason(stages: list[PlaceStage]) -> str:
    """모든 단계에서 맞는 결과가 없을 때의 이유. 단계마다 결과 수와 첫 결과 이름(검색 결과의 장소 이름)만."""
    parts = []
    for s in stages:
        part = f"{s.label}: 결과 {s.count}개"
        if s.count and s.first:
            part += f", 첫 결과 '{_short(s.first)}'"
        parts.append(part)
    return "장소 검색에서 이름·주소가 맞는 결과가 없어 건너뜀 (" + " / ".join(parts) + ")"
