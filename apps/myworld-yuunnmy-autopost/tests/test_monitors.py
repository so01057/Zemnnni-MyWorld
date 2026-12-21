"""모니터 고르기와 창 위치 계산 단위 시험(가짜 모니터 목록)."""

from __future__ import annotations

from autopost import monitors
from autopost.browser import browser_args
from autopost.monitors import Monitor, chrome_bounds, pick_monitor

MAIN = Monitor("\\\\.\\DISPLAY2", 0, 0, 2560, 1392, primary=True)
LEFT = Monitor("\\\\.\\DISPLAY1", 1920, -270, 2048, 1232)
FAKE = [LEFT, MAIN]


def test_pick_by_name_short_name_and_number():
    assert pick_monitor(FAKE, "\\\\.\\DISPLAY1") is LEFT
    assert pick_monitor(FAKE, "display1") is LEFT
    assert pick_monitor(FAKE, "1") is LEFT
    assert pick_monitor(FAKE, "2") is MAIN


def test_pick_falls_back_to_primary():
    assert pick_monitor(FAKE, None) is MAIN
    assert pick_monitor(FAKE, "") is MAIN
    assert pick_monitor(FAKE, "\\\\.\\DISPLAY9") is MAIN
    assert pick_monitor(FAKE, "nonsense") is MAIN
    assert pick_monitor([], "1") is None


def test_selected_area_without_spec_is_none(monkeypatch):
    monkeypatch.setattr(monitors, "list_monitors", lambda: FAKE)
    assert monitors.selected_area(None) is None
    assert monitors.selected_area("1") == (1920, -270, 2048, 1232)
    assert monitors.selected_area("7") == (0, 0, 2560, 1392)


def test_chrome_bounds_inside_negative_area():
    x, y, w, h = chrome_bounds(LEFT.area)
    assert (w, h) == (1400, 1000)
    assert LEFT.x <= x and x + w <= LEFT.x + LEFT.width
    assert LEFT.y <= y and y + h <= LEFT.y + LEFT.height
    small = chrome_bounds((-1000, -50, 800, 600))
    assert small == (-1000, -50, 800, 600)


def test_browser_args_position_only_with_area(tmp_path):
    exe, profile = tmp_path / "chrome.exe", tmp_path / "p"
    plain = browser_args(exe, profile, False)
    assert not any(a.startswith("--window-position") for a in plain)
    assert "--window-size=1400,1000" in plain
    placed = browser_args(exe, profile, False, area=LEFT.area)
    assert "--window-position=2244,-154" in placed
    assert not any("automation" in a for a in placed)
