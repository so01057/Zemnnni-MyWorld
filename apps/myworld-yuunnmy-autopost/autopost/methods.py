"""블록을 에디터에 넣는 방법. 순서는 naver-editor.json의 insertMethods이고, 먼저 쓴 방법이 아무것도 못 넣으면 다음 방법을 쓴다."""

from __future__ import annotations

LABELS = {
    "CLIPBOARD_PASTE": "클립보드 HTML 붙여넣기(Ctrl+V)",
    "PASTE_EVENT": "paste 이벤트 직접 보내기",
    "KEYBOARD": "키 입력",
    "TOOLBAR": "에디터 버튼(인용구·구분선, 소제목은 문단 서식)",
    "FILE_CHOOSER": "사진 버튼 + 파일 선택 창",
    "FILE_INPUT": "파일 입력에 바로 넣기",
    "IMAGE_PASTE_EVENT": "사진 파일 paste 이벤트",
    "PLACE_SEARCH": "장소 버튼 + 검색",
    "PLACE_PIN": "장소 버튼 + 지도에 직접 표시",
}

ALLOWED = {
    "text": {"CLIPBOARD_PASTE", "PASTE_EVENT", "KEYBOARD"},
    "heading": {"TOOLBAR", "CLIPBOARD_PASTE", "PASTE_EVENT", "KEYBOARD"},
    "quote": {"TOOLBAR", "CLIPBOARD_PASTE", "PASTE_EVENT", "KEYBOARD"},
    "divider": {"TOOLBAR", "CLIPBOARD_PASTE", "PASTE_EVENT"},
    "image": {"FILE_CHOOSER", "FILE_INPUT", "IMAGE_PASTE_EVENT"},
    "collage": {"FILE_CHOOSER", "FILE_INPUT"},
    "slide": {"FILE_CHOOSER", "FILE_INPUT"},
    "place": {"PLACE_SEARCH", "PLACE_PIN"},
}


def label(method: str) -> str:
    return LABELS.get(method, method)


def validate_methods(insert_methods: dict) -> None:
    from autopost.config import ConfigError

    for kind, methods in insert_methods.items():
        if kind not in ALLOWED:
            raise ConfigError(f"insertMethods에 모르는 블록 종류: {kind}")
        if not isinstance(methods, list) or not methods:
            raise ConfigError(f"insertMethods.{kind}는 방법 이름 목록이어야 합니다.")
        for method in methods:
            if method not in ALLOWED[kind]:
                raise ConfigError(f"insertMethods.{kind}에 쓸 수 없는 방법: {method}")
