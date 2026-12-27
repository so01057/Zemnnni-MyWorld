"""초안 블록을 에디터에 넣을 HTML·글자로, 넣은 뒤 비교할 줄 목록으로 바꾼다.

블록 포맷은 docs/reference/services/yuunnmy.md "블록 포맷"이다. 허용 서식(p, b, strong, br, span)만 다룬다.
"""

from __future__ import annotations

import html as html_lib
import math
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
    "imageGroup": "collage",
    "imageStrip": "slide",
    "place": "place",
}

# 묶음 사진 블록 종류(T-40bn). imageGroup은 네이버 사진 첨부 방식 "콜라주", imageStrip은 "슬라이드"로 넣는다.
GROUP_KINDS = ("collage", "slide")
GROUP_NAMES = {"collage": "콜라주", "slide": "슬라이드"}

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
    """cover_file은 export draft.coverFile(대표사진의 photos[].fileName, 없으면 None, T-40da). coverZipFile은 zip 안 이름이라
    앱은 쓰지 않는다. tags는 draft.tags(없으면 빈 목록). 옛 서버는 두 칸이 없다."""

    review_id: str
    version: int
    title: str
    blocks: list[dict] = field(default_factory=list)
    cover_file: str | None = None
    tags: list[str] = field(default_factory=list)


def cover_file_of(draft_info: dict) -> str | None:
    """export draft.coverFile. 문자열이 아니거나 비었으면 None(대표사진을 고르지 않음)."""
    value = draft_info.get("coverFile")
    return value.strip() if isinstance(value, str) and value.strip() else None


def tags_of(draft_info: dict) -> list[str]:
    value = draft_info.get("tags")
    return [str(t) for t in value if isinstance(t, str) and t.strip()] if isinstance(value, list) else []


def hashtags(block: dict) -> list[str]:
    """글 블록이 해시태그만 든 문단(서버가 초안 끝에 붙이는 `#태그 #태그`, T-40da)이면 # 뺀 태그 목록, 아니면 빈 목록."""
    if kind(block) != "text":
        return []
    words = plain_text(block).split()
    if not words or not all(w.startswith("#") and len(w) > 1 for w in words):
        return []
    return [w[1:] for w in words]


def kind(block: dict) -> str | None:
    """협찬 코드가 든 sponsorBanner는 sponsorCode. 코드 없는 배너는 None(건너뜀, 블로그 주인이 직접 올린다).
    묶음(imageGroup·imageStrip)은 collage·slide. 사진이 한 장뿐인 묶음은 네이버가 첨부 방식을 묻지 않아 낱장 image다."""
    if block.get("type") == "sponsorBanner":
        return "sponsorCode" if sponsor_code(block) else None
    found = KIND_BY_TYPE.get(str(block.get("type") or ""))
    if found in GROUP_KINDS and len(image_files(block)) < 2:
        return "image"
    return found


def group_chunks(k: str, files: list[str], limit: int) -> list[tuple[str, list[str]]]:
    """묶음 사진을 네이버가 한 번에 받는 장수(limit, 지금 10장) 이하로 순서대로 나눈다. 네이버 "사진 첨부 방식" 창은
    11장 이상이면 "그룹사진은 최대 10장"을 띄우고 콜라주·슬라이드를 꺼 둔다(2026-12-22 실제 리뷰에서 확인).

    서버 배치 계획(T-40cn, `blocks.MaxGroupPhotos`)과 같은 순서·모양이다: 앞에서부터 limit장씩 끊고, 나뉜 묶음마다
    1장이면 낱장(image), 2~3장이면 콜라주, 4장 이상이면 슬라이드(11장=슬10+낱1, 12장=슬10+콜2, 14장=슬10+슬4,
    21장=슬10+슬10+낱1). 서버는 메뉴판 칸의 끝 묶음을 2장이라도 슬라이드로 두지만, 초안 블록에는 메뉴판인지가
    없어 앱은 일반 규칙을 쓴다(서버가 이미 나눈 새 초안은 블록이 limit 이하라 그대로 넣는다). 묶음이 아니거나
    limit 이하면 그대로 하나다.
    """
    if k not in GROUP_KINDS or limit < 2 or len(files) <= limit:
        return [(k, list(files))]
    out: list[tuple[str, list[str]]] = []
    for start in range(0, len(files), limit):
        chunk = list(files[start:start + limit])
        out.append(("image" if len(chunk) == 1 else "collage" if len(chunk) < 4 else "slide", chunk))
    return out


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
    """글 블록 HTML에서 서식마다 그 서식이 걸린 글자 수(공백 빼고). 인용구·소제목은 원본 서식이 없다.
    소제목의 에디터 기본 굵기는 넣은 뒤 에디터에서 센다(poster.judge가 원본 굵게에 더한다)."""
    k = kind(block)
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
_ROAD_NAME = re.compile(r"\S(?:로|길)\s+\d")
_DISTRICT = re.compile(r"\S+(?:시|군|구)")


