"""설치된 Chrome(창 없이)으로 가짜 MyWorld·가짜 에디터에 붙여 보는 테스트. 실제 네이버·운영 MyWorld에 접속하지 않는다."""

from __future__ import annotations

import pytest

from autopost import guard
from autopost.editor import EditorPage, PinInsert
from autopost.flow import GUARD_STOPPED, Job, Progress
from autopost.paths import AppPaths
from autopost.guard import PublishRefused
from autopost.poster import PLACE_AS_NAME, PLACE_AS_PIN, PLACE_AS_TEXT, PLACE_TWICE, PLACE_WINDOW_OPEN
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

    def make(blog_id: str | None = None, diagnose: bool = False, **config) -> Worker:
        paths = AppPaths.from_environment()
        options = Options(base_url=server.base, api_url=server.base, profile_dir=paths.profile_dir,
                          reports_dir=paths.reports_dir, editor_config=editor_config_file(**config),
                          headless=True, diagnose=diagnose)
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
    assert statuses["place"] == "넣음", report.render()
    assert [b.status for b in rr.blocks if b.type == "image"] == ["넣음", "넣음"]
    types = editor_types(worker)
    assert types.count("se-image") == 2
    assert "se-sectionTitle" in types and "se-quotation" in types and "se-horizontalLine" in types
    assert types[-1] == "se-placesMap"
    heading = [b for b in rr.blocks if b.type == "heading"][0]
    assert [a.method for a in heading.attempts] == ["TOOLBAR"] and heading.attempts[0].success, report.render()
    assert worker.progress.blocks[-1] == (len(rr.blocks), len(rr.blocks))
    text = report.path.read_text(encoding="utf-8")
    assert "지어낸 사진" not in text and "지어낸 골목 국숫집" not in text and "test-token" not in text


def place_texts(worker) -> list[str]:
    frame = worker.session.naver_page().frame_locator("#mainFrame")
    return frame.locator(".se-placesMap").evaluate_all("els => els.map(e => e.innerText.trim())")


def place_as_text(worker) -> list[dict]:
    """본문 끝 글 문단 하나의 줄·굵은 글자·정렬·링크 수."""
    frame = worker.session.naver_page().frame_locator("#mainFrame")
    return frame.locator(".se-component:not(.se-documentTitle) .se-text-paragraph").evaluate_all(
        "ps => ps.filter(p => p.innerText.trim()).slice(-1).map(p => ({"
        "lines: p.innerText.split('\\n').map(s => s.trim()).filter(Boolean),"
        "bold: [...p.querySelectorAll('b, strong')].map(b => b.textContent).join(''),"
        "align: getComputedStyle(p).textAlign, links: p.querySelectorAll('a').length}))")


def assert_place_went_in_as_text(worker, server, report, name: str, address: str):
    rr = report.reviews[0]
    place = [b for b in rr.blocks if b.type == "place"][0]
    assert rr.result == "SAVED" and rr.order_kept, report.render()
    assert place.status == "넣음" and place.skipped is None, report.render()
    assert rr.shown_reason() == PLACE_AS_TEXT and not rr.warnings
    assert place_as_text(worker) == [{"lines": [name, address], "bold": name, "align": "center", "links": 0}]
    assert "se-placesMap" not in editor_types(worker)
    popup = worker.session.naver_page().frame_locator("#mainFrame").locator(".se-place-popup")
    assert popup.count() == 0
    assert server.saved == 1 and server.published == 0
    assert server.save_results[0]["result"] == "SAVED" and "error" not in server.save_results[0]
    text = report.path.read_text(encoding="utf-8")
    assert f"알림: {PLACE_AS_TEXT}" in text and address not in text
    return place


def test_place_without_any_result_goes_in_as_text(make_worker, server):
    server.add(sample_review("R1", place_name="세상에 없는 가게"))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    place = assert_place_went_in_as_text(worker, server, report, "세상에 없는 가게", "어딘가시 지어낸로 1")
    assert place.detail == "장소 검색에서 이름·주소가 맞는 결과가 없음 (이름: 결과 0개 / 이름+주소: 결과 0개)"


@pytest.mark.parametrize("extra", [{"link": "", "mapx": "", "mapy": ""}, {"link": None, "mapx": None, "mapy": None}])
def test_places_without_coordinates_do_not_stop_and_text_after_them_goes_in(make_worker, server, extra):
    """좌표와 링크가 빈 장소가 가운데 있어도 지도 있는 장소는 지도로, 없는 장소는 글로 들어가고 뒤 블록이 이어진다."""
    review = sample_review("R1")
    review["blocks"] = [
        {"type": "text", "html": "<p>앞 글입니다.</p>"},
        {"type": "place", "name": "지어낸 골목 국숫집", "address": "어딘가시 지어낸로 1", **extra},
        {"type": "place", "name": "세상에 없는 가게", "address": "어딘가시 지어낸로 9, 2층", **extra},
        {"type": "place", "name": "주소 없는 가게", "address": extra["link"], **extra},
        {"type": "text", "html": "<p>뒤 글입니다.</p>"},
    ]
    server.add(review)
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "SAVED" and rr.order_kept, report.render()
    assert [b.status for b in rr.blocks] == ["넣음"] * 5, report.render()
    assert rr.notices == [PLACE_AS_TEXT, PLACE_AS_NAME]
    assert place_texts(worker) == ["지어낸 골목 국숫집"]
    assert [line for line in editor_lines(worker) if line != "지어낸 골목 국숫집"] == [
        "앞 글입니다.", "세상에 없는 가게", "어딘가시 지어낸로 9, 2층", "주소 없는 가게", "뒤 글입니다."]


