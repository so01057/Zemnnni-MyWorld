"""설치된 Chrome(창 없이)으로 가짜 MyWorld·가짜 에디터에 붙여 보는 테스트. 실제 네이버·운영 MyWorld에 접속하지 않는다."""

from __future__ import annotations

import pytest

from autopost.flow import GUARD_STOPPED, Job, Progress
from autopost.paths import AppPaths
from autopost.worker import Options, Worker
from conftest import needs_chrome
from fake_server import sample_review

pytestmark = needs_chrome


class Recorder(Progress):
    def __init__(self):
        self.messages: list[str] = []
        self.blocks: list[tuple[int, int]] = []

    def message(self, text):
        self.messages.append(text)

    def block(self, index, total):
        self.blocks.append((index, total))


@pytest.fixture
def make_worker(server, local_app_data, editor_config_file, tmp_path):
    workers = []

    def make(blog_id: str | None = None, **config) -> Worker:
        paths = AppPaths.from_environment()
        options = Options(base_url=server.base, api_url=server.base, profile_dir=paths.profile_dir,
                          reports_dir=paths.reports_dir, editor_config=editor_config_file(**config),
                          headless=True)
        worker = Worker(options, paths, Recorder(), lambda: blog_id)
        worker.start()
        workers.append(worker)
        return worker

    yield make
    for w in workers:
        w.close()


def login_myworld(worker: Worker, server) -> None:
    """사람이 MyWorld 탭에서 로그인하는 대신 가짜 로그인 주소를 연다."""
    page = worker.session.myworld_page(server.base)
    assert not worker.myworld_logged_in()
    page.goto(server.base + "/mw-login")
    page.goto(server.base + "/")
    assert worker.wait_myworld_login(10)


def editor_types(worker: Worker) -> list[str]:
    frame = worker.session.naver_page().frame_locator("#mainFrame")
    return frame.locator(".se-component:not(.se-documentTitle)").evaluate_all(
        "els => els.filter(e => e.innerText.trim() || e.querySelector('img, hr'))"
        ".map(e => e.className.replace('se-component', '').trim())")


def test_saves_confirmed_review_and_reports_saved(make_worker, server):
    server.add(sample_review("R1"))
    worker = make_worker()
    login_myworld(worker, server)
    assert [r["reviewId"] for r in worker.list_reviews(False)] == ["R1"]
    report = worker.run([Job("R1", "지어낸 골목 국숫집")])
    rr = report.reviews[0]
    assert rr.result == "SAVED", report.render()
    assert rr.saved and rr.title_ok
    assert server.saved == 1 and server.published == 0
    assert server.save_results[0]["result"] == "SAVED"
    assert server.reviews["R1"]["status"] == "SAVED"
    statuses = {b.type: b.status for b in rr.blocks}
    assert statuses["sticker"] == "건너뜀"
    assert statuses["place"] == "넣음"
    assert [b.status for b in rr.blocks if b.type == "image"] == ["넣음", "넣음"]
    types = editor_types(worker)
    assert types.count("se-image") == 2
    assert "se-sectionTitle" in types and "se-quotation" in types and "se-horizontalLine" in types
    assert types[-1] == "se-placesMap"
    assert worker.progress.blocks[-1] == (len(rr.blocks), len(rr.blocks))
    text = report.path.read_text(encoding="utf-8")
    assert "지어낸 사진" not in text and "지어낸 골목 국숫집" not in text and "test-token" not in text


def test_place_with_different_first_result_is_skipped(make_worker, server):
    server.add(sample_review("R1", place_name="세상에 없는 가게"))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    place = [b for b in rr.blocks if b.type == "place"][0]
    assert place.skipped == "첫 검색 결과의 이름이 가게 이름과 달라 건너뜀"
    assert rr.result == "SAVED"
    assert "se-placesMap" not in editor_types(worker)


def test_publish_guard_stops_and_reports_failed(make_worker, server):
    server.add(sample_review("R1"))
    server.add(sample_review("R2"))
    worker = make_worker(saveButton="button[class*=publish_btn]")
    login_myworld(worker, server)
    report = worker.run([Job("R1"), Job("R2")])
    assert server.published == 0 and server.saved == 0
    assert report.reviews[0].reason == GUARD_STOPPED
    assert server.save_results == [{"reviewId": "R1", "draftVersion": 2, "result": "FAILED",
                                     "error": GUARD_STOPPED, "appVersion": report.app_version}]
    assert len(report.reviews) == 1


def test_test_draft_mode_saves_without_myworld(make_worker, server):
    worker = make_worker()
    report = worker.run_test()
    rr = report.reviews[0]
    assert rr.result == "SAVED", report.render()
    assert server.saved == 1
    assert not any(r.startswith(("GET /api", "POST /api")) for r in server.requests)
    assert [b.status for b in rr.blocks if b.type == "image"] == ["넣음"] * 3


def test_asks_blog_id_when_write_url_fails_and_keeps_it_out_of_report(make_worker, server):
    worker = make_worker(blog_id="fakeblogid", writeUrl=server.base + "/naver/nowhere", editorTimeoutMs=2000)
    report = worker.run_test()
    assert report.reviews[0].result == "SAVED", report.render()
    assert any("blog=fakeblogid" in r or r == "GET /naver/write" for r in server.requests)
    assert "fakeblogid" not in report.path.read_text(encoding="utf-8")


def test_next_method_when_first_inserts_nothing(make_worker, server):
    worker = make_worker(quoteButton="button.not-there", actionTimeoutMs=1500)
    report = worker.run_test()
    rr = report.reviews[0]
    quote = [b for b in rr.blocks if b.type == "quote"][0]
    assert [a.method for a in quote.attempts] == ["TOOLBAR", "CLIPBOARD_PASTE"]
    assert quote.attempts[0].error and not quote.attempts[0].inserted
    assert quote.status == "넣음"
    assert rr.result == "SAVED"
