"""앱이 끝날 때 Chrome을 정상 종료해 프로필에 exit_type Normal이 남는지(다음 실행에 "비정상 종료" 풍선이 없게).

진짜 Chrome은 임시 전용 프로필(헤드리스)로 띄운다. 사람이 쓰는 프로필·주인 전용 프로필은 건드리지 않는다.
"""

from __future__ import annotations

import json
import os
import threading
from pathlib import Path

import pytest

from autopost import shutdown
from autopost.browser import BrowserSession
from autopost.paths import AppPaths
from conftest import needs_chrome


def write_prefs(profile: Path, exit_type: str, **extra) -> Path:
    prefs = profile / "Default" / "Preferences"
    prefs.parent.mkdir(parents=True, exist_ok=True)
    prefs.write_text(json.dumps({"profile": {"exit_type": exit_type, "name": "시험"}, **extra}), encoding="utf-8")
    return prefs


def test_exit_type_reads_and_marks_only_exit_type(tmp_path):
    assert shutdown.exit_type(tmp_path) is None
    prefs = write_prefs(tmp_path, "Crashed", other={"keep": 1})
    assert shutdown.exit_type(tmp_path) == "Crashed"
    assert shutdown.mark_clean_exit(tmp_path)
    data = json.loads(prefs.read_text(encoding="utf-8"))
    assert data == {"profile": {"exit_type": "Normal", "name": "시험"}, "other": {"keep": 1}}
    assert not list(prefs.parent.glob("*.autopost-tmp"))


def test_mark_clean_exit_leaves_broken_preferences_alone(tmp_path):
    prefs = tmp_path / "Default" / "Preferences"
    prefs.parent.mkdir(parents=True)
    prefs.write_text("{깨짐", encoding="utf-8")
    assert not shutdown.mark_clean_exit(tmp_path)
    assert prefs.read_text(encoding="utf-8") == "{깨짐"
    assert not shutdown.recover_exit_type(tmp_path)


def test_recover_exit_type_fixes_crashed_profile_before_start(tmp_path):
    write_prefs(tmp_path, "Crashed")
    assert shutdown.recover_exit_type(tmp_path)
    assert shutdown.exit_type(tmp_path) == "Normal"
    assert not shutdown.recover_exit_type(tmp_path)


def test_devtools_endpoint_needs_port_and_browser_path(tmp_path):
    assert shutdown.devtools_endpoint(tmp_path) is None
    (tmp_path / shutdown.PORT_FILE).write_text("9222\n/devtools/browser/abc\n", encoding="utf-8")
    assert shutdown.devtools_endpoint(tmp_path) == (9222, "/devtools/browser/abc")
    (tmp_path / shutdown.PORT_FILE).write_text("9222\n", encoding="utf-8")
    assert shutdown.devtools_endpoint(tmp_path) is None
    assert not shutdown.close_via_devtools(tmp_path)


def session(tmp_path: Path) -> BrowserSession:
    paths = AppPaths.from_environment({"LOCALAPPDATA": str(tmp_path / "local")})
    return BrowserSession(paths, tmp_path / "profile", headless=True)


@needs_chrome
@pytest.mark.parametrize("crashed_before", [False, True])
def test_close_leaves_profile_exit_type_normal(tmp_path, crashed_before):
    """close()는 Browser.close로 정상 종료한다. 지난번에 강제로 끝나 Crashed가 남은 프로필도 켜기 전에 고쳐,
    정상 종료 뒤 Normal이 남는다(Crashed가 남아 있으면 Chrome은 사람이 풍선을 닫을 때까지 Crashed를 유지한다)."""
    s = session(tmp_path)
    if crashed_before:
        write_prefs(s.profile_dir, "Crashed")
    s.start()
    assert shutdown.in_use(s.profile_dir) == (os.name == "nt")
    s.context.new_page().goto("about:blank")
    s.close()
    assert not s.forced_close
    assert shutdown.exit_type(s.profile_dir) == "Normal"
    assert not shutdown.in_use(s.profile_dir)


@needs_chrome
def test_kill_from_other_thread_closes_chrome_normally(tmp_path):
    """작업 스레드가 바쁠 때 창을 닫으면 화면 스레드가 kill()을 부른다. 그때도 디버깅 포트로 정상 종료한다."""
    s = session(tmp_path)
    s.start()
    process = s._process
    s.context.new_page().goto("about:blank")
    killer = threading.Thread(target=s.kill)
    killer.start()
    killer.join(30)
    assert process.poll() is not None
    assert not s.forced_close
    assert shutdown.exit_type(s.profile_dir) == "Normal"
    s._process = None
    s._browser = None
    s.close()


@needs_chrome
def test_forced_end_marks_profile_clean(tmp_path, monkeypatch):
    """Browser.close가 먹지 않아 끝까지 기다려도 안 닫히면 강제로 끝내고, 다음 실행에 풍선이 없게 Normal로 고친다."""
    s = session(tmp_path)
    s.start()
    write_prefs(s.profile_dir, "Crashed")
    monkeypatch.setattr(shutdown, "close_via_devtools", lambda profile, timeout_s=3.0: False)
    s._browser = None
    s.close()
    assert s.forced_close
    assert shutdown.exit_type(s.profile_dir) == "Normal"