def test_place_window_that_never_opens_goes_in_as_text(make_worker, server):
    """장소 버튼을 못 찾아도 이름과 주소는 글로 남는다."""
    server.add(sample_review("R1"))
    worker = make_worker(placeSearchInput="input.not-there", placeTimeoutMs=1000)
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    place = [b for b in report.reviews[0].blocks if b.type == "place"][0]
    assert place.detail == "장소 검색을 끝내지 못함", report.render()
    assert worker.session.naver_page().frame_locator("#mainFrame").locator(".se-place-popup").count() == 0
    assert place_as_text(worker)[0]["lines"] == ["지어낸 골목 국숫집", "어딘가시 지어낸로 1"]


def test_place_found_by_name_without_brackets_when_first_stage_shows_neighbours(make_worker, server):
    server.add(sample_review("R1", place_name="지어낸 역 (고속철도)", place_address="어딘가시 지어낸로 405"))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    place = [b for b in rr.blocks if b.type == "place"][0]
    assert place.status == "넣음", report.render()
    assert place_texts(worker) == ["지어낸 역 (고속철도)"]


def test_place_with_same_name_but_other_address_goes_in_as_text(make_worker, server):
    server.add(sample_review("R1", place_name="지어낸 국숫집 2호점", place_address="어딘가시 지어낸로 1"))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    place = assert_place_went_in_as_text(worker, server, report, "지어낸 국숫집 2호점", "어딘가시 지어낸로 1")
    assert place.detail == ("장소 검색에서 이름·주소가 맞는 결과가 없음 "
                             "(이름: 결과 1개, 첫 결과 '지어낸 국숫집 2호점' / 이름+주소: 결과 1개, 첫 결과 '지어낸 국숫집 2호점')"
                             " 가장 가까운 후보: '지어낸 국숫집 2호점'(이름 같음, 주소 도로명 다름)")


def test_place_reads_results_when_window_reuses_items(make_worker, server):
    """실제 장소 창처럼 추천 목록 항목의 글자만 바꿔 결과를 보여도(새 요소 없음) 바뀐 목록을 바로 읽는다.
    0.1.12 첫 실제 시험에서는 새 요소만 봐서 절반까지 기다렸다가 다시 검색했다."""
    server.editor_options = {"placeReuse": True}
    server.add(sample_review("R1"))
    worker = make_worker(diagnose=True)
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    place = [b for b in report.reviews[0].blocks if b.type == "place"][0]
    assert place.status == "넣음", report.render()
    assert place_texts(worker) == ["지어낸 골목 국숫집"]
    lines = [d for a in place.attempts for d in a.diagnosis if d.startswith("검색 단계 ")]
    assert lines and "다시 검색함" not in lines[0] and "검색어와 관련" in lines[0], lines


@pytest.mark.parametrize("stale", ["late", "once"])
def test_place_waits_past_unrelated_list_and_searches_again(make_worker, server, stale):
    """0.1.9·0.1.10 실제 리뷰처럼 장소 창이 검색어와 무관한 목록(늘 같은 6곳)을 먼저 그려도, 그 목록을 결과로 읽지 않고
    진짜 결과를 기다리거나(late) 다시 검색해(once) 맞는 가게를 넣는다. 진단 모드면 단계마다 검색 칸 값·관련 여부·
    후보 형태를 남긴다(가게 이름·주소 원문은 남기지 않음)."""
    server.editor_options = {"placeStale": stale}
    server.add(sample_review("R1"))
    worker = make_worker(diagnose=True)
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    place = [b for b in rr.blocks if b.type == "place"][0]
    assert place.status == "넣음", report.render()
    assert place_texts(worker) == ["지어낸 골목 국숫집"]
    lines = [d for a in place.attempts for d in a.diagnosis if d.startswith("검색 단계 ")]
    assert lines and lines[0].startswith("검색 단계 이름: 결과 1개, ") and "ms, 검색 칸 값 맞음, 검색어와 관련" in lines[0], lines
    assert ("다시 검색함" in lines[0]) == (stale == "once"), lines
    assert "| 후보 1. 이름 같음, 주소 도로명 번호까지 같음" in lines[0], lines
    assert "무관한" not in report.render()


def test_place_picked_among_visible_results_when_old_results_stay_hidden(make_worker, server):
    """옛 검색 결과를 지우지 않고 숨기는 장소 창에서도 보이는 결과의 번호로 골라 넣는다(#244 NOTES 1)."""
    server.editor_options = {"placeKeepOld": True}
    server.add(sample_review("R1", place_name="지어낸 역 (고속철도)", place_address="어딘가시 지어낸로 405"))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    place = [b for b in report.reviews[0].blocks if b.type == "place"][0]
    assert place.status == "넣음", report.render()
    assert place_texts(worker) == ["지어낸 역 (고속철도)"]


