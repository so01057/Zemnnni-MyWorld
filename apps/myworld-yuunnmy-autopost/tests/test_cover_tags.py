"""대표사진 지정과 해시태그(0.1.13, T-40dc).

export draft.coverFile(photos[].fileName과 같은 이름)이 있으면 블록을 다 넣은 뒤 그 사진의 대표 버튼을 누른다. 못 하면
임시저장은 하고 SAVED로 알리되 화면·보고서에 알린다. 초안 끝 `#태그` 문단은 에디터가 해시태그로 읽었는지 보고, 아니면
그 문단만 키 입력으로 다시 친다. 가짜 에디터는 실제 네이버(2026-12-23 확인)의 대표 버튼·슬라이드·getTags를 흉내 낸다.
"""

from __future__ import annotations

import pytest

from autopost import blocks as B
from autopost.editor import EditorPage
from autopost.flow import Job
from autopost.poster import COVER_FAILED, TAGS_TEXT_CHANGED
from autopost.report import ReviewReport, RunReport
from autopost.testdraft import sample_draft
from autopost.version import VERSION
from conftest import needs_chrome
from fake_server import sample_review
from test_browser import editor_lines, login_myworld, make_worker  # noqa: F401  (fixture)
from test_groups import COLLAGE, SLIDE, group_review

TAG_HTML = "<p style=\"text-align:center\">#지어낸국수 #가상구맛집</p>"


def with_cover(review: dict, cover: str | None, tags: list[str] | None = None) -> dict:
    review["draftExtra"] = {"coverFile": cover, "coverZipFile": cover, "tags": tags or []}
    if tags:
        review["blocks"].append({"type": "text", "html": "<p style=\"text-align:center\">"
                                 + " ".join("#" + t for t in tags) + "</p>"})
    return review


def editor_cover(worker) -> tuple[str | None, int]:
    frame = worker.session.naver_page().frame_locator("#mainFrame")
    return tuple(frame.locator("body").evaluate("() => [window.coverFile || null, window.coverClicks || 0]"))


@pytest.mark.parametrize("block,tags", [
    ({"type": "text", "html": TAG_HTML}, ["지어낸국수", "가상구맛집"]),
    ({"type": "text", "html": "<p>#하나</p>"}, ["하나"]),
    ({"type": "text", "html": "<p>지어낸 글 #태그</p>"}, []),
    ({"type": "text", "html": "<p>#</p>"}, []),
    ({"type": "quote", "text": "#인용"}, []),
    ({"type": "text", "html": ""}, []),
])
def test_hashtags_only_for_tag_paragraph(block, tags):
    assert B.hashtags(block) == tags


@pytest.mark.parametrize("info,cover,tags", [
    ({"coverFile": "01_a.jpg", "coverZipFile": "03_a.jpg", "tags": ["가", "나"]}, "01_a.jpg", ["가", "나"]),
    ({"coverFile": None, "tags": []}, None, []),
    ({}, None, []),
    ({"coverFile": "  ", "tags": "가"}, None, []),
    ({"coverFile": 3, "tags": [1, "다"]}, None, ["다"]),
])
def test_cover_and_tags_from_export(info, cover, tags):
    """앱은 coverFile만 쓴다(coverZipFile은 zip 안 이름). 옛 서버처럼 칸이 없거나 모양이 달라도 멈추지 않는다."""
    assert B.cover_file_of(info) == cover
    assert B.tags_of(info) == tags


def test_report_shows_cover_and_warning_loudly():
    rr = ReviewReport("R1", "리뷰 R1", saved=True, result="SAVED", cover="지정 못 함(01_a.jpg, 대표 버튼을 찾지 못함)",
                      warnings=[f"{COVER_FAILED}(대표 버튼을 찾지 못함)"])
    text = RunReport("0.1.13", "리뷰 임시저장", reviews=[rr]).render()
    assert "대표사진: 지정 못 함(01_a.jpg, 대표 버튼을 찾지 못함)" in text
    assert f"!!! 확인 필요: {COVER_FAILED}(대표 버튼을 찾지 못함)" in text
    assert rr.shown_reason() == f"{COVER_FAILED}(대표 버튼을 찾지 못함)"


def test_test_draft_picks_cover_in_second_slide_chunk_and_ends_with_tags():
    draft = sample_draft()
    strip = next(b for b in draft.blocks if b["type"] == "imageStrip")
    chunks = B.group_chunks("slide", B.image_files(strip), 10)
    assert draft.cover_file in chunks[1][1]
    assert B.hashtags(draft.blocks[-1]) == draft.tags


@needs_chrome
@pytest.mark.parametrize("cover", ["02_menu.png", "04_b.png", "08_f.png"], ids=["single", "collage", "slide-hidden"])
def test_cover_photo_is_set_in_single_collage_and_slide(make_worker, server, cover):  # noqa: F811
    """낱장(첫 사진 아님), 콜라주 둘째 사진, 슬라이드에서 처음에 버튼이 없는 넷째 사진을 각각 대표로 지정한다."""
    server.add(with_cover(group_review("R1", [COLLAGE, SLIDE]), cover))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "SAVED" and not rr.warnings, report.render()
    assert rr.cover == f"지정함({cover})"
    assert editor_cover(worker)[0] == cover
    assert f"대표사진: 지정함({cover})" in report.render()


