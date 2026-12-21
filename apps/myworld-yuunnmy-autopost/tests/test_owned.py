"""앱이 강제로 끝나도 앱이 띄운 Chrome(과 그 자식)은 함께 끝나고, 사람이 따로 켠 Chrome은 남는지. 진짜 Chrome 대신 가짜 프로세스로 본다."""

from __future__ import annotations

import os
import subprocess
import sys
import time
from pathlib import Path

import pytest

from autopost.owned import OwnedProcess

APP_ROOT = Path(__file__).resolve().parent.parent
IS_WINDOWS = os.name == "nt"

pytestmark = pytest.mark.skipif(not (IS_WINDOWS or sys.platform.startswith("linux")),
                                reason="Windows Job Object·Linux PDEATHSIG만 다룬다")

FAKE_CHROME = """
import os, subprocess, sys, time
from pathlib import Path
child = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(120)"])
Path(sys.argv[1] + ".tmp").write_text(str(child.pid))
os.replace(sys.argv[1] + ".tmp", sys.argv[1])
time.sleep(120)
"""

FAKE_APP = """
import os, sys, time
from pathlib import Path
sys.path.insert(0, sys.argv[1])
from autopost.owned import OwnedProcess
chrome = OwnedProcess([sys.executable, sys.argv[2], sys.argv[3]])
Path(sys.argv[4] + ".tmp").write_text(f"{chrome.pid} {int(chrome.bound)}")
os.replace(sys.argv[4] + ".tmp", sys.argv[4])
time.sleep(120)
"""


def alive(pid: int) -> bool:
    if IS_WINDOWS:
        import ctypes

        kernel32 = ctypes.WinDLL("kernel32")
        kernel32.OpenProcess.restype = ctypes.c_void_p
        kernel32.WaitForSingleObject.argtypes = (ctypes.c_void_p, ctypes.c_uint32)
        kernel32.CloseHandle.argtypes = (ctypes.c_void_p,)
        handle = kernel32.OpenProcess(0x00100000, False, pid)
        if not handle:
            return False
        try:
            return kernel32.WaitForSingleObject(handle, 0) == 0x102
        finally:
            kernel32.CloseHandle(handle)
    try:
        state = Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()[0]
    except OSError:
        return False
    return state not in ("Z", "X")


# 병렬 pytest로 PC가 바쁘면 파이썬 프로세스가 뜨고 끝나는 데 10초를 넘기기도 해서 넉넉히 기다린다.
WAIT_S = 45


def wait_until(check, timeout: float = WAIT_S) -> bool:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if check():
            return True
        time.sleep(0.1)
    return check()


def read_when_ready(path: Path) -> str:
    """가짜 프로세스는 임시 파일에 쓴 뒤 이름을 바꿔(os.replace) 반쯤 쓴 숫자를 읽지 않는다."""
    assert wait_until(lambda: path.exists() and path.read_text().strip() != ""), path
    return path.read_text().strip()


def test_app_killed_takes_its_chrome_and_leaves_user_chrome(tmp_path):
    fake_chrome = tmp_path / "fake_chrome.py"
    fake_chrome.write_text(FAKE_CHROME, encoding="utf-8")
    fake_app = tmp_path / "fake_app.py"
    fake_app.write_text(FAKE_APP, encoding="utf-8")

    user_chrome = subprocess.Popen([sys.executable, str(fake_chrome), str(tmp_path / "user_child.pid")])
    app = subprocess.Popen([sys.executable, str(fake_app), str(APP_ROOT), str(fake_chrome),
                            str(tmp_path / "app_child.pid"), str(tmp_path / "app_chrome.pid")])
    try:
        chrome_pid, bound = (int(x) for x in read_when_ready(tmp_path / "app_chrome.pid").split())
        grandchild_pid = int(read_when_ready(tmp_path / "app_child.pid"))
        user_child_pid = int(read_when_ready(tmp_path / "user_child.pid"))
        assert alive(chrome_pid) and alive(grandchild_pid)
        assert bound == int(IS_WINDOWS)

        app.kill()
        app.wait(timeout=WAIT_S)

        assert wait_until(lambda: not alive(chrome_pid)), "앱이 띄운 가짜 Chrome이 남았다"
        if IS_WINDOWS:
            assert wait_until(lambda: not alive(grandchild_pid)), "앱이 띄운 Chrome의 자식이 남았다"
        assert user_chrome.poll() is None and alive(user_child_pid), "사용자가 켠 Chrome이 끝났다"
    finally:
        for proc in (app, user_chrome):
            if proc.poll() is None:
                proc.kill()
                proc.wait(timeout=WAIT_S)
        for name in ("app_child.pid", "user_child.pid"):
            path = tmp_path / name
            if path.exists() and alive(int(path.read_text())):
                os.kill(int(path.read_text()), 9)


def test_kill_ends_process_and_its_children(tmp_path):
    fake_chrome = tmp_path / "fake_chrome.py"
    fake_chrome.write_text(FAKE_CHROME, encoding="utf-8")
    chrome = OwnedProcess([sys.executable, str(fake_chrome), str(tmp_path / "child.pid")])
    child_pid = int(read_when_ready(tmp_path / "child.pid"))
    try:
        chrome.kill()
        assert chrome.poll() is not None
        if IS_WINDOWS:
            assert wait_until(lambda: not alive(child_pid))
        chrome.kill()
    finally:
        if alive(child_pid):
            os.kill(child_pid, 9)


def test_login_window_shows_keep_login_hint_and_is_closed_after(tmp_path, monkeypatch):
    """로그인 창을 열 때 '로그인 상태 유지' 안내를 보이고, 창이 끝나면 앱이 띄운 프로세스를 남기지 않는다."""
    from autopost import browser
    from autopost.paths import AppPaths

    paths = AppPaths.from_environment({"LOCALAPPDATA": str(tmp_path)})
    session = browser.BrowserSession(paths, paths.profile_dir)
    monkeypatch.setattr(browser, "find_browser", lambda channel: Path(sys.executable))
    monkeypatch.setattr(browser, "browser_args", lambda *a, **k: [sys.executable, "-c", "pass"])
    starts = []
    monkeypatch.setattr(session, "start", lambda: starts.append(1))
    messages: list[str] = []
    session.login_in_plain_browser("http://127.0.0.1:9/login", 30, messages.append)
    assert any("'로그인 상태 유지'를 켜 주세요" in m for m in messages), messages
    assert session._process is None and starts == [1]
