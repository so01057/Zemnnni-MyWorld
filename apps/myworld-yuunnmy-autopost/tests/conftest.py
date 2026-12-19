"""공통 준비: 가짜 서버, 임시 LOCALAPPDATA, 설치된 Chrome 찾기(없으면 브라우저 테스트 skip)."""

from __future__ import annotations

import json
import os
import shutil
import sys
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
