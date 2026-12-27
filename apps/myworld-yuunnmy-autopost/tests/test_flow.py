"""브라우저 없이 가짜 MyWorld로 도는 흐름 테스트: 목록·export·사진 확인·FAILED 보고·안전장치 멈춤·새 버전 알림."""

from __future__ import annotations

from pathlib import Path

import pytest

from autopost.blocks import Draft
from autopost.flow import GUARD_STOPPED, Job, run_reviews
from autopost.guard import PublishRefused
from autopost.myworld import ApiError, LoginPacer, MyWorldApi, Response, UrlTransport
from autopost.report import ReportWriter, ReviewReport
from fake_server import TOKEN, sample_review


class FakeDriver:
    """에디터 대신 받은 초안·사진을 적어 둔다."""

    def __init__(self, behavior: str = "save"):
        self.behavior = behavior
        self.posted: list[tuple[Draft, dict[str, Path]]] = []
        self.seen_files: list[Path] = []

    def secrets(self):
        return ()

    def post(self, draft: Draft, photos: dict[str, Path], rr: ReviewReport) -> None:
        self.posted.append((draft, dict(photos)))
        self.seen_files += [p for p in photos.values() if p.exists()]
        if self.behavior == "guard":
            raise PublishRefused("발행으로 보이는 대상이라 누르지 않음: 임시저장 버튼 (글자)")
        rr.saved = self.behavior == "save"
        rr.result = "SAVED" if rr.saved else "FAILED"
        rr.reason = None if rr.saved else "임시저장을 확인하지 못함"


def api_for(server, token=TOKEN) -> MyWorldApi:
    return MyWorldApi(UrlTransport(timeout=5), server.base, token)


def test_list_reviews_filters_status(server):
    server.add(sample_review("R1"))
    server.add(sample_review("R2", status="SAVED"))
    server.add(sample_review("R3", status="DRAFTED"))
    api = api_for(server)
    assert [r["reviewId"] for r in api.list_reviews(False)] == ["R1"]
    assert sorted(r["reviewId"] for r in api.list_reviews(True)) == ["R1", "R2"]
    assert "GET /api/v1/yuunnmy/review/reviews" in server.requests


def test_expired_token_refreshes_once(server):
    server.add(sample_review("R1"))
    server.allow_silent_without_cookie = True
    api = api_for(server, token="expired-test-token")
    assert [r["reviewId"] for r in api.list_reviews(False)] == ["R1"]
    assert server.requests.count("POST /api/v1/auth/silent") == 1


def test_not_logged_in(server):
    api = api_for(server, token=None)
    assert not api.refresh_login()
    with pytest.raises(ApiError) as e:
        api.list_reviews(False)
    assert e.value.status == 401


class Clock:
    now = 1000.0

    def __call__(self) -> float:
        return self.now


def silent_times(api, clock, seconds: int) -> list[int]:
    """1초마다 로그인을 물을 때 실제로 silent를 부른 때(초)."""
    start, times = clock.now, []
    for second in range(seconds):
        clock.now = start + second
        before = api.transport.requests
        api.check_login()
        if api.transport.requests > before:
            times.append(second)
    return times


class CountingTransport:
    """늘 정해진 상태로 답하는 silent. 답을 바꾸려면 replies에 (상태, Retry-After)를 넣는다."""

    def __init__(self, *replies):
        self.replies = list(replies)
        self.requests = 0

    def request(self, method, url, token, body):
        self.requests += 1
        status, retry_after = self.replies.pop(0) if self.replies else (401, None)
        content = b'{"data": {"accessToken": "test-token-not-real"}}' if status == 200 else b""
        return Response(status, "application/json", content, retry_after)


def test_login_wait_calls_silent_every_5s_then_every_15s():
    clock = Clock()
    times = silent_times(MyWorldApi(CountingTransport(), "http://x", pacer=LoginPacer(clock)), clock, 181)
    assert times == [*range(0, 121, 5), 135, 150, 165, 180]


@pytest.mark.parametrize("retry_after,rest", [("12", 12), (None, 30), ("Wed, 21 Oct 2026 07:28:00 GMT", 30), ("2", 5),
                                              ("300", 300), ("100000", 300), ("9" * 400, 300)])
def test_login_wait_rests_after_429(retry_after, rest):
    clock = Clock()
    api = MyWorldApi(CountingTransport((429, retry_after)), "http://x", pacer=LoginPacer(clock))
    then = 5 if rest < LoginPacer.SLOW_AFTER_S else 15
    assert silent_times(api, clock, rest + then + 1) == [0, rest, rest + then]


def test_coming_back_checks_login_at_once_except_while_resting():
    clock = Clock()
    transport = CountingTransport((401, None), (429, "20"), (200, None))
    api = MyWorldApi(transport, "http://x", pacer=LoginPacer(clock))
    assert not api.check_login()
    clock.now += 4
    assert not api.check_login(eager=True) and transport.requests == 1
    clock.now += 1
    assert not api.check_login(eager=True) and transport.requests == 2
    clock.now += 19
    assert not api.check_login(eager=True) and transport.requests == 2
    clock.now += 1
    assert api.check_login(eager=True) and transport.requests == 3
    assert api.check_login(eager=True) and transport.requests == 3


def test_coming_back_in_the_slow_phase_checks_5s_after_the_last_check():
    clock = Clock()
    transport = CountingTransport()
    api = MyWorldApi(transport, "http://x", pacer=LoginPacer(clock))
    silent_times(api, clock, 121)
    before = transport.requests
    clock.now += 3
    assert not api.check_login(eager=True) and transport.requests == before
    clock.now += 2
    assert not api.check_login() and transport.requests == before + 1


