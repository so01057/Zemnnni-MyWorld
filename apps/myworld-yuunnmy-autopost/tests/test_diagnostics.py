"""실패 출력에 붙는 브라우저 상태(tests/diagnostics.py). 일부러 Chrome을 죽여 종료 코드와 드라이버 로그가 남는지 본다."""

from __future__ import annotations

from conftest import needs_chrome
from diagnostics import exit_text, scrub
from test_browser import make_worker  # noqa: F401  (fixture)


def test_scrub_hides_home_folder_and_user_name():
    home, user = r"C:\Users\someone", "someone"
    assert scrub(r"C:\Users\someone\AppData\x.log", home, user) == r"~\AppData\x.log"
    assert scrub("C:/Users/Someone/AppData/x.log", home, user) == "~/AppData/x.log"
    assert scrub(r'"C:\\Users\\someone\\x"', home, user) == r'"~\\x"'
    assert scrub(r"D:\tmp\pytest-of-someone\a", home, user) == r"D:\tmp\pytest-of-<user>\a"
    assert scrub("남는 글", home, user) == "남는 글"


def test_exit_text():
    assert exit_text(None) == "살아 있음"
    assert exit_text(1) == "종료 코드 1"


def test_nothing_to_report_without_browser(browser_diagnostics):
    assert browser_diagnostics.render() == ""


@needs_chrome
def test_reports_exit_code_and_driver_log_when_chrome_dies(make_worker, server, browser_diagnostics, tmp_path):
    worker = make_worker()
    worker.session.myworld_page(server.base)
    chrome = worker.session._process
    chrome.kill()
    died = exit_text(chrome.poll())
    assert died != "살아 있음"
    text = browser_diagnostics.render()
    assert f"Chrome pid {chrome.pid}: {died} (실패한 때)" in text
    assert "Playwright 드라이버 pid" in text and "살아 있음 (실패한 때)" in text
    assert "Chrome 크래시 덤프: 0개" in text
    log = tmp_path / "browser-logs" / "driver-1.log"
    assert log.is_file() and "드라이버 로그: " in text and "driver-1.log" in text
    assert str(tmp_path) not in text
    worker.close()
    assert f"Chrome pid {chrome.pid}: {died} (앱이 끝내기 직전)" in browser_diagnostics.render()
