"""전용 Chrome 프로필·보고서·선택자 덮어쓰기 파일 위치(%LOCALAPPDATA%\\myworld-autopost). 기본 Chrome 프로필은 쓰지 않는다."""

from __future__ import annotations

import os
from dataclasses import dataclass
from pathlib import Path

APP_DIR = "myworld-autopost"


class DefaultProfileError(ValueError):
    """사람이 평소 쓰는 브라우저 프로필 폴더를 쓰려 함. 브라우저를 열기 전에 멈춘다."""


@dataclass(frozen=True)
class AppPaths:
    home: Path
    default_browser_profiles: tuple[Path, ...]

    @staticmethod
    def from_environment(env: dict[str, str] | None = None, user_home: str | None = None) -> "AppPaths":
        env = os.environ if env is None else env
        local = env.get("LOCALAPPDATA") or ""
        base = Path(local) if local.strip() else Path(user_home or Path.home()) / "AppData" / "Local"
        base = Path(os.path.normpath(os.path.abspath(base)))
        defaults = (
            base / "Google" / "Chrome" / "User Data",
            base / "Google" / "Chrome Beta" / "User Data",
            base / "Microsoft" / "Edge" / "User Data",
        )
        return AppPaths(base / APP_DIR, defaults)

    @property
    def profile_dir(self) -> Path:
        return self.home / "profile"

    @property
    def reports_dir(self) -> Path:
        return self.home / "reports"

    @property
    def editor_override(self) -> Path:
        return self.home / "naver-editor.json"

    def require_dedicated_profile(self, profile: Path) -> None:
        """평소 쓰는 Chrome 프로필(그 안·위 폴더 포함)이면 DefaultProfileError. 그 안의 로그인·쿠키를 건드리지 않는다."""
        target = _key(profile)
        for default in self.default_browser_profiles:
            d = _key(default)
            if _inside(target, d) or _inside(d, target):
                raise DefaultProfileError("기본 Chrome 프로필 폴더는 쓰지 않습니다. 전용 프로필 폴더를 쓰세요.")


def _key(path: Path) -> str:
    return os.path.normpath(os.path.abspath(str(path))).replace("\\", "/").rstrip("/").lower()


def _inside(path: str, prefix: str) -> bool:
    return path == prefix or path.startswith(prefix + "/")