def test_place_add_failure_reports_stage_counts_and_closes_window(make_worker, server, monkeypatch):
    """맞는 결과를 넣지 못하면(추가 버튼 시간 초과 등) 단계별 결과 수를 남기고 장소 창을 닫는다."""
    from playwright.sync_api import Error as PlaywrightError

    def broken_add(self, frame, index):
        raise PlaywrightError("Timeout 10000ms exceeded.")

    monkeypatch.setattr(EditorPage, "_add_place", broken_add)
    server.add(sample_review("R1", place_name="지어낸 역 (고속철도)", place_address="어딘가시 지어낸로 405"))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    place = assert_place_went_in_as_text(worker, server, report, "지어낸 역 (고속철도)", "어딘가시 지어낸로 405")
    assert place.detail == ("장소 검색 결과를 넣지 못함 (이름: 결과 1개, 첫 결과 '지어낸 역 앞 분식' / "
                             "괄호 뺀 이름: 결과 2개, 첫 결과 '지어낸 역 (고속철도)')"), report.render()


@pytest.mark.parametrize("block_address,inserted", [
    ("어딘가시 지어낸구 지어낸로 7", True),
    ("어딘가시 또다른구 지어낸로 7", False),
])
def test_place_with_jibun_only_results_matches_district(make_worker, server, block_address, inserted):
    """결과에 지번만 보이고 블록 주소가 도로명이면 이름이 같고 시·도·시·군·구가 같은 결과를 고른다(#244 NOTES 2)."""
    server.add(sample_review("R1", place_name="지어낸 지번 식당", place_address=block_address))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    place = [b for b in report.reviews[0].blocks if b.type == "place"][0]
    if inserted:
        assert place.status == "넣음", report.render()
        assert place_texts(worker) == ["지어낸 지번 식당"]
    else:
        assert_place_went_in_as_text(worker, server, report, "지어낸 지번 식당", block_address)


def place_review(*places: dict) -> dict:
    """앞 글, 장소들, 뒤 글만 있는 리뷰."""
    review = sample_review("R1")
    review["blocks"] = [{"type": "text", "html": "<p>앞 글입니다.</p>"}, *({"type": "place", **p} for p in places),
                        {"type": "text", "html": "<p>뒤 글입니다.</p>"}]
    return review


LISTED = {"name": "지어낸 골목 국숫집", "address": "어딘가시 지어낸로 1"}


def run_review(make_worker, server, review: dict, **config):
    server.add(review)
    worker = make_worker(**config)
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    assert report.reviews[0].result == "SAVED", report.render()
    return worker, report


def body_lines(worker) -> list[str]:
    """지도 안 글을 뺀 본문 줄."""
    frame = worker.session.naver_page().frame_locator("#mainFrame")
    return frame.locator(".se-component:not(.se-documentTitle):not(.se-placesMap) .se-text-paragraph").evaluate_all(
        "ps => ps.flatMap(p => p.innerText.split('\\n')).map(s => s.trim()).filter(Boolean)")


@pytest.mark.parametrize("floor", ["", ", " + "지어낸 상가 안쪽 " * 20 + "2층"])
def test_map_that_comes_after_text_replaces_that_text(make_worker, server, floor):
    """지도가 기다리는 시간보다 늦게 나타나면 대신 넣은 이름과 주소만 지운다. 줄이 접히는 긴 주소도 다 지운다."""
    server.editor_options = {"placeDrawAfterPastes": 1}
    place = {**LISTED, "address": LISTED["address"] + floor}
    worker, report = run_review(make_worker, server, place_review(place), placeTimeoutMs=1000)
    rr = report.reviews[0]
    assert place_texts(worker) == [LISTED["name"]]
    assert body_lines(worker) == ["앞 글입니다.", "뒤 글입니다."]
    assert rr.order_kept and rr.shown_reason() is None, report.render()


@pytest.mark.parametrize("pastes,removable", [(1, False), (2, True)])
def test_map_and_text_that_both_stay_are_shown_as_a_warning(make_worker, server, monkeypatch, pastes, removable):
    """대신 넣은 글을 지우지 못했거나, 지도가 그 확인보다도 늦게(뒤 글 다음) 나타나면 사람에게 알린다."""
    if not removable:
        monkeypatch.setattr(EditorPage, "remove_lines", lambda self, lines: False)
    server.editor_options = {"placeDrawAfterPastes": pastes}
    worker, report = run_review(make_worker, server, place_review(LISTED), placeTimeoutMs=1000)
    rr = report.reviews[0]
    assert place_texts(worker) == [LISTED["name"]]
    assert body_lines(worker) == ["앞 글입니다.", LISTED["name"], LISTED["address"], "뒤 글입니다."]
    assert rr.warnings == [PLACE_TWICE], report.render()


UNLISTED = {"name": "세상에 없는 가게", "address": "어딘가시 지어낸로 9, 2층"}


def test_place_window_that_never_closes_is_shown_as_a_warning(make_worker, server):
    server.editor_options = {"placeStuck": True}
    worker, report = run_review(make_worker, server, place_review(UNLISTED))
    rr = report.reviews[0]
    assert body_lines(worker) == ["앞 글입니다.", UNLISTED["name"], UNLISTED["address"], "뒤 글입니다."]
    assert rr.warnings == [PLACE_WINDOW_OPEN] and rr.notices == [PLACE_AS_TEXT], report.render()