@dataclass(frozen=True)
class PlaceStage:
    """장소 검색 한 단계의 결과. 이유에는 단계 이름, 결과 수, 첫 결과 이름만 남긴다. 진단 모드면 검색 칸의 실제 값이
    검색어와 같았는지, 다시 검색했는지, 결과가 검색어와 관련 있었는지, 후보마다 이름·주소 형태(diagnosis)를 남긴다."""

    label: str
    count: int
    first: str | None = None
    typed: bool | None = None
    retried: bool = False
    related: bool | None = None
    candidates: tuple[str, ...] = ()
    closest: str | None = None
    millis: int | None = None

    def diagnosis(self) -> str:
        parts = [f"{self.label}: 결과 {self.count}개"]
        if self.millis is not None:
            parts.append(f"{self.millis}ms")
        if self.typed is not None:
            parts.append("검색 칸 값 " + ("맞음" if self.typed else "다름"))
        if self.related is not None:
            parts.append("검색어와 " + ("관련" if self.related else "무관"))
        if self.retried:
            parts.append("다시 검색함")
        line = ", ".join(parts)
        if self.candidates:
            line += " | 후보 " + "; ".join(self.candidates)
        return line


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


_COORDINATE = re.compile(r"-?[0-9]+(?:\.[0-9]+)?")
# 한국 범위. 이 밖이거나 값이 틀리면 지도에 핀을 놓지 않는다.
_LONGITUDES, _LATITUDES = (124.0, 132.0), (33.0, 39.0)


def _degrees(value: object, limits: tuple[float, float]) -> float | None:
    """경위도 하나. 소수("127.1054328")나 10^7을 곱한 정수("1271054328")를 읽고, 숫자가 아니거나 limits 밖이면 None."""
    text = str(value if value is not None else "").strip()
    if not _COORDINATE.fullmatch(text):
        return None
    number = float(text)
    if abs(number) > 180:
        number /= 1e7
    return number if limits[0] <= number <= limits[1] else None


def place_point(block: dict) -> tuple[float, float] | None:
    """장소 블록의 좌표 (경도, 위도). 하나라도 쓸 수 없으면 None."""
    lng, lat = _degrees(block.get("mapx"), _LONGITUDES), _degrees(block.get("mapy"), _LATITUDES)
    return None if lng is None or lat is None else (lng, lat)


def distance_m(a: tuple[float, float], b: tuple[float, float]) -> float:
    """가까운 두 (경도, 위도) 사이 거리(m)."""
    east = (b[0] - a[0]) * math.cos(math.radians((a[1] + b[1]) / 2))
    return math.hypot(east, b[1] - a[1]) * 111_195


def place_address_block(address: str) -> dict:
    """핀으로 넣은 지도 바로 아래의 주소 한 줄(가운데 정렬)."""
    return {"type": "text", "html": f"<p style=\"text-align:center\">{escape(address)}</p>"}


