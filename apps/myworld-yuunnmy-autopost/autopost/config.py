"""네이버 에디터 주소·선택자 설정.

기본값은 앱에 든 naver-editor.json이다. %LOCALAPPDATA%\\myworld-autopost\\naver-editor.json이 있으면 그 파일의
맨 위 칸만 덮어쓴다(다시 빌드하지 않고 선택자를 고치려고).
"""

from __future__ import annotations

import json
import sys
from pathlib import Path
from typing import Any

from autopost.methods import validate_methods

DEFAULT_FILE = "naver-editor.json"


class ConfigError(ValueError):
    pass


def _resource_dir() -> Path:
    bundle = getattr(sys, "_MEIPASS", None)
    if bundle:
        return Path(bundle) / "autopost"
    return Path(__file__).resolve().parent


def default_values() -> dict[str, Any]:
    with open(_resource_dir() / DEFAULT_FILE, encoding="utf-8") as f:
        return json.load(f)


class EditorConfig:
    def __init__(self, values: dict[str, Any]):
        self._values = values

    def __getattr__(self, name: str) -> Any:
        try:
            return self._values[name]
        except KeyError as e:
            raise AttributeError(name) from e

    def get(self, name: str, default: Any = None) -> Any:
        return self._values.get(name, default)

    def write_url_for(self, blog_id: str) -> str:
        return self.writeUrlWithBlogId.replace("{blogId}", blog_id)

    def methods_for(self, kind: str) -> list[str]:
        return list(self.insertMethods.get(kind, []))

    @staticmethod
    def load(override: Path | None = None) -> "EditorConfig":
        values = default_values()
        if override is not None and Path(override).is_file():
            try:
                with open(override, encoding="utf-8-sig") as f:
                    extra = json.load(f)
            except (OSError, json.JSONDecodeError) as e:
                raise ConfigError(f"선택자 파일을 읽을 수 없습니다: {Path(override).name} ({e.__class__.__name__})") from e
            if not isinstance(extra, dict):
                raise ConfigError("선택자 파일은 JSON 객체여야 합니다.")
            unknown = sorted(set(extra) - set(values))
            if unknown:
                raise ConfigError("선택자 파일에 모르는 칸이 있습니다: " + ", ".join(unknown))
            values.update(extra)
        validate_methods(values.get("insertMethods") or {})
        return EditorConfig(values)
