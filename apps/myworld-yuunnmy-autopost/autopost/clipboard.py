"""사용자의 클립보드를 리뷰 하나 넣기 전에 담아 두고, 넣은 뒤 되돌린다.

글·협찬 코드는 클립보드 붙여넣기(Ctrl+V)로 넣어서 작업 중에는 클립보드를 덮어쓴다. Windows에서는 메모리 핸들로 된
형식(글·HTML·파일 목록·DIB 사진 같은 대부분의 형식)을 바이트 그대로 담았다가 다시 올린다. GDI 핸들 형식(CF_BITMAP 등)은
담지 않는다(DIB가 있으면 Windows가 다시 만든다). 담은 내용은 메모리에만 두고 보고서·파일에 남기지 않는다.
"""

from __future__ import annotations

import sys
import time
from contextlib import contextmanager
from typing import Iterator, Protocol

Snapshot = list[tuple[int, bytes]]

# 메모리 핸들이 아닌 형식: 비트맵·메타파일·팔레트·주인 그림·개인 GDI 객체.
_NOT_GLOBAL = {2, 3, 9, 14, 0x80, 0x82, 0x83, 0x8E}
_GDI_FIRST, _GDI_LAST = 0x300, 0x3FF
_PRIVATE_FIRST, _PRIVATE_LAST = 0x200, 0x2FF


class Backend(Protocol):
    def save(self) -> Snapshot | None: ...

    def restore(self, snapshot: Snapshot) -> bool: ...


class NoClipboard:
    """Windows가 아닐 때(테스트). 아무것도 하지 않는다."""

    def save(self) -> Snapshot | None:
        return None

    def restore(self, snapshot: Snapshot) -> bool:
        return False


def keepable(fmt: int) -> bool:
    if fmt in _NOT_GLOBAL:
        return False
    return not (_GDI_FIRST <= fmt <= _GDI_LAST or _PRIVATE_FIRST <= fmt <= _PRIVATE_LAST)


class WindowsClipboard:
    GMEM_MOVEABLE = 0x0002

    def __init__(self):
        import ctypes
        from ctypes import wintypes

        self.ctypes = ctypes
        u = ctypes.WinDLL("user32", use_last_error=True)
        k = ctypes.WinDLL("kernel32", use_last_error=True)
        u.OpenClipboard.argtypes = [wintypes.HWND]
        u.OpenClipboard.restype = wintypes.BOOL
        u.CloseClipboard.restype = wintypes.BOOL
        u.EmptyClipboard.restype = wintypes.BOOL
        u.EnumClipboardFormats.argtypes = [wintypes.UINT]
        u.EnumClipboardFormats.restype = wintypes.UINT
        u.GetClipboardData.argtypes = [wintypes.UINT]
        u.GetClipboardData.restype = ctypes.c_void_p
        u.SetClipboardData.argtypes = [wintypes.UINT, ctypes.c_void_p]
        u.SetClipboardData.restype = ctypes.c_void_p
        k.GlobalLock.argtypes = [ctypes.c_void_p]
        k.GlobalLock.restype = ctypes.c_void_p
        k.GlobalUnlock.argtypes = [ctypes.c_void_p]
        k.GlobalUnlock.restype = wintypes.BOOL
        k.GlobalSize.argtypes = [ctypes.c_void_p]
        k.GlobalSize.restype = ctypes.c_size_t
        k.GlobalAlloc.argtypes = [wintypes.UINT, ctypes.c_size_t]
        k.GlobalAlloc.restype = ctypes.c_void_p
        k.GlobalFree.argtypes = [ctypes.c_void_p]
        k.GlobalFree.restype = ctypes.c_void_p
        self.u, self.k = u, k

    def _open(self) -> bool:
        """다른 프로그램이 잠깐 잡고 있을 수 있어 몇 번 다시 해 본다."""
        for _ in range(20):
            if self.u.OpenClipboard(None):
                return True
            time.sleep(0.05)
        return False

    def save(self) -> Snapshot | None:
        if not self._open():
            return None
        try:
            items: Snapshot = []
            fmt = self.u.EnumClipboardFormats(0)
            while fmt:
                if keepable(fmt):
                    data = self._read(fmt)
                    if data is not None:
                        items.append((fmt, data))
                fmt = self.u.EnumClipboardFormats(fmt)
            return items
        finally:
            self.u.CloseClipboard()

    def _read(self, fmt: int) -> bytes | None:
        handle = self.u.GetClipboardData(fmt)
        if not handle:
            return None
        size = self.k.GlobalSize(handle)
        pointer = self.k.GlobalLock(handle)
        if not pointer:
            return None
        try:
            return self.ctypes.string_at(pointer, size)
        finally:
            self.k.GlobalUnlock(handle)

    def restore(self, snapshot: Snapshot) -> bool:
        if not self._open():
            return False
        try:
            self.u.EmptyClipboard()
            ok = True
            for fmt, data in snapshot:
                ok = self._write(fmt, data) and ok
            return ok
        finally:
            self.u.CloseClipboard()

    def _write(self, fmt: int, data: bytes) -> bool:
        handle = self.k.GlobalAlloc(self.GMEM_MOVEABLE, max(1, len(data)))
        if not handle:
            return False
        pointer = self.k.GlobalLock(handle)
        if not pointer:
            self.k.GlobalFree(handle)
            return False
        self.ctypes.memmove(pointer, data, len(data))
        self.k.GlobalUnlock(handle)
        if not self.u.SetClipboardData(fmt, handle):
            self.k.GlobalFree(handle)
            return False
        return True


def default_backend() -> Backend:
    return WindowsClipboard() if sys.platform == "win32" else NoClipboard()


@contextmanager
def kept_clipboard(backend: Backend | None = None) -> Iterator[None]:
    """안에서 클립보드를 덮어써도 끝나면(오류·안전장치로 멈춰도) 처음 내용으로 되돌린다.

    처음 내용을 담지 못했으면 되돌리지 않는다(빈 클립보드로 지우지 않게).
    """
    backend = backend or default_backend()
    snapshot = backend.save()
    try:
        yield
    finally:
        if snapshot is not None:
            backend.restore(snapshot)
