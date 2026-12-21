"""묶음 사진(imageGroup → 콜라주, imageStrip → 슬라이드)을 네이버 사진 첨부 방식으로 넣는지(T-40bn).

가짜 에디터는 실제 네이버(2026-12-21 확인)처럼 사진을 두 장 이상 고르면 "사진 첨부 방식" 창을 띄운다. 사진은 단색이다.
"""

from __future__ import annotations

import hashlib

import pytest

from autopost import blocks as B
from autopost.config import EditorConfig, default_values
from autopost.flow import Job
from autopost.outline import Outline
from autopost.poster import judge_group
from autopost.report import Attempt
from conftest import needs_chrome
from fake_server import REVIEW, png_bytes, sample_review
from test_browser import editor_types, login_myworld, make_worker  # noqa: F401  (fixture)

COLLAGE = {"type": "imageGroup", "files": ["03_a.png", "04_b.png"]}
SLIDE = {"type": "imageStrip", "files": ["05_c.png", "06_d.png", "07_e.png", "08_f.png"]}


def group_review(review_id: str, groups: list[dict]) -> dict:
    """sample_review에 묶음 블록(과 그 사진)을 마무리 글 앞에 더한다."""
    review = sample_review(review_id)
    names = [f for g in groups for f in B.image_files(g)]
    for n, name in enumerate(names, len(review["photos"]) + 1):
        data = png_bytes((40 * n % 255, 90, 160))
        review["photos"].append({"photoId": f"{review_id}-P{n}", "sortOrder": n, "fileName": name,
                                 "contentType": "image/png", "byteSize": len(data),
                                 "sha256": hashlib.sha256(data).hexdigest(),
                                 "url": f"{REVIEW}/reviews/{review_id}/photos/{review_id}-P{n}", "_bytes": data})
    end = next(i for i, b in enumerate(review["blocks"]) if b["type"] == "divider")
    review["blocks"][end:end] = groups
    return review


def groups_in_editor(worker) -> list[tuple[str, int]]:
    frame = worker.session.naver_page().frame_locator("#mainFrame")
    return [tuple(x) for x in frame.locator(".se-imageGroup").evaluate_all(
        "els => els.map(e => [e.classList.contains('se-l-collage') ? 'collage' : 'slide', e.querySelectorAll('img').length])")]


def test_group_kinds():
    assert B.kind(COLLAGE) == "collage"
    assert B.kind(SLIDE) == "slide"
    assert B.kind({"type": "imageGroup", "files": ["01_a.png"]}) == "image"
    assert B.kind({"type": "imageStrip", "images": [{"file": "01_a.png"}, {"file": "02_b.png"}]}) == "slide"
    config = EditorConfig(default_values())
    assert config.methods_for("collage") == config.methods_for("slide") == ["FILE_CHOOSER", "FILE_INPUT"]
    assert config.componentTypes["collage"] == "se-l-collage"
    assert config.imageLayoutOption.replace("{layout}", "slide") == \
        ".se-popup-image-type .se-image-type-option-slide label"


def outline(*components) -> Outline:
    return Outline.from_raw([{"type": t, "images": n} for t, n in components])


@pytest.mark.parametrize("after,success,inserted,error", [
    (outline(("text", 0), ("collage", 2), ("text", 0)), True, True, None),
    (outline(("text", 0), ("collage", 1)), False, True, "콜라주의 사진이 1장(블록은 2장)"),
    (outline(("text", 0), ("image", 1), ("image", 1)), False, True, "콜라주 컴포넌트가 생기지 않음"),
    (outline(("text", 0)), False, False, "콜라주 컴포넌트가 생기지 않음"),
])
def test_judge_group(after, success, inserted, error):
    attempt = Attempt("FILE_CHOOSER", "사진 버튼")
    judge_group(attempt, "collage", outline(("text", 0)), after, 2)
    assert (attempt.success, attempt.inserted, attempt.error) == (success, inserted, error)


@needs_chrome
def test_collage_and_slide_are_inserted_as_naver_layouts(make_worker, server):  # noqa: F811
    server.add(group_review("R1", [COLLAGE, SLIDE]))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "SAVED", report.render()
    assert groups_in_editor(worker) == [("collage", 2), ("slide", 4)]
    statuses = {b.type: b for b in rr.blocks}
    for name in ("imageGroup", "imageStrip"):
        block = statuses[name]
        assert block.status == "넣음", report.render()
        assert [a.method for a in block.attempts] == ["FILE_CHOOSER"]
        assert block.attempts[0].checks == {"종류": True, "사진 수": True, "위치": True, "업로드": True}
    assert rr.order_kept is True, report.render()
    assert "se-image" in editor_types(worker)


