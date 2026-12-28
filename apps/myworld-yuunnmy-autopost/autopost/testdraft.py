"""시험 모드: 지어낸 초안과 앱이 만든 단색 사진. MyWorld API를 부르지 않는다."""

from __future__ import annotations

from pathlib import Path

from autopost.blocks import Draft, image_files
from autopost.photos import solid_png

COLORS = [(0xE5, 0x73, 0x73), (0x64, 0xB5, 0xF6), (0x81, 0xC7, 0x84), (0xFF, 0xD5, 0x4F), (0xBA, 0x68, 0xC8),
          (0x4D, 0xB6, 0xAC), (0xFF, 0x8A, 0x65), (0x90, 0xA4, 0xAE), (0xF0, 0x62, 0x92)]

TITLE = "[오토 포스팅 시험] 지어낸 골목 국숫집 후기"

# 이름 + 주소로 찾으면 주변 가게가 먼저 나오고, 괄호 뺀 이름으로 찾아야 맞는 곳(2026-12-21 실제 장소 창에서 확인).
PLACE_NAME = "서울역 (고속철도)"
PLACE_ADDRESS = "서울특별시 용산구 한강대로 405"

# 네이버에 없는 지어낸 이름과 공공 관공서(서울특별시청)의 주소·좌표. 지도에 핀으로 들어가고 아래에 주소 줄이 생겨야 한다(0.1.15).
PIN_NAME = "지어낸 시청 옆 국숫집"
PIN_ADDRESS = "서울특별시 중구 세종대로 110, 2층"
PIN_POINT = {"mapx": "126.9783882", "mapy": "37.5666103"}

# 네이버 지도에 없고 좌표도 없는 지어낸 가게. 지도 대신 이름과 주소가 글로 들어가야 한다(0.1.14).
UNLISTED_NAME = "지어낸 골목 끝 국숫집"
UNLISTED_ADDRESS = "어딘가시 지어낸구 지어낸로 1, 2층"


# 네이버는 한 번에 10장까지만 콜라주·슬라이드로 묶는다. 14장 슬라이드로 10+4장 나누기를 시험한다(0.1.12).
STRIP_FILES = [f"{n:02d}_test_menu_{n - 5:02d}.png" for n in range(6, 20)]


# 대표사진은 둘째 슬라이드 묶음(10+4장의 4장 쪽) 안 사진으로 고른다. 보이지 않는 슬라이드 사진을 찾아 누르는지 본다(0.1.13).
COVER_FILE = STRIP_FILES[12]
TAGS = ["지어낸국수", "오토포스팅시험"]


def sample_draft() -> Draft:
    return Draft(review_id="TEST-DRAFT", version=1, title=TITLE, cover_file=COVER_FILE, tags=list(TAGS), blocks=[
        {"type": "text", "html": "<p style=\"text-align:center\"><b>업체로부터 무료 식사를 제공받아 작성한 후기입니다.</b></p>"},
        {"type": "image", "file": "01_test_front.png"},
        {"type": "heading", "text": "첫인상"},
        {"type": "text", "html": "<p>골목 끝에 있는 지어낸 가게입니다.<br>간판이 작아서 지나칠 뻔했어요.</p>"
                                 "<p>안쪽은 <span style=\"color:#d33\">조용하고</span> 밝았습니다.</p>"},
        {"type": "divider"},
        {"type": "image", "file": "02_test_menu.png"},
        {"type": "quote", "text": "국물이 생각보다 깊었다."},
        {"type": "imageGroup", "files": ["04_test_noodle.png", "05_test_side.png"]},
        {"type": "text", "html": "<p style=\"text-align:right\"><strong>다시 가 볼 생각입니다.</strong></p>"},
        {"type": "imageStrip", "files": STRIP_FILES},
        {"type": "sticker"},
        {"type": "image", "file": "03_test_table.png"},
        {"type": "text", "html": "<p>지도는 누구나 아는 공공장소(서울역)로 장소 검색 단계를 시험합니다.</p>"},
        {"type": "place", "name": PLACE_NAME, "address": PLACE_ADDRESS},
        {"type": "place", "name": PIN_NAME, "address": PIN_ADDRESS, "link": "", **PIN_POINT},
        {"type": "text", "html": "<p>지도 아래 주소 줄 다음의 보통 문단입니다.</p>"},
        {"type": "place", "name": UNLISTED_NAME, "address": UNLISTED_ADDRESS, "link": "", "mapx": "", "mapy": ""},
        {"type": "text", "html": "<p style=\"text-align:center\">" + " ".join("#" + t for t in TAGS) + "</p>"},
    ])


def write_photos(draft: Draft, dest: Path) -> dict[str, Path]:
    dest.mkdir(parents=True, exist_ok=True)
    photos: dict[str, Path] = {}
    index = 0
    for block in draft.blocks:
        for name in image_files(block):
            if name in photos:
                continue
            photos[name] = solid_png(dest / name, COLORS[index % len(COLORS)])
            index += 1
    return photos
