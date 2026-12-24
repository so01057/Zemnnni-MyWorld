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

from diagnostics import BrowserDiagnostics, scrub  # noqa: E402
from fake_server import FakeServer, fake_editor_config  # noqa: E402

DIAGNOSTICS = pytest.StashKey[BrowserDiagnostics]()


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


@pytest.fixture(autouse=True)
def browser_diagnostics(request, tmp_path, monkeypatch):
    """테스트가 실패하면 Chrome·Playwright 드라이버의 종료 코드와 드라이버 로그가 실패 출력에 남게 한다."""
    diag = BrowserDiagnostics(tmp_path / "browser-logs", monkeypatch)
    request.node.stash[DIAGNOSTICS] = diag
    return diag


def diagnostics_text(diag: BrowserDiagnostics) -> str:
    """실패 출력에 붙일 글. 수집이 예외를 내면 그 한 줄만 남긴다. 여기서 예외가 새면 pytest가 INTERNALERROR로 멈춰
    원래 실패 출력이 사라진다."""
    try:
        return diag.render()
    except Exception as exc:
        kind = type(exc).__name__
        try:
            detail = scrub(" ".join(str(exc).split()))
        except Exception:
            detail = ""
        return f"진단 수집 실패: {kind}: {detail}" if detail else f"진단 수집 실패: {kind}"


@pytest.hookimpl(hookwrapper=True)
def pytest_runtest_makereport(item, call):
    outcome = yield
    report = outcome.get_result()
    diag = item.stash.get(DIAGNOSTICS, None)
    if report.failed and diag is not None:
        text = diagnostics_text(diag)
        if text:
            report.sections.append((f"autopost 브라우저 상태 ({report.when})", text))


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