@needs_chrome
@pytest.mark.parametrize("options,groups,reason", [
    ({"imageLayout": "none"}, [COLLAGE], "콜라주를 만들지 못했어요"),
    ({"imageLayout": "noSlide"}, [SLIDE], "슬라이드를 만들지 못했어요"),
    ({"groupDrop": 1}, [COLLAGE], "콜라주를 만들지 못했어요"),
])
def test_group_failure_stops_review_without_single_photo_fallback(make_worker, server, options, groups,  # noqa: F811
                                                                  reason):
    """콜라주·슬라이드를 만들지 못하면 낱장으로 바꿔 넣거나 다른 방법으로 다시 넣지 않고 그 리뷰를 멈춘다(임시저장 안 함)."""
    server.editor_options = options
    server.add(group_review("R1", groups))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "FAILED" and rr.reason == reason, report.render()
    assert server.saved == 0 and server.published == 0
    assert server.save_results[0]["result"] == "FAILED" and server.save_results[0]["error"] == reason
    failed = next(i for i, b in enumerate(rr.blocks) if b.type in ("imageGroup", "imageStrip"))
    attempts = rr.blocks[failed].attempts
    # 사진이 (낱장으로라도) 들어갔으면 다음 방법으로 다시 넣지 않는다. 선택지가 없어 창을 닫았으면 파일 입력으로 한 번 더 해 본다.
    assert [a.method for a in attempts] == (["FILE_CHOOSER", "FILE_INPUT"] if options.get("imageLayout") == "noSlide"
                                            else ["FILE_CHOOSER"]), report.render()
    assert not any(a.success for a in attempts)
    assert rr.blocks[failed].status == "멈춤" and rr.blocks[failed].stopped == reason, report.render()
    name = B.GROUP_NAMES[B.kind(groups[0])]
    assert all(b.skipped == f"{name}를 못 만들어 멈춤" for b in rr.blocks[failed + 1:]), report.render()
    assert all(b.status == "멈춤" for b in rr.blocks[failed:]), report.render()
    text = report.path.read_text(encoding="utf-8")
    assert "확인 안 됨" not in text and "멈춘 블록: " in text and "결과: FAILED" in text, text
    types = editor_types(worker)
    assert "se-horizontalLine" not in types and "se-placesMap" not in types
    if options.get("imageLayout") == "none":
        assert types.count("se-image") == 2 + len(groups[0]["files"])
    else:
        assert types.count("se-image") == 2


def names(n: int, prefix: str = "p") -> list[str]:
    return [f"{i:02d}_{prefix}.png" for i in range(1, n + 1)]


# 서버 배치 계획(T-40cn plan_split_test.go)의 표와 같다.
@pytest.mark.parametrize("k,n,expected", [
    ("slide", 10, [("slide", 10)]),
    ("slide", 11, [("slide", 10), ("image", 1)]),
    ("slide", 12, [("slide", 10), ("collage", 2)]),
    ("slide", 13, [("slide", 10), ("collage", 3)]),
    ("slide", 14, [("slide", 10), ("slide", 4)]),
    ("slide", 21, [("slide", 10), ("slide", 10), ("image", 1)]),
    ("slide", 40, [("slide", 10)] * 4),
    ("collage", 11, [("slide", 10), ("image", 1)]),
    ("collage", 3, [("collage", 3)]),
    ("slide", 2, [("slide", 2)]),
])
def test_group_chunks_split_by_ten_in_order(k, n, expected):
    files = names(n)
    chunks = B.group_chunks(k, files, 10)
    assert [(ck, len(fs)) for ck, fs in chunks] == expected
    assert [f for _, fs in chunks for f in fs] == files


def big_group_review(review_id: str) -> dict:
    return group_review(review_id, [{"type": "imageStrip", "files": names(14, "strip")},
                                    {"type": "imageGroup", "files": names(11, "grid")}])


@needs_chrome
def test_groups_over_ten_photos_go_in_as_chunks_without_timeout(make_worker, server):  # noqa: F811
    """네이버처럼 10장 넘게 고르면 콜라주·슬라이드가 꺼지는 에디터에서도, 14장 슬라이드는 슬라이드 10 + 4,
    11장 묶음은 슬라이드 10 + 낱장 하나로(서버 배치 계획과 같은 규칙) 나눠 순서대로 넣고 임시저장한다."""
    server.editor_options = {"groupLimit": 10}
    server.add(big_group_review("R1"))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "SAVED", report.render()
    assert rr.order_kept is True, report.render()
    assert groups_in_editor(worker) == [("slide", 10), ("slide", 4), ("slide", 10)]
    page = worker.session.naver_page().frame_locator("#mainFrame")
    assert page.locator("body").evaluate("() => window.groupChunks") == [["slide", 10], ["slide", 4], ["slide", 10]]
    strip = next(b for b in rr.blocks if b.type == "imageStrip")
    assert strip.status == "넣음" and all(a.millis < 10_000 for a in strip.attempts), report.render()
    assert "(1/2묶음 10장)" in strip.attempts[0].label and "(2/2묶음 4장)" in strip.attempts[-1].label


@needs_chrome
def test_disabled_layout_option_fails_fast_with_clear_reason(make_worker, server):  # noqa: F811
    """나누는 장수(imageGroupMax)가 에디터 한도보다 크면 꺼진 선택지를 10초 기다리지 않고 바로 분명한 이유로 멈춘다."""
    server.editor_options = {"groupLimit": 10}
    server.add(group_review("R1", [{"type": "imageStrip", "files": names(14, "strip")}]))
    worker = make_worker(imageGroupMax=20)
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "FAILED" and rr.reason == "슬라이드를 만들지 못했어요", report.render()
    assert server.saved == 0
    strip = next(b for b in rr.blocks if b.type == "imageStrip")
    assert strip.status == "멈춤"
    first = strip.attempts[0]
    assert "꺼져 있습니다" in (first.error or "") and first.millis < 8_000, report.render()
    assert groups_in_editor(worker) == []
