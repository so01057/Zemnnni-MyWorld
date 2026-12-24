"""브라우저 테스트가 실패했을 때 실패 출력에 붙일 것: Chrome 종료 코드, Playwright 드라이버 종료 코드와 로그.

드라이버 연결이 끊기거나 Chrome이 죽어서 떨어진 테스트는 예외 문구(TargetClosedError 등)만으로는 누가 먼저 죽었는지
알 수 없다. 그래서 테스트마다 BrowserSession이 띄운 프로세스를 지켜보다가, 테스트가 실패하면 그때의 상태를 적는다.
앱 코드는 바꾸지 않고 테스트 동안만 BrowserSession의 start·close·_end를 감싼다.

드라이버 로그는 Playwright 드라이버(node)가 DEBUG_FILE에 쓰는 pw:api·pw:browser 로그다. 테스트의 tmp_path 아래에
남는다(pytest가 최근 3번의 실행 폴더를 남긴다). 찍는 값에서 사용자 폴더와 사용자 이름은 가린다.
"""

from __future__ import annotations

import getpass
import os
import re
from pathlib import Path

from autopost.browser import BrowserSession

DRIVER_DEBUG = "pw:api,pw:browser"
TAIL_LINES = 15
CRASH_DUMPS = ("Crashpad", "reports")


def scrub(text: str, home: str | None = None, user: str | None = None) -> str:
    """사용자 폴더 경로는 ~로, 남은 사용자 이름은 <user>로 바꾼다(역슬래시·슬래시·JSON으로 겹친 역슬래시 모두)."""
    home = str(Path.home()) if home is None else home
    user = _user() if user is None else user
    if home:
        parts = [re.escape(p) for p in re.split(r"[\\/]+", home) if p]
        text = re.sub(r"[\\/]*" + r"[\\/]+".join(parts), "~", text, flags=re.IGNORECASE)
    if len(user) >= 3:
        text = re.sub(re.escape(user), "<user>", text, flags=re.IGNORECASE)
    return text


def _user() -> str:
    try:
        return getpass.getuser()
    except (OSError, KeyError, ImportError):
        return ""


def exit_text(code: int | None) -> str:
    if code is None:
        return "살아 있음"
    if os.name == "nt" and (code < 0 or code > 0xFFFF):
        return f"종료 코드 {code} (0x{code & 0xFFFFFFFF:08X})"
    return f"종료 코드 {code}"


def driver_process(session: BrowserSession):
    """Playwright 드라이버(node) 프로세스. Playwright 안쪽 값(stop에 묶인 context manager가 쥔 transport)이라
    못 찾으면 None."""
    try:
        return session._pw.stop.__self__._client._transport._proc
    except AttributeError:
        return None


class BrowserDiagnostics:
    """한 테스트 동안 BrowserSession이 띄운 Chrome과 드라이버를 지켜본다."""

    def __init__(self, log_dir: Path, monkeypatch):
        self.log_dir = log_dir
        self.sessions: list[BrowserSession] = []
        self.logs: list[Path] = []
        self.ended: list[str] = []
        self._install(monkeypatch)

    def _install(self, monkeypatch) -> None:
        diag = self
        start, close, end = BrowserSession.start, BrowserSession.close, BrowserSession._end

        def traced_start(session):
            if session not in diag.sessions:
                diag.sessions.append(session)
            diag.log_dir.mkdir(parents=True, exist_ok=True)
            log = diag.log_dir / f"driver-{len(diag.logs) + 1}.log"
            diag.logs.append(log)
            monkeypatch.setenv("DEBUG", DRIVER_DEBUG)
            monkeypatch.setenv("DEBUG_FILE", str(log))
            return start(session)

        def traced_close(session):
            driver = diag._driver_line(session)
            if driver:
                diag.ended.append(driver + " (앱이 닫기 직전)")
            return close(session)

        def traced_end(session, process, wait_s):
            diag.ended.append(f"Chrome pid {process.pid}: {exit_text(process.poll())} (앱이 끝내기 직전)")
            return end(session, process, wait_s)

        monkeypatch.setattr(BrowserSession, "start", traced_start)
        monkeypatch.setattr(BrowserSession, "close", traced_close)
        monkeypatch.setattr(BrowserSession, "_end", traced_end)

    @staticmethod
    def _driver_line(session: BrowserSession) -> str | None:
        proc = driver_process(session)
        if proc is None:
            return None
        return f"Playwright 드라이버 pid {proc.pid}: {exit_text(proc.returncode)}"

    def render(self) -> str:
        """실패 출력에 붙일 글. 브라우저를 띄운 적이 없으면 빈 글."""
        if not self.sessions:
            return ""
        lines = list(self.ended)
        for session in self.sessions:
            process = session._process
            if process is not None:
                lines.append(f"Chrome pid {process.pid}: {exit_text(process.poll())} (실패한 때)")
            driver = self._driver_line(session)
            if driver:
                lines.append(driver + " (실패한 때)")
            reports = Path(session.profile_dir).joinpath(*CRASH_DUMPS)
            dumps = len(list(reports.glob("*.dmp"))) if reports.is_dir() else 0
            lines.append(f"Chrome 크래시 덤프: {dumps}개 ({reports})")
        for log in self.logs:
            lines.append(f"드라이버 로그: {log}")
            lines += ["    " + line for line in self._tail(log)]
        return scrub("\n".join(lines))

    @staticmethod
    def _tail(log: Path) -> list[str]:
        try:
            text = log.read_text(encoding="utf-8", errors="replace")
        except OSError:
            return ["(로그 파일 없음)"]
        return text.splitlines()[-TAIL_LINES:] or ["(빈 로그)"]