def test_login_wait_starts_over_after_a_login():
    """한참 기다려 로그인한 뒤 다시 로그아웃되면 처음처럼 5초마다 확인한다."""
    clock = Clock()
    transport = CountingTransport(*[(401, None)] * 25, (200, None))
    api = MyWorldApi(transport, "http://x", pacer=LoginPacer(clock))
    silent_times(api, clock, 136)
    assert api.logged_in
    clock.now += 60
    assert not api.refresh_login()
    clock.now += 1
    assert silent_times(api, clock, 15) == [4, 9, 14]


def test_retry_after_header_is_read_from_server(server):
    server.silent_retry_after = ["40"]
    clock = Clock()
    api = MyWorldApi(UrlTransport(10), server.base, pacer=LoginPacer(clock))
    assert not api.check_login()
    clock.now += 39
    assert not api.check_login(eager=True)
    assert server.requests.count("POST /api/v1/auth/silent") == 1
    clock.now += 1
    api.check_login()
    assert server.requests.count("POST /api/v1/auth/silent") == 2


def test_saves_review_and_reports_saved(server, tmp_path):
    server.add(sample_review("R1"))
    driver = FakeDriver()
    report = run_reviews(api_for(server), driver, [Job("R1", "가게")], "0.1.0", ReportWriter(tmp_path))
    draft, photos = driver.posted[0]
    assert draft.version == 2 and draft.title.startswith("[시험]")
    assert sorted(photos) == ["01_front.png", "02_menu.png"]
    assert all(p.name in photos for p in driver.seen_files)
    assert not any(p.exists() for p in photos.values()), "임시 사진은 끝나면 지운다"
    assert server.save_results == [{"reviewId": "R1", "draftVersion": 2, "result": "SAVED", "appVersion": "0.1.0"}]
    assert server.reviews["R1"]["status"] == "SAVED"
    assert report.reviews[0].reported == "보냄(SAVED)"
    text = report.path.read_text(encoding="utf-8")
    assert "가게" not in text and "[시험]" not in text, "보고서에 가게 이름·제목을 남기지 않는다"


def test_sha_mismatch_fails_only_that_review(server, tmp_path):
    bad = server.add(sample_review("R1"))
    bad["photos"][1]["sha256"] = "0" * 64
    server.add(sample_review("R2"))
    driver = FakeDriver()
    report = run_reviews(api_for(server), driver, [Job("R1"), Job("R2")], "0.1.0", ReportWriter(tmp_path))
    assert [d.review_id for d, _ in driver.posted] == ["R2"]
    assert [r["result"] for r in server.save_results] == ["FAILED", "SAVED"]
    assert server.save_results[0]["error"] == "사진 확인값(sha256)이 맞지 않음"
    assert report.reviews[0].result == "FAILED"


def test_missing_photo_and_not_exportable_are_reported_failed(server, tmp_path):
    missing = server.add(sample_review("R1"))
    missing["photosMissing"] = True
    server.add(sample_review("R2", status="DRAFTED"))
    driver = FakeDriver()
    report = run_reviews(api_for(server), driver, [Job("R1"), Job("R2", version_hint=2)], "0.1.0",
                         ReportWriter(tmp_path))
    assert driver.posted == []
    assert server.save_results[0]["error"] == "사진을 받지 못함(REVIEW010)"
    assert report.reviews[1].reason == "MyWorld 오류 REVIEW028"
    assert report.reviews[1].reported == "알리지 못함(REVIEW028)"


def test_version_mismatch_on_report_is_noted(server, tmp_path):
    server.add(sample_review("R1"))

    class Bump(FakeDriver):
        def post(self, draft, photos, rr):
            super().post(draft, photos, rr)
            server.reviews["R1"]["draftVersion"] = 3

    report = run_reviews(api_for(server), Bump(), [Job("R1")], "0.1.0", ReportWriter(tmp_path))
    assert report.reviews[0].reported == "알리지 못함(REVIEW029)"


def test_network_error_fails_that_review_and_continues(server, tmp_path):
    server.add(sample_review("R1"))
    server.add(sample_review("R2"))
    server.fail_paths.add("/api/v1/yuunnmy/review/reviews/R1/export")
    driver = FakeDriver()
    report = run_reviews(api_for(server), driver, [Job("R1", version_hint=2), Job("R2")], "0.1.0",
                         ReportWriter(tmp_path))
    assert report.reviews[0].reason == "MyWorld에 연결하지 못함"
    assert [r["result"] for r in server.save_results] == ["FAILED", "SAVED"]
    assert server.save_results[0]["error"] == "MyWorld에 연결하지 못함"


def test_guard_stop_reports_failed_and_stops(server, tmp_path):
    server.add(sample_review("R1"))
    server.add(sample_review("R2"))
    report = run_reviews(api_for(server), FakeDriver("guard"), [Job("R1"), Job("R2")], "0.1.0",
                         ReportWriter(tmp_path))
    assert server.save_results == [{"reviewId": "R1", "draftVersion": 2, "result": "FAILED",
                                     "error": GUARD_STOPPED, "appVersion": "0.1.0"}]
    assert report.notes == ["안전장치로 멈춰 하지 않은 리뷰: 리뷰 R2"]
    assert "멈춘 이유: 발행으로 보이는 대상이라 누르지 않음" in report.path.read_text(encoding="utf-8")


def test_latest_release(server):
    api = api_for(server)
    assert api.latest_release() is None
    server.latest_version = "9.9.9"
    assert api.latest_release() == "9.9.9"
    assert api_for(server, token=None).latest_release() is None