@needs_chrome
def test_cover_in_second_chunk_of_split_slide(make_worker, server):  # noqa: F811
    """14장 슬라이드를 10+4장으로 나눈 뒤 둘째 묶음 사진을 대표로 지정한다."""
    server.editor_options = {"groupLimit": 10}
    strip = {"type": "imageStrip", "files": [f"{n:02d}_s.png" for n in range(3, 17)]}
    server.add(with_cover(group_review("R1", [strip]), "15_s.png"))
    worker = make_worker()
    login_myworld(worker, server)
    rr = worker.run([Job("R1")]).reviews[0]
    assert rr.result == "SAVED" and rr.cover == "지정함(15_s.png)"
    assert editor_cover(worker)[0] == "15_s.png"


@needs_chrome
def test_cover_failure_still_saves_and_warns(make_worker, server):  # noqa: F811
    server.editor_options = {"coverBroken": True}
    server.add(with_cover(sample_review("R1"), "02_menu.png"))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "SAVED" and rr.saved
    assert rr.reason is None
    assert rr.warnings == [f"{COVER_FAILED}(대표 버튼을 눌러도 켜지지 않음)"]
    assert server.save_results == [{"reviewId": "R1", "draftVersion": 2, "result": "SAVED", "appVersion": VERSION}]
    assert server.published == 0
    assert "!!! 확인 필요: 대표사진을 지정하지 못했어요" in report.render()


@needs_chrome
@pytest.mark.parametrize("extra", [None, {"coverFile": None, "tags": []}], ids=["old-server", "no-cover"])
def test_no_cover_leaves_editor_choice(make_worker, server, extra):  # noqa: F811
    """옛 서버(칸 없음)나 대표사진을 안 고른 초안은 대표 버튼을 누르지 않는다(네이버가 정한 첫 사진 그대로)."""
    review = sample_review("R1")
    if extra is not None:
        review["draftExtra"] = extra
    server.add(review)
    worker = make_worker()
    login_myworld(worker, server)
    rr = worker.run([Job("R1")]).reviews[0]
    assert rr.result == "SAVED" and rr.cover is None and not rr.warnings
    assert editor_cover(worker) == ("01_front.png", 0)


@needs_chrome
def test_cover_not_among_photos_warns(make_worker, server):  # noqa: F811
    server.add(with_cover(sample_review("R1"), "99_none.png"))
    worker = make_worker()
    login_myworld(worker, server)
    rr = worker.run([Job("R1")]).reviews[0]
    assert rr.result == "SAVED"
    assert rr.warnings == [f"{COVER_FAILED}(받은 사진에 없는 파일)"]
    assert editor_cover(worker)[1] == 0


@needs_chrome
@pytest.mark.parametrize("mode,retyped", [("all", False), ("typedOnly", True)])
def test_tag_paragraph_becomes_hashtags(make_worker, server, mode, retyped):  # noqa: F811
    """붙여 넣은 태그 문단이 해시태그로 읽히지 않으면 그 문단만 키 입력으로 다시 친다(글이 겹치지 않음)."""
    server.editor_options = {"hashtags": mode}
    server.add(with_cover(sample_review("R1"), None, ["지어낸국수", "가상구맛집"]))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "SAVED" and not rr.warnings, report.render()
    last = rr.blocks[-1]
    assert [a.method for a in last.attempts] == (["CLIPBOARD_PASTE", "KEYBOARD"] if retyped else ["CLIPBOARD_PASTE"])
    assert last.attempts[0].checks["해시태그"] is (not retyped)
    assert last.attempts[-1].checks["해시태그"] is True
    assert editor_lines(worker).count("#지어낸국수 #가상구맛집") == 1
    assert editor_lines(worker)[-1] == "#지어낸국수 #가상구맛집"


@needs_chrome
def test_tags_unchecked_when_editor_cannot_tell(make_worker, server):  # noqa: F811
    server.editor_options = {"hashtags": "none"}
    server.add(with_cover(sample_review("R1"), None, ["지어낸국수"]))
    worker = make_worker()
    login_myworld(worker, server)
    rr = worker.run([Job("R1")]).reviews[0]
    assert rr.result == "SAVED"
    assert "해시태그" not in rr.blocks[-1].attempts[-1].checks


@needs_chrome
@pytest.mark.parametrize("broken", ["delete", "caret"])
def test_tags_are_not_typed_again_when_the_paragraph_is_not_confirmed_empty(make_worker, server, monkeypatch, broken):  # noqa: F811
    """지워지지 않거나, 지운 뒤 캐럿이 그 문단에 있는지 모르면 다시 치지 않고 처음 넣은 태그를 그대로 두고 알린다."""
    server.editor_options = {"hashtags": "typedOnly", "deleteBroken": broken == "delete"}
    if broken == "caret":
        monkeypatch.setattr(EditorPage, "_caret_in_empty", lambda self, index: False)
    server.add(with_cover(sample_review("R1"), None, ["지어낸국수", "가상구맛집"]))
    worker = make_worker()
    login_myworld(worker, server)
    report = worker.run([Job("R1")])
    rr = report.reviews[0]
    assert rr.result == "SAVED" and not rr.blocks[-1].attempts[-1].inserted, report.render()
    assert [line for line in editor_lines(worker) if "#" in line] == ["#지어낸국수 #가상구맛집"]
    assert editor_lines(worker)[-1] == "#지어낸국수 #가상구맛집"
    assert rr.warnings and TAGS_TEXT_CHANGED not in rr.warnings, report.render()