PINNED = {"name": "지어낸 골목 끝 <국수> & 집", "address": "어딘가시 지어낸로 9, 2층", "mapx": "126.9783882", "mapy": "37.5666103"}


def maps(worker) -> list[tuple[str, float | None, float | None]]:
    """본문 지도마다 이름과 핀 좌표(검색으로 넣은 지도는 None)."""
    frame = worker.session.naver_page().frame_locator("#mainFrame")
    found = frame.locator(".se-placesMap").evaluate_all(
        "els => els.map(e => [e.innerText.trim(), e.dataset.lng, e.dataset.lat])")
    return [(name, lng and round(float(lng), 5), lat and round(float(lat), 5)) for name, lng, lat in found]


def alignments(worker) -> list[str]:
    """지도 안 글을 뺀 본문 문단마다 정렬."""
    frame = worker.session.naver_page().frame_locator("#mainFrame")
    return frame.locator(".se-component:not(.se-documentTitle):not(.se-placesMap) .se-text-paragraph").evaluate_all(
        "ps => ps.filter(p => p.innerText.trim()).map(p => getComputedStyle(p).textAlign)")


def methods_of(report, name_index: int = 0) -> list[str]:
    places = [b for b in report.reviews[0].blocks if b.type == "place"]
    return [a.method for a in places[name_index].attempts]


@pytest.mark.parametrize("coordinates", [{}, {"mapx": "1269783882", "mapy": "375666103"}])
def test_unlisted_place_with_coordinates_goes_in_as_a_pin(make_worker, server, coordinates):
    """이름 검색에 없고 좌표가 있으면 핀으로 넣고, 지도 바로 아래에 주소를 가운데 정렬 한 줄로 둔다."""
    worker, report = run_review(make_worker, server, place_review({**PINNED, **coordinates}))
    rr = report.reviews[0]
    assert maps(worker) == [(PINNED["name"], 126.97839, 37.56661)], report.render()
    assert body_lines(worker) == ["앞 글입니다.", PINNED["address"], "뒤 글입니다."]
    assert editor_types(worker) == ["se-text", "se-placesMap", "se-text"]
    assert [a == "center" for a in alignments(worker)] == [False, True, False]
    assert rr.order_kept and rr.shown_reason() == PLACE_AS_PIN and not rr.warnings, report.render()
    assert server.published == 0
    text = report.path.read_text(encoding="utf-8")
    assert PINNED["address"] not in text and "126.97" not in text and "37.56" not in text


def test_pin_without_address_has_no_line_below(make_worker, server):
    worker, report = run_review(make_worker, server, place_review({**PINNED, "address": ""}))
    assert [m[0] for m in maps(worker)] == [PINNED["name"]]
    assert body_lines(worker) == ["앞 글입니다.", "뒤 글입니다."]
    assert report.reviews[0].shown_reason() == PLACE_AS_PIN


@pytest.mark.parametrize("options,step", [
    ({"pinShiftM": 25}, "'핀 자리 확인'에서 멈춤: 핀이 20m 넘게 어긋남"),
    ({"pinLookup": False}, "'핀 자리 확인'에서 멈춤: 주소 조회를 보지 못함"),
    ({"pinAdd": False}, "'추가'에서 멈춤: 추가한 뒤 확인 버튼이 켜지지 않음"),
    ({"pinNameMax": 5}, "'이름 넣기'에서 멈춤: 이름 칸의 값이 다름"),
])
def test_pin_that_cannot_be_confirmed_goes_in_as_text(make_worker, server, options, step):
    server.editor_options = options
    worker, report = run_review(make_worker, server, place_review(PINNED), pinTimeoutMs=5000)
    rr = report.reviews[0]
    assert maps(worker) == [] and step in report.render(), report.render()
    assert body_lines(worker) == ["앞 글입니다.", PINNED["name"], PINNED["address"], "뒤 글입니다."]
    assert rr.order_kept and rr.shown_reason() == PLACE_AS_TEXT and not rr.warnings
    popup = worker.session.naver_page().frame_locator("#mainFrame").locator(".se-place-popup")
    assert popup.count() == 0


def test_pin_is_not_tried_again_when_the_map_object_is_missing(make_worker, server):
    server.editor_options = {"pinMap": False}
    other = {**PINNED, "name": "세상에 없는 둘째 가게"}
    worker, report = run_review(make_worker, server, place_review(PINNED, other))
    assert maps(worker) == [] and "'지도 객체 찾기'에서 멈춤" in report.render()
    assert "PLACE_PIN" in methods_of(report, 0) and "PLACE_PIN" not in methods_of(report, 1)
    assert body_lines(worker) == ["앞 글입니다.", PINNED["name"], PINNED["address"], other["name"], other["address"], "뒤 글입니다."]


@pytest.mark.parametrize("raises", [True, False])
def test_error_after_the_pin_is_in_adds_only_the_address(make_worker, server, monkeypatch, raises):
    from playwright.sync_api import Error as PlaywrightError

    real = EditorPage.insert_pin

    def pin_then_fail(self, *args):
        assert real(self, *args).step is None
        if raises:
            raise PlaywrightError("Target closed")
        return PinInsert("확인", "Locator.click: Timeout 10000ms exceeded.")

    monkeypatch.setattr(EditorPage, "insert_pin", pin_then_fail)
    worker, report = run_review(make_worker, server, place_review(PINNED))
    assert [m[0] for m in maps(worker)] == [PINNED["name"]]
    assert body_lines(worker) == ["앞 글입니다.", PINNED["address"], "뒤 글입니다."]
    assert report.reviews[0].order_kept and report.reviews[0].shown_reason() == PLACE_AS_PIN, report.render()


