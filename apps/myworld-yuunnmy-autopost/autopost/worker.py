"""브라우저를 가진 쪽. Playwright sync API는 만든 스레드에서만 쓸 수 있어서, 화면은 이 객체를 작업 스레드 하나에서만 부른다."""

from __future__ import annotations

import time
from dataclasses import dataclass
from pathlib import Path
from typing import Callable

from autopost.monitors import selected_area
from autopost.browser import FORCED_CLOSE_NOTE, BrowserSession, NaverDriver
from autopost.config import EditorConfig
from autopost.flow import EditorDriver, Job, Progress, run_reviews, run_test_draft
from autopost.myworld import MyWorldApi, PageTransport, is_newer
from autopost.paths import AppPaths
from autopost.poster import Poster
from autopost.report import ReportWriter, RunReport
from autopost.version import VERSION


@dataclass
class Options:
    base_url: str
    api_url: str
    profile_dir: Path
    reports_dir: Path
    editor_config: Path
    channel: str = "chrome"
    headless: bool = False
    diagnose: bool = False
    monitor: str | None = None


class Worker:
    def __init__(self, options: Options, paths: AppPaths, progress: Progress,
                 ask_blog_id: Callable[[], str | None]):
        self.options = options
        self.paths = paths
        self.progress = progress
        self.ask_blog_id = ask_blog_id
        self.config = EditorConfig.load(options.editor_config)
        self.session = BrowserSession(paths, options.profile_dir, options.channel, options.headless,
                                      selected_area(options.monitor))
        self.writer = ReportWriter(options.reports_dir)
        self.api: MyWorldApi | None = None
        self.naver: NaverDriver | None = None

    def start(self) -> None:
        self.session.start()
        self.naver = NaverDriver(self.session, self.config, self.ask_blog_id, self.progress.message)

    def myworld_api(self) -> MyWorldApi:
        if self.api is None:
            self.session.myworld_page(self.options.base_url)
            self.api = MyWorldApi(PageTransport(lambda: self.session.myworld_page(self.options.base_url)),
                                  self.options.api_url)
        return self.api

    def myworld_logged_in(self, eager: bool = False) -> bool:
        """silent를 부를 간격은 LoginPacer가 정한다. 자주 불러도 된다. eager면 되도록 바로 확인한다."""
        return self.myworld_api().check_login(eager)

    def wait_myworld_login(self, timeout_s: float, should_stop: Callable[[], bool] = lambda: False) -> bool:
        """사람이 MyWorld 탭에서 로그인할 때까지 기다린다. 처음 한 번은 바로 확인한다."""
        deadline = time.monotonic() + timeout_s
        eager = True
        while True:
            if self.myworld_logged_in(eager):
                return True
            eager = False
            if time.monotonic() >= deadline or should_stop():
                return False
            self.session.myworld_page(self.options.base_url).wait_for_timeout(1000)

    def naver_logged_in(self) -> bool:
        return self.naver is not None and self.naver.logged_in()

    def newer_version(self) -> str | None:
        latest = self.myworld_api().latest_release()
        return latest if is_newer(latest, VERSION) else None

    def list_reviews(self, include_saved: bool) -> list[dict]:
        return self.myworld_api().list_reviews(include_saved)

    def _driver(self) -> EditorDriver:
        naver = self.naver
        return EditorDriver(naver, lambda: Poster(self.config, naver.secrets, self.progress.block,
                                                  self.options.diagnose))

    def run(self, jobs: list[Job]) -> RunReport:
        return run_reviews(self.myworld_api(), self._driver(), jobs, VERSION, self.writer, self.progress)

    def run_test(self) -> RunReport:
        return run_test_draft(self._driver(), VERSION, self.writer, self.progress)

    def close(self) -> None:
        self.session.close()
        if self.session.forced_close:
            self.progress.message(FORCED_CLOSE_NOTE)