def place_text_block(name: str, address: str) -> dict:
    """지도에 없는 장소를 대신할 글 블록: 가운데 정렬 한 문단에 굵은 이름, 다음 줄에 주소. 링크는 넣지 않는다."""
    second = f"<br>{escape(address)}" if address else ""
    return {"type": "text", "html": f"<p style=\"text-align:center\"><b>{escape(name)}</b>{second}</p>"}


def _place_name_key(name: str) -> str:
    return _NAME_IGNORED.sub("", html_lib.unescape(name or "")).lower()


def same_place_name(expected: str, found: str) -> bool:
    """공백·괄호를 무시하고 같은 이름인지."""
    return bool(_place_name_key(expected)) and _place_name_key(expected) == _place_name_key(found)


def address_key(address: str) -> str:
    """주소의 앞부분(시·도, 구, 길·동 이름, 건물 번호·번지까지)을 공백 없이. 층·호·건물 이름은 뺀다."""
    text = _normalized(address)
    match = _BUILDING_NO.search(text)
    return _SPACES.sub("", text[:match.end()] if match else text)


def _normalized(address: str) -> str:
    text = _clean(html_lib.unescape(address or "").replace(",", " "))
    return _PROVINCE_DO.sub(r"\1", _PROVINCE.sub(r"\1", text))


def is_road_address(address: str) -> bool:
    """도로명 주소인지: 길 이름(…로·…길) 뒤에 띄고 건물 번호가 온다. 지번은 동·리·가 뒤에 번지가 온다."""
    return bool(_ROAD_NAME.search(_normalized(address)))


def region_key(address: str) -> str:
    """시·도와 시·군·구(예: 서울용산구, 경기성남시분당구)를 공백 없이. 시·군·구가 없으면 빈 문자열(너무 넓어 맞춰 보지 않음)."""
    words = _normalized(address).split()
    if len(words) < 2:
        return ""
    parts = [words[0]]
    for word in words[1:]:
        if not _DISTRICT.fullmatch(word):
            break
        parts.append(word)
    return "".join(parts) if len(parts) > 1 else ""


def same_place_address(expected: str, found: str) -> bool:
    """도로명이든 지번이든 앞부분(번호까지)이 같은지. 블록에 주소가 없으면 이름만 본다.

    블록 주소는 도로명(없으면 지번)이고, 검색 결과가 지번만 보이면 번호까지 견줄 수 없다. 그때는 한쪽이 도로명,
    다른 쪽이 지번일 때만 지번 앞부분(시·도와 시·군·구)이 같은지 본다. 이름은 따로 똑같아야 한다.
    """
    if not _clean(expected or ""):
        return True
    if not address_key(found):
        return False
    if address_key(expected) == address_key(found):
        return True
    if is_road_address(expected) == is_road_address(found):
        return False
    return bool(region_key(expected)) and region_key(expected) == region_key(found)


def _query_words(query: str) -> list[str]:
    """검색어를 띄어쓰기·괄호로 나눈 두 글자 이상 낱말(공백 없이, 소문자)."""
    return [w.lower() for w in re.split(r"[\s()\[\]（）,]+", html_lib.unescape(query or "")) if len(w) >= 2]


def place_results_related(query: str, results: list[tuple[str, str]]) -> bool:
    """검색 결과가 이 검색어로 찾은 목록인지. 결과 이름이나 주소에 검색어 낱말이 하나라도 들어 있으면 관련 있다.

    0.1.9·0.1.10 실제 리뷰에서 앱이 이 검색어의 결과 대신 다른 목록(앞 검색·추천 목록, 늘 같은 다른 가게가 첫째)을
    읽어 맞는 가게를 못 찾은 적이 있다(T-40cl). 그런 목록은 다시 기다리거나 다시 검색한다.
    """
    words = _query_words(query)
    if not words:
        return True
    for found_name, found_address in results:
        hay = _SPACES.sub("", (html_lib.unescape(found_name or "") + " " + html_lib.unescape(found_address or ""))).lower()
        if any(w in hay for w in words):
            return True
    return False