def test_late_pin_map_keeps_the_address_line_below_it(make_worker, server):
    server.editor_options = {"placeDrawAfterPastes": 1}
    worker, report = run_review(make_worker, server, place_review(PINNED), placeTimeoutMs=1500)
    rr = report.reviews[0]
    assert [m[0] for m in maps(worker)] == [PINNED["name"]]
    assert body_lines(worker) == ["앞 글입니다.", PINNED["address"], "뒤 글입니다."]
    assert editor_types(worker) == ["se-text", "se-placesMap", "se-text"]
    assert rr.order_kept and rr.shown_reason() == PLACE_AS_PIN, report.render()


def text_of(place: dict) -> list[str]:
    return [place["name"], place["address"]]


THIRD = {"name": "세상에 없는 셋째 가게", "address": "어딘가시 지어낸로 11"}


@pytest.mark.parametrize("pastes", [1, 2, 3])
@pytest.mark.parametrize("first", [LISTED, PINNED], ids=["listed", "pinned"])
@pytest.mark.parametrize("rest", [[UNLISTED], [UNLISTED, THIRD]], ids=["two", "three"])
def test_late_map_never_removes_text_of_the_next_place(make_worker, server, pastes, first, rest):
    """앞 장소의 지도가 다음 장소를 넣는 도중에 나타나도 다음 장소의 이름과 주소는 남는다. 앞 장소의 글도 남으면 알린다."""
    server.editor_options = {"placeDrawAfterPastes": pastes}
    worker, report = run_review(make_worker, server, place_review(first, *rest), placeTimeoutMs=1000)
    rr = report.reviews[0]
    kept = text_of(first) if pastes > 1 else [first["address"]] if first is PINNED else []
    assert body_lines(worker) == ["앞 글입니다.", *kept, *(t for p in rest for t in text_of(p)), "뒤 글입니다."], report.render()
    assert [m[0] for m in maps(worker)] == [first["name"]]
    assert rr.warnings == ([PLACE_TWICE] if pastes > 1 else []), report.render()


def test_late_map_is_not_taken_for_the_map_of_the_next_listed_place(make_worker, server):
    """둘 다 검색되고 둘 다 늦다. 둘째의 글을 넣을 때 나타난 것은 첫째 지도라 둘째의 글을 지우지 않는다."""
    second = {"name": "지어낸 국숫집 2호점", "address": "어딘가시 지어낸로 2"}
    server.editor_options = {"placeDrawAfterPastes": 2}
    worker, report = run_review(make_worker, server, place_review(LISTED, second), placeTimeoutMs=1000)
    assert body_lines(worker) == ["앞 글입니다.", *text_of(LISTED), *text_of(second), "뒤 글입니다."], report.render()
    assert [m[0] for m in maps(worker)] == [LISTED["name"], second["name"]]
    assert report.reviews[0].warnings == [PLACE_TWICE], report.render()


def test_late_map_with_the_same_name_as_the_next_place_keeps_both_texts(make_worker, server):
    """이름이 같은 두 장소 가운데 어느 것의 지도인지 모르면 글을 지우지 않고 알린다."""
    server.editor_options = {"placeDrawAfterPastes": 2}
    worker, report = run_review(make_worker, server, place_review(LISTED, LISTED), placeTimeoutMs=1000)
    assert body_lines(worker) == ["앞 글입니다.", *text_of(LISTED), *text_of(LISTED), "뒤 글입니다."], report.render()
    assert report.reviews[0].warnings == [PLACE_TWICE], report.render()


def test_several_places_mix_listed_pinned_and_text(make_worker, server):
    """vlog처럼 장소가 여럿이면 저마다 맞는 방법으로 차례대로 들어간다. 이름 검색에서 찾으면 좌표가 있어도 핀을 쓰지 않는다."""
    second = {**PINNED, "name": "세상에 없는 둘째 가게", "address": "어딘가시 지어낸로 10", "mapx": "129.0750223", "mapy": "35.1798159"}
    listed = {**LISTED, "mapx": "126.9783882", "mapy": "37.5666103"}
    worker, report = run_review(make_worker, server, place_review(PINNED, listed, UNLISTED, second))
    rr = report.reviews[0]
    assert maps(worker) == [(PINNED["name"], 126.97839, 37.56661), (LISTED["name"], None, None),
                            (second["name"], 129.07502, 35.17982)], report.render()
    assert body_lines(worker) == ["앞 글입니다.", PINNED["address"], UNLISTED["name"], UNLISTED["address"],
                                  second["address"], "뒤 글입니다."]
    assert methods_of(report, 1) == ["PLACE_SEARCH"] and "PLACE_PIN" not in methods_of(report, 2)
    assert rr.order_kept and rr.notices == [PLACE_AS_PIN, PLACE_AS_TEXT] and not rr.warnings


