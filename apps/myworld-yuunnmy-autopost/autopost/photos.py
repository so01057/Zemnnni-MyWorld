"""사진 받기·확인과 시험용 단색 사진."""

from __future__ import annotations

import atexit
import hashlib
import os
import re
import shutil
import stat
import struct
import sys
import tempfile
import threading
import time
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


TEMP_PREFIX = "autopost-"
_OWNED_NAME = re.compile(r"^autopost-(\d{1,10})-[a-z0-9_]{8}$")
_OLD_NAME = re.compile(r"^autopost-[a-z0-9_]{8}$")
OLD_DIR_MIN_AGE_SECONDS = 6 * 60 * 60
_open_dirs: set[Path] = set()
_open_lock = threading.Lock()


def make_temp_dir() -> Path:
    """사진 임시 폴더(%TEMP% 아래 autopost-<pid>-<임의 8자>). 이름의 pid로 다음 시작 때 주인이 살아 있는지 본다.
    정상·오류 종료는 호출한 쪽의 finally가, 창 닫기처럼 작업 스레드가 끝나지 못한 종료는 atexit가 지운다."""
    path = Path(tempfile.mkdtemp(prefix=f"{TEMP_PREFIX}{os.getpid()}-"))
    with _open_lock:
        _open_dirs.add(path)
    return path


def remove_dir(path: Path | None) -> None:
    if path is not None:
        shutil.rmtree(path, ignore_errors=True)
        with _open_lock:
            _open_dirs.discard(path)


@atexit.register
def remove_open_dirs() -> None:
    """앱이 끝날 때 아직 지우지 못한 이 프로세스의 임시 폴더를 지운다."""
    with _open_lock:
        left = list(_open_dirs)
    for path in left:
        remove_dir(path)


def pid_alive(pid: int) -> bool:
    """그 pid의 프로세스가 살아 있는지. 알 수 없으면 살아 있다고 본다(폴더를 남기는 쪽)."""
    if pid <= 0 or pid > 0xFFFFFFFF:
        return False
    if pid == os.getpid():
        return True
    if sys.platform == "win32":
        return _windows_pid_alive(pid)
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    except OSError:
        return True
    return True


def _windows_pid_alive(pid: int) -> bool:
    import ctypes
    from ctypes import wintypes

    kernel32 = ctypes.WinDLL("kernel32", use_last_error=True)
    kernel32.OpenProcess.argtypes = (wintypes.DWORD, wintypes.BOOL, wintypes.DWORD)
    kernel32.OpenProcess.restype = wintypes.HANDLE
    kernel32.GetExitCodeProcess.argtypes = (wintypes.HANDLE, ctypes.POINTER(wintypes.DWORD))
    kernel32.GetExitCodeProcess.restype = wintypes.BOOL
    kernel32.CloseHandle.argtypes = (wintypes.HANDLE,)
    kernel32.CloseHandle.restype = wintypes.BOOL
    process_query_limited_information, still_active, error_invalid_parameter = 0x1000, 259, 87
    handle = kernel32.OpenProcess(process_query_limited_information, False, pid)
    if not handle:
        return ctypes.get_last_error() != error_invalid_parameter
    try:
        code = wintypes.DWORD()
        if not kernel32.GetExitCodeProcess(handle, ctypes.byref(code)):
            return True
        return code.value == still_active
    finally:
        kernel32.CloseHandle(handle)


def _plain_dir(path: Path) -> bool:
    """링크·정션이 아닌 진짜 폴더인지."""
    try:
        st = os.lstat(path)
    except OSError:
        return False
    if not stat.S_ISDIR(st.st_mode):
        return False
    return not (getattr(st, "st_file_attributes", 0) & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))


def _only_files(path: Path) -> bool:
    try:
        return all(_is_plain_file(child) for child in path.iterdir())
    except OSError:
        return False


def _is_plain_file(path: Path) -> bool:
    try:
        return stat.S_ISREG(os.lstat(path).st_mode)
    except OSError:
        return False


def clean_left_temp_dirs(root: Path | None = None, now: float | None = None) -> list[Path]:
    """강제 종료 등으로 남은 사진 임시 폴더를 앱 시작 때 지운다. 지운 폴더 목록.

    - autopost-<pid>-<임의 8자>(0.1.4부터): 그 pid가 살아 있지 않을 때만 지운다(지금 도는 다른 앱의 폴더는 남김).
    - autopost-<임의 8자>(0.1.3까지, pid 없음): 6시간 넘게 바뀌지 않았고 안에 파일만 있을 때만 지운다.
    - 이름 규칙이 다르거나 폴더가 아니거나 링크·정션이면 건드리지 않는다.
    """
    root = Path(root or tempfile.gettempdir())
    now = time.time() if now is None else now
    removed: list[Path] = []
    try:
        entries = [e for e in root.iterdir() if e.name.startswith(TEMP_PREFIX)]
    except OSError:
        return removed
    for entry in entries:
        owned = _OWNED_NAME.match(entry.name)
        if not _plain_dir(entry):
            continue
        if owned:
            if pid_alive(int(owned.group(1))):
                continue
        elif _OLD_NAME.match(entry.name):
            try:
                old_enough = now - entry.stat().st_mtime >= OLD_DIR_MIN_AGE_SECONDS
            except OSError:
                continue
            if not old_enough or not _only_files(entry):
                continue
        else:
            continue
        shutil.rmtree(entry, ignore_errors=True)
        if not entry.exists():
            removed.append(entry)
    return removed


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
