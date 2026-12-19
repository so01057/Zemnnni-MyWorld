"""사진 받기·확인과 시험용 단색 사진."""

from __future__ import annotations

import hashlib
import re
import shutil
import struct
import tempfile
import zlib
from pathlib import Path

from autopost.myworld import ApiError, MyWorldApi

_BAD_NAME = re.compile(r'[<>:"/\\|?*\x00-\x1f]')


class PhotoError(Exception):
    """사진을 쓸 수 없음. 문구는 짧은 이유(MyWorld FAILED에 그대로 보낸다)."""


def safe_file_name(name: str) -> str:
    """서버의 내보내기 이름(01_외관.jpg)을 그대로 쓰되 폴더 밖으로 나가는 이름은 막는다."""
    if not name or _BAD_NAME.search(name) or name.strip(". ") == "" or ".." in name:
        raise PhotoError("사진 파일 이름이 올바르지 않음")
    return name


def make_temp_dir() -> Path:
    return Path(tempfile.mkdtemp(prefix="autopost-"))


def remove_dir(path: Path | None) -> None:
    if path is not None:
        shutil.rmtree(path, ignore_errors=True)


def download_photos(api: MyWorldApi, export: dict, dest: Path) -> dict[str, Path]:
    """export의 사진마다 원본을 받아 byteSize·sha256을 확인하고 fileName으로 저장한다. 파일 이름 → 경로."""
    saved: dict[str, Path] = {}
    for photo in export.get("photos") or []:
        name = safe_file_name(str(photo.get("fileName") or ""))
        try:
            data = api.photo_bytes(str(photo.get("url") or ""))
        except ApiError as e:
            if e.code == "REVIEW010":
                raise PhotoError("사진을 받지 못함(REVIEW010)") from e
            raise PhotoError("사진을 받지 못함(" + (e.code or str(e.status)) + ")") from e
        if photo.get("byteSize") is not None and len(data) != int(photo["byteSize"]):
            raise PhotoError("사진 크기가 맞지 않음")
        expected = str(photo.get("sha256") or "").lower()
        if not expected or hashlib.sha256(data).hexdigest() != expected:
            raise PhotoError("사진 확인값(sha256)이 맞지 않음")
        path = dest / name
        path.write_bytes(data)
        saved[name] = path
    return saved


def solid_png(path: Path, rgb: tuple[int, int, int], width: int = 960, height: int = 720) -> Path:
    """한 가지 색으로 채운 PNG(시험 모드용, 실제 사진을 쓰지 않는다)."""
    row = b"\x00" + bytes(rgb) * width
    raw = zlib.compress(row * height, 9)

    def chunk(tag: bytes, data: bytes) -> bytes:
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xFFFFFFFF)

    png = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0))
    png += chunk(b"IDAT", raw) + chunk(b"IEND", b"")
    path.write_bytes(png)
    return path