def test_error_after_the_map_is_in_does_not_add_text(make_worker, server, monkeypatch):
    """지도가 들어간 뒤 오류가 나면 글을 넣지 않는다(_place_arrived)."""
    from playwright.sync_api import Error as PlaywrightError

    real = EditorPage.insert_place

    def insert_then_fail(self, *args):
        real(self, *args)
        raise PlaywrightError("Target closed")

    monkeypatch.setattr(EditorPage, "insert_place", insert_then_fail)
    pasted = []
    paste = EditorPage.clipboard_paste
    monkeypatch.setattr(EditorPage, "clipboard_paste", lambda self, html, text: (pasted.append(text), paste(self, html, text)))
    worker, report = run_review(make_worker, server, place_review(LISTED))
    assert place_texts(worker) == [LISTED["name"]]
    assert pasted == ["앞 글입니다.", "뒤 글입니다."]
    assert report.reviews[0].shown_reason() is None, report.render()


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
    """없는 인용구 버튼은 actionTimeoutMs가 다 지나야 실패하고, 그 뒤 다음 방법으로 넣는다.

    actionTimeoutMs는 줄이지 않는다. 이 값은 그 창의 모든 동작에 걸려서(EditorPage.open의 set_default_timeout),
    줄이면 성공해야 하는 동작도 가끔 걸린다: 글쓰기 창을 연 직후 첫 클릭(팝업 닫기)은 이 PC에서 0.4~3.5초 걸렸고,
    1500ms일 때 50번에 2~8번 그 클릭이 시간 초과해 블록을 하나도 넣지 못했다(T-40di).
    """
    worker = make_worker(quoteButton="button.not-there")
    report = worker.run_test()
    rr = report.reviews[0]
    quotes = [b for b in rr.blocks if b.type == "quote"]
    assert quotes, report.render()
    quote = quotes[0]
    assert [a.method for a in quote.attempts] == ["TOOLBAR", "CLIPBOARD_PASTE"], report.render()
    assert quote.attempts[0].error and not quote.attempts[0].inserted, report.render()
    assert quote.status == "넣음", report.render()
    assert rr.result == "SAVED", report.render()


@pytest.mark.parametrize("origin", ["same", "cross"])
def test_enter_refused_when_focus_is_on_publish_button_in_other_iframe(make_worker, server, origin):
    """포커스가 에디터 바깥 세 번째 iframe의 발행 버튼에 있으면 Enter를 보내지 않는다.

    same: 메인 프레임의 activeElement(iframe)에서 안으로 내려가 걸린다.
    cross: 다른 출처라 내려갈 수 없어도 모든 프레임을 따로 보므로 걸린다.
    """
    worker = make_worker()
    page = worker.session.naver_page()
    editor = EditorPage.open(page, worker.config, server.base + "/naver/write")
    src = server.base + "/naver/layer"
    if origin == "cross":
        src = src.replace("127.0.0.1", "localhost")
    page.main_frame.evaluate(
        "src => new Promise(done => { const f = document.createElement('iframe'); f.id = 'layer';"
        " f.onload = () => done(); f.src = src; document.body.appendChild(f); })", src)
    layer = next(f for f in page.frames if f.url.endswith("/naver/layer"))
    page.bring_to_front()
    for _ in range(20):
        layer.locator("#layerPublish").focus()
        if layer.evaluate("() => document.activeElement.id") == "layerPublish":
            break
        page.wait_for_timeout(100)
    assert layer.evaluate("() => document.activeElement.id") == "layerPublish"
    assert page.main_frame.evaluate("() => document.activeElement.id") == "layer"
    with pytest.raises(PublishRefused):
        guard.press(page, editor.focus_frames(), "Enter")
    page.wait_for_timeout(300)
    assert server.published == 0


def editor_lines(worker: Worker) -> list[str]:
    frame = worker.session.naver_page().frame_locator("#mainFrame")
    return frame.locator(".se-component:not(.se-documentTitle)").evaluate_all(
        "els => els.flatMap(e => [...e.querySelectorAll('.se-text-paragraph')])"
        ".flatMap(p => p.innerText.split('\\n')).map(s => s.trim()).filter(Boolean)")


@pytest.mark.parametrize("end_area", [True, False], ids=["end-area", "click-below"])
def test_text_after_photo_when_editor_selects_uploaded_photo(make_worker, server, end_area):
    """네이버처럼 사진을 늦게 올리고 다 올린 뒤 사진을 고른 상태로 두면, 그 뒤 글이 빠지지 않고 순서대로 들어간다."""
    server.editor_options = {"naverLike": True, "uploadDelayMs": 1200, "endArea": end_area}
    server.add(sample_review("R1"))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "SAVED", report.render()
    assert all(b.status == "넣음" for b in rr.blocks if not b.skipped), report.render()
    lines = editor_lines(worker)
    expected = ["업체로부터 무료 식사를 제공받아 작성한 후기입니다.",
                "지어낸 사진 1 이야기입니다.", "둘째 줄입니다.",
                "지어낸 사진 2 이야기입니다.", "둘째 줄입니다.",
                "지어낸 소제목", "지어낸 인용구입니다.", "마무리 글입니다."]
    assert [line for line in lines if line in expected] == expected, report.render()
    types = [t.replace("se-is-selected", "").strip() for t in editor_types(worker)]
    assert types[:5] == ["se-text", "se-image", "se-text", "se-image", "se-text"], types
    text = report.path.read_text(encoding="utf-8")
    assert "커서:" in text and "image 선택됨" in text, text
    assert "지어낸 사진" not in text