def _name_shape(expected: str, found: str) -> tuple[int, str]:
    if same_place_name(expected, found):
        return 2, "이름 같음"
    want, got = _place_name_key(_BRACKETED.sub(" ", expected)), _place_name_key(_BRACKETED.sub(" ", found))
    if want and got and (want in got or got in want):
        return 1, "이름 일부 같음"
    return 0, "이름 다름"


def _address_shape(expected: str, found: str) -> tuple[int, str]:
    if not _clean(found or ""):
        return 0, "주소 없음"
    form = "도로명" if is_road_address(found) else "지번"
    if not _clean(expected or ""):
        return 1, f"주소 {form}(맞출 주소 없음)"
    if address_key(expected) == address_key(found):
        return 3, f"주소 {form} 번호까지 같음"
    if region_key(expected) and region_key(expected) == region_key(found):
        same_form = is_road_address(expected) == is_road_address(found)
        return 2, f"주소 {form} 시·군·구만 같음" + ("" if same_form else "(형식 다름)")
    return 0, f"주소 {form} 다름"


def place_candidate_shapes(name: str, address: str, results: list[tuple[str, str]], limit: int = 6) -> list[str]:
    """후보마다 이름·주소 형태(글자 원문 없이). 진단 모드 보고서용."""
    return [f"{i}. {_name_shape(name, n)[1]}, {_address_shape(address, a)[1]}"
            for i, (n, a) in enumerate(results[:limit], 1)]


def closest_place(name: str, address: str, results: list[tuple[str, str]]) -> str | None:
    """맞는 결과가 없을 때 가장 가까운 후보의 이름과 어긋난 점. 이름이 같거나 일부 같은 후보가 없으면 None."""
    best = None
    for found_name, found_address in results:
        name_score, name_text = _name_shape(name, found_name)
        if name_score == 0:
            continue
        address_score, address_text = _address_shape(address, found_address)
        score = (name_score, address_score)
        if best is None or score > best[0]:
            best = (score, f"'{_short(found_name)}'({name_text}, {address_text})")
    return best[1] if best else None


def pick_place(name: str, address: str, results: list[tuple[str, str]]) -> int | None:
    """검색 결과 (이름, 주소) 가운데 이름과 주소가 모두 맞는 첫 항목의 번호."""
    for i, (found_name, found_address) in enumerate(results):
        if same_place_name(name, found_name) and same_place_address(address, found_address):
            return i
    return None


def _short(text: str | None, limit: int = 40) -> str:
    one = _clean(re.sub(r"[\x00-\x1f\x7f]", " ", text or ""))
    return one if len(one) <= limit else one[:limit] + "…"


def _stage_counts(stages: list[PlaceStage]) -> str:
    parts = []
    for s in stages:
        part = f"{s.label}: 결과 {s.count}개"
        if s.count and s.first:
            part += f", 첫 결과 '{_short(s.first)}'"
        parts.append(part)
    return " / ".join(parts)


def place_not_found_reason(stages: list[PlaceStage]) -> str:
    """모든 단계에서 맞는 결과가 없을 때의 이유. 단계마다 결과 수와 첫 결과 이름(검색 결과의 장소 이름), 그리고 이름이
    같거나 비슷한 후보가 있었으면 가장 가까운 후보와 어긋난 점."""
    reason = "장소 검색에서 이름·주소가 맞는 결과가 없음 (" + _stage_counts(stages) + ")"
    closest = next((s.closest for s in stages if s.closest), None)
    return reason + (f" 가장 가까운 후보: {closest}" if closest else "")


def place_add_failed_reason(stages: list[PlaceStage]) -> str:
    """맞는 결과를 찾았지만 넣지 못했을 때(추가 버튼이 안 보이는 등)의 이유. 단계별 결과 수를 같이 남긴다."""
    return "장소 검색 결과를 넣지 못함 (" + _stage_counts(stages) + ")"
