"""모니터 고르기: 환경 변수 MYWORLD_AUTOPOST_MONITOR 또는 --monitor로 앱 창과 Chrome 창을 띄울 모니터를 정한다."""

from __future__ import annotations

import os
import re
from dataclasses import dataclass

ENV_NAME = "MYWORLD_AUTOPOST_MONITOR"
CHROME_SIZE = (1400, 1000)


@dataclass(frozen=True)
class Monitor:
    """작업 표시줄을 뺀 작업 영역(x, y, 폭, 높이). 보조 모니터는 음수 좌표일 수 있다."""
    name: str
    x: int
    y: int
    width: int
    height: int
    primary: bool = False

    @property
    def area(self) -> tuple[int, int, int, int]:
        return self.x, self.y, self.width, self.height


def list_monitors() -> list[Monitor]:
    """Windows의 EnumDisplayMonitors/GetMonitorInfo로 모니터 목록을 읽는다. 못 읽으면 빈 목록."""
    if os.name != "nt":
        return []
    try:
        import ctypes
        from ctypes import wintypes

        try:
            ctypes.windll.shcore.SetProcessDpiAwareness(1)
        except (AttributeError, OSError):
            pass

        class MonitorInfo(ctypes.Structure):
            _fields_ = [("cbSize", wintypes.DWORD), ("rcMonitor", wintypes.RECT), ("rcWork", wintypes.RECT),
                        ("dwFlags", wintypes.DWORD), ("szDevice", ctypes.c_wchar * 32)]

        found: list[Monitor] = []
        callback_type = ctypes.WINFUNCTYPE(ctypes.c_int, wintypes.HMONITOR, wintypes.HDC,
                                           ctypes.POINTER(wintypes.RECT), wintypes.LPARAM)

        def callback(handle, _dc, _rect, _data):
            info = MonitorInfo()
            info.cbSize = ctypes.sizeof(MonitorInfo)
            if ctypes.windll.user32.GetMonitorInfoW(handle, ctypes.byref(info)):
                w = info.rcWork
                found.append(Monitor(info.szDevice, w.left, w.top, w.right - w.left, w.bottom - w.top,
                                     bool(info.dwFlags & 1)))
            return 1

        ctypes.windll.user32.EnumDisplayMonitors(None, None, callback_type(callback), 0)
        return found
    except (AttributeError, OSError):
        return []


def pick_monitor(monitors: list[Monitor], spec: str | None) -> Monitor | None:
    """spec이 `\\\\.\\DISPLAY1`이나 `DISPLAY1`, 번호 `1`이면 그 모니터. 비었거나 없는 이름이면 주 모니터, 목록이 비면 None."""
    primary = next((m for m in monitors if m.primary), monitors[0] if monitors else None)
    spec = (spec or "").strip()
    if not spec:
        return primary
    match = re.fullmatch(r"(?:\\\\\.\\)?(?:DISPLAY)?(\d+)", spec, re.IGNORECASE)
    wanted = f"DISPLAY{int(match.group(1))}" if match else spec.rsplit("\\", 1)[-1].upper()
    for m in monitors:
        if m.name.rsplit("\\", 1)[-1].upper() == wanted:
            return m
    return primary


def chrome_bounds(area: tuple[int, int, int, int]) -> tuple[int, int, int, int]:
    """Chrome 창의 (x, y, 폭, 높이): 기본 크기를 작업 영역 안에 맞추고 가운데에 둔다."""
    ax, ay, aw, ah = area
    w, h = min(CHROME_SIZE[0], aw), min(CHROME_SIZE[1], ah)
    return ax + (aw - w) // 2, ay + (ah - h) // 2, w, h


def chrome_area(area: tuple[int, int, int, int], screen: dict | None) -> tuple[int, int, int, int]:
    """Chrome 창을 놓을 작업 영역을 Chrome 좌표(DIP)로.

    앱은 system DPI aware라 배율이 다른 보조 모니터의 위치를 실제 픽셀 원점 그대로, 크기는 논리 크기로 읽는다.
    Chrome은 그 모니터를 다른 원점(예: 125% 모니터의 y -270이 -216)에 두므로, 그 값을 그대로 쓰면 창 위쪽 끝이
    모니터 밖으로 나간다(2026-12-21 이 PC에서 top -313). 창을 그 모니터로 옮긴 뒤 페이지가 본 작업 영역
    (screen.availLeft·availTop·availWidth·availHeight)의 크기가 고른 모니터와 같으면 그 원점을 쓴다. 다르면(다른 모니터에
    떨어짐) 고른 값 그대로."""
    if not screen:
        return area
    try:
        left, top, width, height = (int(screen[k]) for k in ("availLeft", "availTop", "availWidth", "availHeight"))
    except (KeyError, TypeError, ValueError):
        return area
    if abs(width - area[2]) > 2 or abs(height - area[3]) > 2:
        return area
    return left, top, width, height


def selected_area(spec: str | None) -> tuple[int, int, int, int] | None:
    """고른 모니터의 작업 영역. 모니터를 지정하지 않았거나 못 읽으면 None(지금처럼 주 모니터·기본 위치)."""
    if not (spec or "").strip():
        return None
    monitor = pick_monitor(list_monitors(), spec)
    return monitor.area if monitor else None