def test_text_after_photo_when_caret_svg_covers_empty_paragraph(make_worker, server):
    """실제 네이버처럼 사진 아래 가운데 정렬 빈 문단에 캐럿 SVG가 덮여 있어도, 그 뒤 블록이 순서대로 들어간다.

    0.1.1은 그 문단 한가운데를 누르려다 SVG가 클릭을 가로채 actionTimeoutMs 동안 멈췄다. 지금은 누르지 않으므로
    기다리는 동작이 없다. actionTimeoutMs는 줄이지 않는다(test_next_method_when_first_inserts_nothing 참고).
    """
    server.editor_options = {"caretOverlay": True}
    server.add(sample_review("R1"))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "SAVED", report.render()
    assert all(b.status == "넣음" for b in rr.blocks if not b.skipped), report.render()
    assert "이미 끝 빈 문단" in report.path.read_text(encoding="utf-8")
    types = [t.replace("se-is-selected", "").strip() for t in editor_types(worker)]
    assert types[:5] == ["se-text", "se-image", "se-text", "se-image", "se-text"], types


def test_diagnose_mode_records_editor_state_without_text(make_worker, server):
    """--diagnose면 넣기 방법마다 컴포넌트 종류·선택 상태·글자 수를 남기고 글 내용은 남기지 않는다."""
    server.editor_options = {"naverLike": True, "uploadDelayMs": 600, "endArea": True}
    server.add(sample_review("R1"))
    worker = make_worker(diagnose=True)
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    assert report.reviews[0].result == "SAVED", report.render()
    text = report.path.read_text(encoding="utf-8")
    assert "진단 넣기 전: 컴포넌트 [" in text, text
    assert "진단 기다린 뒤: 컴포넌트 [" in text and "image(img1)*" in text, text
    assert "| 선택 " in text and "| 활성 " in text and "| 업로드 0" in text, text
    assert "지어낸 사진" not in text and "지어낸 골목" not in text
    assert server.base.split("//", 1)[1] not in text


SPONSOR_IMG = "https://sponsor.example.test/traffic.php?code=T40BC-fake&v=1"
SPONSOR_LINK = "https://sponsor.example.test/campaign/fake"
SPONSOR_CODE = (f'<a href="{SPONSOR_LINK}" target="_blank" rel="noopener noreferrer">'
                f'<img src="{SPONSOR_IMG.replace("&", "&amp;")}"></a>')


def test_sponsor_code_goes_on_top_with_image_and_link(make_worker, server):
    """초안 맨 위 sponsorBanner 블록의 code(지어낸 코드)를 클립보드 HTML로 붙이면 맨 위에 링크 걸린 이미지가 그대로 들어간다."""
    server.add(sample_review("R1", sponsor_code=SPONSOR_CODE))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "SAVED", report.render()
    assert rr.blocks[0].type == "sponsorBanner" and rr.blocks[0].status == "넣음"
    assert all(rr.blocks[0].attempts[0].checks.values()), report.render()
    top = worker.session.naver_page().frame_locator("#mainFrame").locator(".se-component:not(.se-documentTitle)").first
    assert top.locator("a").get_attribute("href") == SPONSOR_LINK
    assert top.locator("img").get_attribute("src") == SPONSOR_IMG
    assert editor_types(worker)[:2] == ["se-image", "se-text"]
    text = report.path.read_text(encoding="utf-8")
    assert "sponsor.example.test" not in text and "T40BC" not in text


def test_sponsor_code_pathless_link_saved_when_editor_adds_slash(make_worker, server):
    """경로 없는 협찬 링크에 에디터가 끝 슬래시를 붙여도 SAVED로 끝나고 뒤 블록이 모두 들어간다."""
    server.editor_options = {"linkTrailingSlash": True}
    code = f'<a href="https://sponsor.example.test" target="_blank"><img src="{SPONSOR_IMG.replace("&", "&amp;")}"></a>'
    server.add(sample_review("R1", sponsor_code=code))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "SAVED", report.render()
    assert all(b.status == "넣음" for b in rr.blocks if not b.skipped), report.render()
    top = worker.session.naver_page().frame_locator("#mainFrame").locator(".se-component:not(.se-documentTitle)").first
    assert top.locator("a").get_attribute("href") == "https://sponsor.example.test/"


@pytest.mark.parametrize("pasted", ["drop", "rehost"])
def test_sponsor_code_not_in_stops_review_without_saving(make_worker, server, pasted):
    """에디터가 코드의 이미지를 버리거나 자기 주소로 바꾸면 그 리뷰를 멈추고 나머지를 넣지 않으며 임시저장하지 않는다."""
    server.editor_options = {"pastedImages": pasted}
    server.add(sample_review("R1", sponsor_code=SPONSOR_CODE))
    worker = make_worker(imageTimeoutMs=1500)
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "FAILED" and rr.reason.startswith("협찬 코드가 들어가지 않았어요(1번 블록"), report.render()
    assert server.saved == 0
    assert server.save_results[0]["result"] == "FAILED"
    assert server.save_results[0]["error"].startswith("협찬 코드가 들어가지 않았어요(1번 블록")
    assert all(b.skipped for b in rr.blocks[1:])
    assert all(b.status == "멈춤" for b in rr.blocks), report.render()
    assert "se-text" not in editor_types(worker)


