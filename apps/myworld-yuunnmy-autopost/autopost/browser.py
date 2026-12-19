"""설치된 Chrome(channel "chrome")을 전용 프로필로 연다. 브라우저를 내려받지 않는다.

탭은 둘이다: MyWorld 화면(로그인과 API fetch)과 네이버 글쓰기 창.
"""

from __future__ import annotations

import os
import re
import time
from pathlib import Path
from typing import Callable

from autopost.config import EditorConfig
from autopost.editor import EditorError, EditorPage
from autopost.paths import AppPaths

BLOG_ID = re.compile(r"^[A-Za-z0-9_-]{1,50}$")


class BrowserSession:
    def __init__(self, paths: AppPaths, profile_dir: Path, channel: str = "chrome", headless: bool = False):
        paths.require_dedicated_profile(profile_dir)
        self.paths = paths
        self.profile_dir = Path(profile_dir)
        self.channel = channel
        self.headless = headless
        self._pw = None
        self.context = None
        self._myworld_page = None
        self._naver_page = None

    def start(self) -> None:
        os.environ["PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD"] = "1"
        from playwright.sync_api import sync_playwright

        self.paths.require_dedicated_profile(self.profile_dir)
        self.profile_dir.mkdir(parents=True, exist_ok=True)
        self._pw = sync_playwright().start()
        self.context = self._pw.chromium.launch_persistent_context(
            str(self.profile_dir),
            channel=self.channel,
            headless=self.headless,
            viewport={"width": 1400, "height": 1000},
            locale="ko-KR",
            permissions=["clipboard-read", "clipboard-write"],
        )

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
        return self._naver_page

    def close(self) -> None:
        try:
            if self.context is not None:
                self.context.close()
        finally:
            self.context = None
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
        if self.logged_in():
            return
        page = self.session.naver_page()
        page.bring_to_front()
        page.goto(self.config.loginUrl)
        self.message("열린 Chrome 창에서 네이버에 직접 로그인하세요. 로그인되면 저절로 이어집니다.")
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
