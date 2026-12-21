"""공통 준비: 가짜 서버, 임시 LOCALAPPDATA, 설치된 Chrome 찾기(없으면 브라우저 테스트 skip)."""

from __future__ import annotations

import json
import os
import shutil
import sys
import tempfile
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
sys.path.insert(0, str(Path(__file__).resolve().parent))

from fake_server import FakeServer, fake_editor_config  # noqa: E402


def chrome_installed() -> bool:
    candidates = []
    for env in ("PROGRAMFILES", "PROGRAMFILES(X86)", "LOCALAPPDATA"):
        base = os.environ.get(env)
        if base:
            candidates.append(Path(base) / "Google" / "Chrome" / "Application" / "chrome.exe")
    candidates += [Path("/usr/bin/google-chrome"), Path("/Applications/Google Chrome.app")]
    return any(p.exists() for p in candidates) or shutil.which("google-chrome") is not None


needs_chrome = pytest.mark.skipif(not chrome_installed(), reason="설치된 Chrome이 없어 브라우저 테스트를 건너뜀")


@pytest.fixture(autouse=True)
def temp_root(tmp_path, monkeypatch):
    """앱의 임시 폴더(tempfile.gettempdir())를 테스트 폴더로 돌린다. 실제 %TEMP%의 autopost-* 폴더를 건드리지 않게."""
    root = tmp_path / "temp"
    root.mkdir()
    monkeypatch.setattr(tempfile, "tempdir", str(root))
    return root


@pytest.fixture
def server():
    s = FakeServer()
    yield s
    s.close()


@pytest.fixture
def local_app_data(tmp_path, monkeypatch):
    local = tmp_path / "local"
    local.mkdir()
    monkeypatch.setenv("LOCALAPPDATA", str(local))
    return local


@pytest.fixture
def editor_config_file(tmp_path, server):
    def write(**extra) -> Path:
        path = tmp_path / "editor.json"
        path.write_text(json.dumps(fake_editor_config(server.base, **extra), ensure_ascii=False), encoding="utf-8")
        return path

    return write


@pytest.fixture(autouse=True)
def hidden_tk_windows(monkeypatch):
    """테스트가 만드는 tk 창은 만들자마자 숨긴다(주 모니터에 창이 깜빡 뜨지 않게)."""
    try:
        import tkinter
    except ImportError:
        return
    original = tkinter.Tk

    class HiddenTk(original):
        def __init__(self, *args, **kwargs):
            super().__init__(*args, **kwargs)
            self.withdraw()

    monkeypatch.setattr(tkinter, "Tk", HiddenTk)