# 굵게 번짐 시나리오(T-40bx): 굵게로 끝나는 블록 + 뒤 블록 셋, 블록 중간 굵게, 굵게 연달아 두 블록, 글자색으로 끝나는 블록.
MARK_BLOCKS = [
    {"type": "text", "html": "<p>보통 문장. <b>끝은 굵게.</b></p>"},
    {"type": "text", "html": "<p>뒤 블록 하나.</p>"},
    {"type": "text", "html": "<p>뒤 블록 둘.</p>"},
    {"type": "text", "html": "<p>뒤 블록 셋.</p>"},
    {"type": "text", "html": "<p>앞은 보통, <b>가운데 굵게</b>, 뒤는 보통.</p>"},
    {"type": "text", "html": "<p><strong>첫 굵게 블록.</strong></p>"},
    {"type": "text", "html": "<p><b>둘째 굵게 블록.</b></p>"},
    {"type": "heading", "text": "굵게 뒤 소제목"},
    {"type": "text", "html": "<p>끝은 <span style=\"color:#d33\">빨간 글자</span></p>"},
    {"type": "text", "html": "<p>빨강 뒤 보통.</p>"},
]


def mark_review(review_id: str) -> dict:
    review = sample_review(review_id)
    review["blocks"] = MARK_BLOCKS
    return review


def paragraph_marks(worker: Worker) -> list[tuple[str, str, bool]]:
    """문단마다 (글, 굵은 글자, 글자색이 있는지)."""
    frame = worker.session.naver_page().frame_locator("#mainFrame")
    return [tuple(r) for r in frame.locator(".se-component:not(.se-documentTitle) .se-text-paragraph").evaluate_all(
        "ps => ps.filter(p => p.innerText.trim()).map(p => {"
        "  const bold = [...p.querySelectorAll('b, strong')].map(b => b.textContent).join('');"
        "  const color = [...p.querySelectorAll('span')].some(s => getComputedStyle(s).color !== getComputedStyle(p).color);"
        "  return [p.innerText.trim(), bold, color]; })")]


def test_bold_and_color_do_not_spread_to_next_blocks(make_worker, server):
    """실제 네이버처럼 붙여 넣은 글 끝의 굵게·글자색이 캐럿에 남아도, 블록마다 끄고 넣어 원본 서식 그대로 들어간다."""
    server.add(mark_review("R1"))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "SAVED", report.render()
    assert all(b.status == "넣음" for b in rr.blocks), report.render()
    assert paragraph_marks(worker) == [
        ("보통 문장. 끝은 굵게.", "끝은 굵게.", False),
        ("뒤 블록 하나.", "", False),
        ("뒤 블록 둘.", "", False),
        ("뒤 블록 셋.", "", False),
        ("앞은 보통, 가운데 굵게, 뒤는 보통.", "가운데 굵게", False),
        ("첫 굵게 블록.", "첫 굵게 블록.", False),
        ("둘째 굵게 블록.", "둘째 굵게 블록.", False),
        ("굵게 뒤 소제목", "", False),
        ("끝은 빨간 글자", "", True),
        ("빨강 뒤 보통.", "", False),
    ]
    text = report.path.read_text(encoding="utf-8")
    assert "서식 끔(bold)" in text and "서식 끔(color)" in text, text
    assert "서식 넘침 없음=X" not in text, text


EMOJI_BOLD = ["🔥", "👨\u200d👩\u200d👧", "🇰🇷", "👍🏽", "❤\ufe0f"]


def test_bold_with_emoji_is_not_a_false_overflow(make_worker, server):
    """이모지(단일·ZWJ 결합·국기·피부색·변형 선택자)가 든 굵게도 JS와 Python이 같은 단위로 세어 거짓 FAILED가 없다."""
    review = sample_review("R1")
    review["blocks"] = [{"type": "text", "html": f"<p>앞 <b>굵게 {e} 끝</b></p>"} for e in EMOJI_BOLD] + [
        {"type": "text", "html": "<p>뒤 보통.</p>"}]
    server.add(review)
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "SAVED", report.render()
    assert "서식 넘침 없음=X" not in report.path.read_text(encoding="utf-8")


def test_spread_bold_is_reported_as_failed_with_block_and_count(make_worker, server):
    """서식을 끄지 못하면(버튼 선택자가 비면) 번진 블록을 블록 번호·넘친 글자 수와 함께 실패로 알린다."""
    server.add(mark_review("R1"))
    worker = make_worker(inlineFormatButtons={}, colorPickers={})
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.saved and server.saved == 1
    assert rr.result == "FAILED", report.render()
    assert rr.reason.startswith("임시저장했지만 서식이 원본보다 넘친 블록 "), rr.reason
    assert "2번 굵게 +6자, 3번 굵게 +5자" in rr.reason and "10번 굵게 +6자·글자색 +6자)" in rr.reason, rr.reason
    assert server.save_results[0]["result"] == "FAILED"
    statuses = {b.index: b.status for b in rr.blocks}
    assert statuses[1] == "넣음" and statuses[2] == "넣음(확인 안 됨)", report.render()
    assert "서식 넘침 없음=X" in report.path.read_text(encoding="utf-8")
