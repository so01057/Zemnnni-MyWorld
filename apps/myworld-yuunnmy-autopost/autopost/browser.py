"""설치된 Chrome(channel "chrome")을 전용 프로필로 연다. 브라우저를 내려받지 않는다.

탭은 둘이다: MyWorld 화면(로그인과 API fetch)과 네이버 글쓰기 창.
"""

from __future__ import annotations

import os
import re
import shutil
import subprocess
import time
from pathlib import Path
from typing import Callable

from playwright.sync_api import Error as PlaywrightError

from autopost import shutdown
from autopost.config import EditorConfig
from autopost.editor import EditorError, EditorPage
from autopost.monitors import CHROME_SIZE, chrome_area, chrome_bounds
from autopost.owned import OwnedProcess
from autopost.paths import AppPaths

BLOG_ID = re.compile(r"^[A-Za-z0-9_-]{1,50}$")


class BrowserError(RuntimeError):
    """Chrome을 띄우거나 붙지 못함. 문구는 고정이다."""


CHANNEL_PATHS = {
    "chrome": (("PROGRAMFILES", "Google/Chrome/Application/chrome.exe"),
               ("PROGRAMFILES(X86)", "Google/Chrome/Application/chrome.exe"),
               ("LOCALAPPDATA", "Google/Chrome/Application/chrome.exe")),
    "msedge": (("PROGRAMFILES(X86)", "Microsoft/Edge/Application/msedge.exe"),
               ("PROGRAMFILES", "Microsoft/Edge/Application/msedge.exe")),
}
UNIX_PATHS = {"chrome": ("/usr/bin/google-chrome", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome")}
PORT_FILE = shutdown.PORT_FILE
START_TIMEOUT_S = 30
CLOSE_WAIT_S = 15
KILL_WAIT_S = 5
FORCED_CLOSE_NOTE = ("Chrome이 제때 닫히지 않아 강제로 끝냈습니다. 다음에 켤 때 복구 안내가 뜨지 않게 프로필의 종료 표시를 "
                     "정상으로 고쳤습니다.")
# 창이 놓인 모니터의 작업 영역(Chrome 좌표). 창 위치를 맞출 때만 읽는다.
SCREEN_JS = ("() => ({availLeft: screen.availLeft, availTop: screen.availTop, "
             "availWidth: screen.availWidth, availHeight: screen.availHeight})")
KEEP_LOGIN_HINT = "네이버 로그인 화면에서 '로그인 상태 유지'를 켜 주세요. 그래야 다음에도 로그인이 이어집니다."


def find_browser(channel: str) -> Path:
    """설치된 브라우저 실행 파일. 내려받지 않는다."""
    for env, rel in CHANNEL_PATHS.get(channel, ()):
        base = os.environ.get(env)
        if base and (Path(base) / rel).is_file():
            return Path(base) / rel
    for candidate in UNIX_PATHS.get(channel, ()):
        if Path(candidate).is_file():
            return Path(candidate)
    found = shutil.which("google-chrome" if channel == "chrome" else channel)
    if found:
        return Path(found)
    raise BrowserError(f"설치된 브라우저를 찾지 못했습니다: {channel}")


def browser_args(exe: Path, profile_dir: Path, headless: bool, url: str = "about:blank",
                 debug_port: bool = True, area: tuple[int, int, int, int] | None = None) -> list[str]:
    """보통 Chrome과 같은 인자에 디버깅 포트만 더한다. --enable-automation·--no-sandbox 같은 자동화 인자는 넣지 않는다.

    포트 0은 Chrome이 빈 포트를 골라 프로필 폴더의 DevToolsActivePort에 적게 한다. 127.0.0.1에서만 열린다.
    debug_port=False는 로그인용 보통 창이다. 디버깅 포트가 열려 있으면 Chrome이 navigator.webdriver를 켜서
    네이버가 자동 로그인으로 볼 수 있으므로, 사람이 로그인하는 창에는 포트를 열지 않는다.
    area가 있으면 그 작업 영역(고른 모니터) 안에 창을 놓는다. 위치·크기 인자만 더한다.
    """
    args = [str(exe), f"--user-data-dir={profile_dir}"]
    if debug_port:
        args.append("--remote-debugging-port=0")
    args += ["--no-first-run", "--no-default-browser-check", "--lang=ko-KR"]
    if area:
        x, y, w, h = chrome_bounds(area)
        args.append(f"--window-position={x},{y}")
    else:
        w, h = CHROME_SIZE
    args.append(f"--window-size={w},{h}")
    if headless:
        args.append("--headless=new")
    return args + [url]


class BrowserSession:
    """설치된 Chrome을 보통 프로세스로 띄우고 CDP(127.0.0.1)로 붙는다.

    Playwright가 직접 띄우면(launch_persistent_context) --enable-automation·--no-sandbox 같은 인자와
    navigator.webdriver가 붙어 네이버가 낯선 자동 로그인으로 보고 "아이디 보호"를 건다. 그래서 Chrome은 사람이 여는
    것과 같은 모양으로 띄우고, 사람이 그 창에서 로그인한 뒤 앱은 글쓰기 창만 조작한다. 앱이 끝나면 Chrome을 닫는다.
    앱이 띄운 Chrome은 OwnedProcess로 앱 프로세스에 묶여, 앱이 강제로 끝나도 함께 끝난다.
    """

    def __init__(self, paths: AppPaths, profile_dir: Path, channel: str = "chrome", headless: bool = False,
                 area: tuple[int, int, int, int] | None = None):
        paths.require_dedicated_profile(profile_dir)
        self.paths = paths
        self.profile_dir = Path(profile_dir)
        self.channel = channel
        self.headless = headless
        self.area = area
        self._pw = None
        self._process: OwnedProcess | None = None
        self._browser = None
        self.context = None
        self._myworld_page = None
        self._naver_page = None
        self.restarts = 0
        self.forced_close = False

    def start(self) -> None:
        os.environ["PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD"] = "1"
        from playwright.sync_api import sync_playwright

        self.paths.require_dedicated_profile(self.profile_dir)
        self.profile_dir.mkdir(parents=True, exist_ok=True)
        port_file = self.profile_dir / PORT_FILE
        port_file.unlink(missing_ok=True)
        shutdown.recover_exit_type(self.profile_dir)
        exe = find_browser(self.channel)
        self._process = OwnedProcess(browser_args(exe, self.profile_dir, self.headless, area=self.area))
        try:
            port = self._wait_port(port_file)
            self._pw = sync_playwright().start()
            self._browser = self._pw.chromium.connect_over_cdp(f"http://127.0.0.1:{port}")
            self.context = self._browser.contexts[0]
            for page in self.context.pages:
                self.place_window(page)
        except BaseException:
            self.close()
            raise
        try:
            self.context.grant_permissions(["clipboard-read", "clipboard-write"])
        except PlaywrightError:
            pass

    def place_window(self, page) -> None:
        """고른 모니터가 있으면 이 페이지의 창을 그 작업 영역으로 옮긴다(CDP Browser.setWindowBounds).

        Chrome을 띄운 뒤 그 창(인자로 준 위치가 배율 때문에 어긋날 수 있음)과 새 페이지가 다른 곳에 열렸을 때를 위한
        것이다. 고른 값으로 한 번 옮긴 뒤 페이지가 본 작업 영역(Chrome 좌표)으로 다시 맞춘다(monitors.chrome_area).
        이미 떠 있는 Chrome 창도 CDP로 옮겨진다(2026-12-21 이 PC 125% 보조 모니터에서 확인). 못 옮겨도 계속한다."""
        if self.area is None or self.headless:
            return
        try:
            cdp = self.context.new_cdp_session(page)
            try:
                window = cdp.send("Browser.getWindowForTarget")["windowId"]
                first = chrome_bounds(self.area)
                self._set_bounds(cdp, window, first)
                try:
                    screen = page.evaluate(SCREEN_JS)
                except PlaywrightError:
                    screen = None
                fitted = chrome_bounds(chrome_area(self.area, screen))
                if fitted != first:
                    self._set_bounds(cdp, window, fitted)
            finally:
                cdp.detach()
        except PlaywrightError:
            pass

    @staticmethod
    def _set_bounds(cdp, window: int, bounds: tuple[int, int, int, int]) -> None:
        x, y, w, h = bounds
        cdp.send("Browser.setWindowBounds", {"windowId": window, "bounds": {
            "windowState": "normal", "left": x, "top": y, "width": w, "height": h}})

    def login_in_plain_browser(self, url: str, timeout_s: float, message: Callable[[str], None]) -> None:
        """앱 Chrome을 닫고 디버깅 포트 없는 보통 Chrome을 같은 프로필로 연다. 사람이 로그인하고 그 창을 닫으면
        앱 Chrome을 다시 띄운다. 그 창에서는 앱이 아무것도 하지 않는다."""
        self.close()
        exe = find_browser(self.channel)
        plain = OwnedProcess(browser_args(exe, self.profile_dir, False, url, debug_port=False, area=self.area))
        self._process = plain
        message("새로 뜬 Chrome 창에서 네이버에 직접 로그인한 뒤 그 창을 닫으세요. 창을 닫으면 저절로 이어집니다.\n"
                + KEEP_LOGIN_HINT)
        try:
            plain.wait(timeout=timeout_s)
        except subprocess.TimeoutExpired:
            raise EditorError("네이버 로그인을 기다리다 시간이 지났습니다.")
        finally:
            self._end(plain, wait_s=0)
            self._process = None
            self.start()
            self.restarts += 1

    def _wait_port(self, port_file: Path) -> int:
        deadline = time.monotonic() + START_TIMEOUT_S
        while time.monotonic() < deadline:
            if self._process.poll() is not None and not port_file.exists():
                raise BrowserError("전용 프로필 Chrome이 이미 열려 있거나 바로 닫혔습니다. 그 창을 닫고 다시 하세요.")
            try:
                first = port_file.read_text(encoding="utf-8").splitlines()[0].strip()
                if first.isdigit() and int(first) > 0:
                    return int(first)
            except (OSError, IndexError):
                pass
            time.sleep(0.2)
        raise BrowserError("Chrome 디버깅 포트를 열지 못했습니다.")

    def kill(self) -> None:
        """Playwright를 거치지 않고 앱이 띄운 Chrome(과 그 자식)을 끝낸다. 작업 스레드가 멈춰 close()를 부를 수 없을 때
        다른 스레드에서 부른다. 먼저 디버깅 포트로 Browser.close를 보내 정상 종료를 기다리고, 그래도 안 닫히면 끝낸다.
        프로필 폴더는 그대로 둔다."""
        process = self._process
        if process is not None:
            sent = process.poll() is None and shutdown.close_via_devtools(self.profile_dir)
            self._end(process, KILL_WAIT_S if sent else 0)

    def _end(self, process: OwnedProcess, wait_s: float) -> None:
        """Chrome 본 프로세스가 스스로 끝나기를 wait_s초 기다린 뒤 남은 묶음을 끝낸다. 본 프로세스를 강제로 끝냈으면
        다음 실행에 "제대로 종료되지 않음" 풍선이 뜨지 않게 프로필의 exit_type을 Normal로 고친다."""
        if process.poll() is None and wait_s > 0:
            try:
                process.wait(timeout=wait_s)
            except subprocess.TimeoutExpired:
                pass
        forced = process.poll() is None
        process.kill()
        self.forced_close = self.forced_close or forced
        if forced or shutdown.exit_type(self.profile_dir) not in (None, shutdown.NORMAL):
            shutdown.mark_clean_exit(self.profile_dir)

    def myworld_page(self, base_url: str, reload: bool = False):
        page = self._myworld_page
        if page is None or page.is_closed():
            page = self.context.pages[0] if self.context.pages else self.context.new_page()
            self._myworld_page = page
            page.goto(base_url)
        elif reload:
            page.goto(base_url)
        return page

    def naver_page(self):
        if self._naver_page is None or self._naver_page.is_closed():
            self._naver_page = self.context.new_page()
            self.place_window(self._naver_page)
        return self._naver_page

    def close(self) -> None:
        """CDP Browser.close로 Chrome을 정상 종료해 디버깅 포트도 닫는다. 창 닫기와 같아서 프로필에 exit_type
        Normal이 남고 다음 실행에 복구 풍선이 뜨지 않는다. CLOSE_WAIT_S 안에 닫히지 않으면 프로세스를 끝낸다."""
        self._myworld_page = None
        self._naver_page = None
        sent = False
        try:
            if self._browser is not None:
                try:
                    self._browser.new_browser_cdp_session().send("Browser.close")
                    sent = True
                except PlaywrightError:
                    pass
        finally:
            self.context = None
            self._browser = None
            if self._process is not None:
                if not sent and self._process.poll() is None:
                    sent = shutdown.close_via_devtools(self.profile_dir)
                self._end(self._process, CLOSE_WAIT_S if sent else 0)
                self._process = None
            if self._pw is not None:
                self._pw.stop()
                self._pw = None


class NaverDriver:
    """네이버 로그인(사람이 직접)을 기다리고 글쓰기 창을 연다. 블로그 아이디는 그 실행에서만 메모리에 둔다."""

    def __init__(self, session: BrowserSession, config: EditorConfig,
                 ask_blog_id: Callable[[], str | None], message: Callable[[str], None]):
        self.session = session
        self.config = config
        self.ask_blog_id = ask_blog_id
        self.message = message
        self.blog_id: str | None = None

    def secrets(self) -> tuple[str, ...]:
        return (self.blog_id,) if self.blog_id else ()

    def logged_in(self) -> bool:
        return any(c.get("name") == self.config.loginCookie for c in self.session.context.cookies())

    def ensure_login(self) -> None:
        """창이 있으면 디버깅 포트 없는 보통 Chrome에서 사람이 로그인한다. 창 없이(--headless, 테스트) 돌 때는
        같은 창에서 로그인 주소를 열고 쿠키를 기다린다."""
        if self.logged_in():
            return
        if not self.session.headless:
            self.session.login_in_plain_browser(self.config.loginUrl, self.config.loginTimeoutMs / 1000, self.message)
            if not self.logged_in():
                raise EditorError("네이버 로그인을 확인하지 못했습니다. 로그인한 뒤 창을 닫았는지 확인하세요.")
            self.message("네이버 로그인을 확인했습니다.")
            return
        page = self.session.naver_page()
        page.goto(self.config.loginUrl)
        self.message("네이버 로그인을 기다립니다. " + KEEP_LOGIN_HINT)
        deadline = time.monotonic() + self.config.loginTimeoutMs / 1000
        while time.monotonic() < deadline:
            if page.is_closed():
                raise EditorError("네이버 로그인 전에 창이 닫혔습니다.")
            if self.logged_in():
                self.message("네이버 로그인을 확인했습니다.")
                return
            page.wait_for_timeout(1000)
        raise EditorError("네이버 로그인을 기다리다 시간이 지났습니다.")

    def open_editor(self) -> EditorPage:
        page = self.session.naver_page()
        page.bring_to_front()
        if self.blog_id:
            return EditorPage.open(page, self.config, self.config.write_url_for(self.blog_id))
        try:
            return EditorPage.open(page, self.config, self.config.writeUrl)
        except EditorError:
            blog_id = (self.ask_blog_id() or "").strip()
            if not BLOG_ID.match(blog_id):
                raise
            self.blog_id = blog_id
            return EditorPage.open(page, self.config, self.config.write_url_for(blog_id))

    def prepare(self) -> EditorPage:
        self.ensure_login()
        editor = self.open_editor()
        editor.settle()
        editor.dismiss_popups()
        return editor
