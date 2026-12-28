"""브라우저 없이 도는 단위 테스트: 프로필 규칙, 발행 안전장치, 블록 글, 설정 덮어쓰기, 보고서 거르기, 버전 비교."""

from __future__ import annotations

import json
from pathlib import Path

import pytest

from autopost import blocks as B
from autopost.config import ConfigError, EditorConfig
from autopost.guard import PublishRefused, check, contains_forbidden
from autopost.myworld import api_url_for, is_newer
from autopost.outline import Outline
from autopost.paths import AppPaths, DefaultProfileError
from autopost.photos import PhotoError, safe_file_name
from autopost.poster import format_overflow, judge
from autopost.report import Attempt, BlockResult, ReviewReport, RunReport, clean


def paths_in(tmp_path: Path) -> AppPaths:
    return AppPaths.from_environment({"LOCALAPPDATA": str(tmp_path)})


@pytest.mark.parametrize("sub", ["Google/Chrome/User Data", "Google/Chrome/User Data/Default",
                                 "google/chrome/user data/Profile 1", "Google/Chrome", "Microsoft/Edge/User Data", "."])
def test_default_profile_refused(tmp_path, sub):
    paths = paths_in(tmp_path)
    with pytest.raises(DefaultProfileError):
        paths.require_dedicated_profile(tmp_path / sub)


def test_dedicated_profile_allowed(tmp_path):
    paths = paths_in(tmp_path)
    assert paths.profile_dir == tmp_path / "myworld-autopost" / "profile"
    paths.require_dedicated_profile(paths.profile_dir)
    paths.require_dedicated_profile(tmp_path / "Google" / "Chrome User Data copy")


@pytest.mark.parametrize("text", ["발행", "  즉시 발행하기 ", "PUBLISH", "publish_btn"])
def test_guard_refuses_publish_words(text):
    assert contains_forbidden(text)
    with pytest.raises(PublishRefused, match="임시저장 버튼"):
        check("임시저장 버튼", text, {})
    with pytest.raises(PublishRefused, match="속성 class"):
        check("임시저장 버튼", "저장", {"class": text})


def test_guard_allows_save():
    check("임시저장 버튼", "저장", {"class": "save_btn__x", "owner.data-click": "temp"})
    assert not contains_forbidden(None)
    assert not contains_forbidden("   ")


def test_block_text():
    block = {"type": "text", "html": "<p style=\"text-align:center\"><b>A &amp; B</b><br>둘째</p><p>셋째 <span style=\"color:#d33\">빨강</span></p>"}
    assert B.paragraphs(block) == [["A & B", "둘째"], ["셋째 빨강"]]
    assert B.formats(block) == {"align:center", "bold", "color"}
    assert B.char_count(block) == len("A & B") + len("둘째") + len("셋째 빨강")
    assert B.formats({"type": "text", "html": "<p><span style=\"background-color:#ff0\">x</span></p>"}) == set()
    assert B.to_html({"type": "heading", "text": "<소제목>"}) == "<h3>&lt;소제목&gt;</h3>"
    assert B.to_html({"type": "quotation", "text": "인용"}) == "<blockquote><p>인용</p></blockquote>"
    assert B.to_html({"type": "divider"}) == "<hr>"


def test_block_kinds_and_files():
    assert B.kind({"type": "quote"}) == "quote" == B.kind({"type": "quotation"})
    for skipped in ("sticker", "link", "video", "legacy", "other", "nope", None):
        assert B.kind({"type": skipped}) is None
    assert B.image_files({"type": "image", "file": "01_a.jpg"}) == ["01_a.jpg"]
    assert B.image_files({"type": "imageGroup", "files": ["01_a.jpg", "02_b.jpg"]}) == ["01_a.jpg", "02_b.jpg"]
    assert B.image_files({"type": "imageStrip", "images": [{"file": "03_c.jpg"}]}) == ["03_c.jpg"]


def test_place_target_and_name():
    assert B.place_target({"type": "place", "name": " 가게 ", "address": "어느로 1"}) == ("가게", "어느로 1")
    assert B.same_place_name("지어낸 골목 국숫집", "지어낸골목국숫집")
    assert B.same_place_name("서울역 (고속철도)", "서울역(고속철도)")
    assert B.same_place_name("서울역 (고속철도)", "서울역 고속철도")
    assert not B.same_place_name("지어낸 골목 국숫집", "지어낸 국숫집 2호점")
    assert not B.same_place_name("서울역 (고속철도)", "서울역")
    assert not B.same_place_name("", "")


@pytest.mark.parametrize("name,address,expected", [
    ("서울역 (고속철도)", "서울특별시 용산구 한강대로 405", [
        ("이름", "서울역 (고속철도)"), ("괄호 뺀 이름", "서울역"),
        ("이름+주소", "서울역 (고속철도) 서울특별시 용산구 한강대로 405")]),
    ("지어낸 골목 국숫집", "어딘가시 지어낸로 1", [
        ("이름", "지어낸 골목 국숫집"), ("이름+주소", "지어낸 골목 국숫집 어딘가시 지어낸로 1")]),
    ("가게 [본점]", "", [("이름", "가게 [본점]"), ("괄호 뺀 이름", "가게")]),
    ("가게", "", [("이름", "가게")]),
])
def test_place_queries_go_name_then_bare_name_then_name_and_address(name, address, expected):
    assert B.place_queries(name, address) == expected


@pytest.mark.parametrize("expected,found,same", [
    ("서울특별시 용산구 한강대로 405", "서울특별시 용산구 한강대로 405", True),
    ("서울특별시 용산구 한강대로 405", "서울 용산구 한강대로 405", True),
    ("서울특별시 용산구 한강대로 405", "서울특별시 용산구 한강대로 405 서울역 3층", True),
    ("서울특별시 용산구 한강대로 405", "서울특별시 용산구 한강대로 392", False),
    ("서울특별시 용산구 한강대로 405", "서울특별시 용산구 한강대로 4050", False),
    ("서울특별시 중구 세종대로14길 2", "서울특별시 중구 세종대로14길 2 1층", True),
    ("서울특별시 중구 세종대로14길 2", "서울특별시 중구 세종대로14길 3", False),
    ("서울특별시 용산구 동자동 43-205", "서울특별시 용산구 동자동 43-205", True),
    ("서울특별시 용산구 동자동 43-205", "서울특별시 용산구 동자동 43", False),
    ("경기도 성남시 분당구 지어낸로 1", "경기 성남시 분당구 지어낸로 1", True),
    ("서울특별시 중구 을지로3가 12", "서울특별시 중구 을지로3가 12, 2층", True),
    ("", "어디든 1", True),
    ("서울특별시 용산구 한강대로 405", "", False),
    ("서울특별시 용산구 한강대로 405", "서울특별시 용산구 동자동 43-205", True),
    ("서울특별시 용산구 동자동 43-205", "서울 용산구 한강대로 405", True),
    ("서울특별시 용산구 한강대로 405", "서울특별시 중구 봉래동2가 122", False),
    ("경기도 성남시 분당구 지어낸로 1", "경기 성남시 분당구 정자동 1-2", True),
    ("경기도 성남시 분당구 지어낸로 1", "경기 성남시 수정구 신흥동 1-2", False),
    ("세종특별자치시 한누리대로 2130", "세종특별자치시 보람동 1", False),
    ("서울특별시 중구 을지로 100", "서울특별시 중구 을지로3가 12", True),
])
def test_same_place_address_compares_front_part_up_to_number(expected, found, same):
    assert B.same_place_address(expected, found) is same


@pytest.mark.parametrize("address,road,region", [
    ("서울특별시 용산구 한강대로 405", True, "서울용산구"),
    ("서울특별시 중구 세종대로14길 2", True, "서울중구"),
    ("서울특별시 용산구 동자동 43-205", False, "서울용산구"),
    ("서울특별시 중구 을지로3가 12", False, "서울중구"),
    ("경기도 성남시 분당구 정자동 1-2", False, "경기성남시분당구"),
    ("세종특별자치시 한누리대로 2130", True, ""),
    ("용산구 한강대로 405", True, ""),
])
def test_road_address_and_region_key(address, road, region):
    assert B.is_road_address(address) is road
    assert B.region_key(address) == region


def test_pick_place_needs_name_and_address():
    results = [
        ("비스트로미 서울역점", "서울특별시 중구 후암로 110 지하1층"),
        ("도레도레 서울역점", "서울특별시 용산구 한강대로 405 서울역 3층"),
        ("서울역 (고속철도)", "서울특별시 용산구 한강대로 405"),
    ]
    assert B.pick_place("서울역 (고속철도)", "서울특별시 용산구 한강대로 405", results) == 2
    assert B.pick_place("서울역(고속철도)", "서울특별시 용산구 한강대로 405", results) == 2
    assert B.pick_place("서울역 (고속철도)", "서울특별시 용산구 한강대로 392", results) is None
    assert B.pick_place("서울역", "서울특별시 용산구 한강대로 405", results) is None
    assert B.pick_place("서울역 (고속철도)", "", results) == 2
    assert B.pick_place("서울역 (고속철도)", "서울특별시 용산구 한강대로 405", []) is None


def test_place_not_found_reason_lists_count_and_first_name_per_stage():
    stages = [B.PlaceStage("이름", 7, "비스트로미 서울역점"), B.PlaceStage("괄호 뺀 이름", 0),
              B.PlaceStage("이름+주소", 1, "아주 긴 이름" * 10 + "\n줄바꿈")]
    reason = B.place_not_found_reason(stages)
    assert reason.startswith("장소 검색에서 이름·주소가 맞는 결과가 없음 (")
    assert "이름: 결과 7개, 첫 결과 '비스트로미 서울역점'" in reason
    assert "괄호 뺀 이름: 결과 0개 /" in reason
    assert "\n" not in reason and "…'" in reason


def test_place_text_block_is_one_centered_paragraph_with_bold_name_and_no_link():
    block = B.place_text_block("지어낸 <국수> & 집", "어딘가시 지어낸로 1, 2층")
    assert block == {"type": "text", "html": "<p style=\"text-align:center\"><b>지어낸 &lt;국수&gt; &amp; 집</b>"
                                             "<br>어딘가시 지어낸로 1, 2층</p>"}
    assert B.paragraphs(block) == [["지어낸 <국수> & 집", "어딘가시 지어낸로 1, 2층"]]
    assert B.formats(block) == {"align:center", "bold"}
    assert B.lines(B.place_text_block("지어낸 국숫집", "")) == ["지어낸 국숫집"]


@pytest.mark.parametrize("mapx,mapy,point", [
    ("127.1054328", "37.3595963", (127.1054328, 37.3595963)),
    ("1271054328", "373595963", (127.1054328, 37.3595963)),
    (" 127.1054328 ", "373595963", (127.1054328, 37.3595963)),
    (1271054328, 37.3595963, (127.1054328, 37.3595963)),
    ("124", "33", (124.0, 33.0)),
    ("132", "39", (132.0, 39.0)),
    ("", "37.3595963", None), ("127.1054328", "", None), (None, None, None),
    ("127.1e0", "37.3", None), ("nan", "37.3", None), ("동경", "37.3", None), ("127,1", "37.3", None),
    ("123.99", "37.3", None), ("132.01", "37.3", None), ("127.1", "32.99", None), ("127.1", "39.01", None),
    ("37.3595963", "127.1054328", None), ("0", "0", None), ("-127.1", "37.3", None),
])
def test_place_point_reads_both_forms_inside_korea_only(mapx, mapy, point):
    found = B.place_point({"type": "place", "name": "가게", "mapx": mapx, "mapy": mapy})
    assert found == (None if point is None else pytest.approx(point))


def test_place_point_missing_keys_and_distance():
    assert B.place_point({"type": "place", "name": "가게"}) is None
    assert B.distance_m((127.0, 37.0), (127.0, 37.00018)) == pytest.approx(20.0, abs=0.1)
    assert B.distance_m((127.0, 37.0), (127.00018, 37.0)) == pytest.approx(16.0, abs=0.1)


def test_place_address_block_is_one_plain_centered_line():
    block = B.place_address_block("어딘가시 <지어낸로> 1, 2층")
    assert block == {"type": "text", "html": "<p style=\"text-align:center\">어딘가시 &lt;지어낸로&gt; 1, 2층</p>"}
    assert B.lines(block) == ["어딘가시 <지어낸로> 1, 2층"]


def test_place_results_related_to_query():
    assert B.place_results_related("지어낸 골목 국숫집", [("무관한 카페", "다른시 엉뚱로 1"), ("골목국숫집 본점", "")])
    assert not B.place_results_related("지어낸 골목 국숫집", [("무관한 카페", "다른시 엉뚱로 1")] * 6)
    assert B.place_results_related("지어낸 골목 국숫집 어딘가시 지어낸로 1", [("다른 가게", "어딘가시 지어낸로 3")])
    assert B.place_results_related("", [("무엇이든", "")])


def test_closest_place_and_candidate_shapes_name_the_mismatch():
    results = [("무관한 카페", "다른시 엉뚱로 1"), ("지어낸 국숫집 2호점", "어딘가시 지어낸구 지어낸로 9"),
               ("지어낸 국숫집", "어딘가시 지어낸구 지어낸동 12-3")]
    assert B.closest_place("지어낸 국숫집", "어딘가시 지어낸구 지어낸로 1", results) == \
        "'지어낸 국숫집'(이름 같음, 주소 지번 시·군·구만 같음(형식 다름))"
    assert B.closest_place("지어낸 국숫집 2호점", "어딘가시 지어낸구 지어낸로 1", results[:2]) == \
        "'지어낸 국숫집 2호점'(이름 같음, 주소 도로명 시·군·구만 같음)"
    assert B.closest_place("세상에 없는 가게", "", results) is None
    shapes = B.place_candidate_shapes("지어낸 국숫집", "어딘가시 지어낸구 지어낸로 1", results)
    assert shapes == ["1. 이름 다름, 주소 도로명 다름", "2. 이름 일부 같음, 주소 도로명 시·군·구만 같음",
                      "3. 이름 같음, 주소 지번 시·군·구만 같음(형식 다름)"]
    assert not any("국숫집" in x or "어딘가시" in x for x in shapes)
    stage = B.PlaceStage("이름", 3, "무관한 카페", typed=True, retried=True, related=False, candidates=tuple(shapes[:1]))
    assert stage.diagnosis() == "이름: 결과 3개, 검색 칸 값 맞음, 검색어와 무관, 다시 검색함 | 후보 1. 이름 다름, 주소 도로명 다름"
    reason = B.place_not_found_reason([B.PlaceStage("이름", 3, "무관한 카페", closest="'x'(이름 같음, 주소 지번 다름)")])
    assert reason.endswith(") 가장 가까운 후보: 'x'(이름 같음, 주소 지번 다름)")


def test_config_override(tmp_path):
    override = tmp_path / "naver-editor.json"
    override.write_text(json.dumps({"saveButton": "button.mine", "settleMs": 5}), encoding="utf-8")
    config = EditorConfig.load(override)
    assert config.saveButton == "button.mine"
    assert config.settleMs == 5
    assert config.quoteButton == EditorConfig.load(None).quoteButton
    assert config.methods_for("image")[0] == "FILE_CHOOSER"
    assert config.methods_for("text") == ["CLIPBOARD_PASTE", "PASTE_EVENT", "KEYBOARD"]
    assert EditorConfig.load(tmp_path / "missing.json").saveButton != "button.mine"


@pytest.mark.parametrize("content", ['{"saveButon": "x"}', '{"insertMethods": {"image": ["KEYBOARD"]}}',
                                     '{"insertMethods": {"sticker": ["TOOLBAR"]}}', "[1]", "{broken"])
def test_config_override_rejects(tmp_path, content):
    override = tmp_path / "naver-editor.json"
    override.write_text(content, encoding="utf-8")
    with pytest.raises(ConfigError):
        EditorConfig.load(override)


def test_clean_hides_private_values():
    text = clean("실패 https://blog.naver.com/myblog/123 by someone@example.com for myblog Bearer abc.def\nhtml <p>본문</p>",
                 ("myblog",))
    assert "naver" not in text and "example" not in text and "myblog" not in text and "abc.def" not in text
    assert "본문" not in text
    assert clean(None) is None
    assert len(clean("가" * 1000)) == 300


def test_clean_hides_windows_paths():
    text = clean("[Errno 2] No such file or directory: 'C:\\Users\\Some Person\\AppData\\Local\\Temp\\a.png' 다음")
    assert "Users" not in text and "Person" not in text and "a.png" not in text
    assert text.endswith("' 다음") and "[경로]" in text
    assert "Users" not in clean(r"set_input_files: D:\Users\name\x.webp")


def test_report_render_keeps_only_shapes():
    rr = ReviewReport(review_id="R1", label="리뷰 R1", draft_version=2, title_ok=True, order_kept=True, saved=True,
                      result="SAVED", reported="보냄(SAVED)", photos=["01_a.png"])
    b = BlockResult(index=1, type="text", chars=12)
    b.inserted = True
    b.attempts.append(Attempt("CLIPBOARD_PASTE", "클립보드", inserted=True, success=True, checks={"글": True}))
    rr.blocks += [b, BlockResult(index=2, type="sticker", skipped="앱이 넣지 않는 블록(사람이 마무리)")]
    report = RunReport(app_version="0.1.0", mode="리뷰 임시저장", reviews=[rr])
    text = report.render()
    assert "글자 12" in text and "01_a.png" in text and "건너뛴 블록: 2(sticker)" in text
    assert "임시저장 확인: 됨" in text and "MyWorld 보고: 보냄(SAVED)" in text


def test_report_shows_stopped_blocks_as_stopped():
    """콜라주를 못 만들어 멈춘 블록은 낱장이 들어갔어도 "넣음(확인 안 됨)"이 아니라 "멈춤"으로, 뒤 블록도 "멈춤"으로 보인다."""
    rr = ReviewReport(review_id="R1", label="리뷰 R1", result="FAILED", reason="콜라주를 만들지 못했어요")
    group = BlockResult(index=1, type="imageGroup", files=["01_a.png", "02_b.png"], inserted=True,
                        stopped="콜라주를 만들지 못했어요")
    group.attempts.append(Attempt("FILE_CHOOSER", "파일 선택 창", inserted=True, success=False))
    rest = BlockResult(index=2, type="text", chars=5, skipped="콜라주를 못 만들어 멈춤", stopped="콜라주를 못 만들어 멈춤")
    rr.blocks += [group, rest, BlockResult(index=3, type="sticker", skipped="앱이 넣지 않는 블록(사람이 마무리)")]
    text = RunReport(app_version="0.1.12", mode="리뷰 임시저장", reviews=[rr]).render()
    assert [b.status for b in rr.blocks] == ["멈춤", "멈춤", "건너뜀"]
    assert "확인 안 됨" not in text
    assert "imageGroup 멈춤" in text and "이유: 콜라주를 만들지 못했어요" in text
    assert "멈춘 블록: 1(imageGroup), 2(text)" in text and "건너뛴 블록: 3(sticker)" in text
    assert "결과: FAILED (콜라주를 만들지 못했어요)" in text


def test_judge_text_and_image():
    before = Outline.from_raw([{"type": "text", "paragraphs": ["앞 글"]}])
    after = Outline.from_raw([{"type": "text", "paragraphs": ["앞 글", "첫 줄\n둘째 줄"], "formats": ["bold"]}])
    a = Attempt("X", "x")
    judge(a, {"type": "text", "html": "<p><b>첫 줄</b><br>둘째 줄</p>"}, "text", before, after)
    assert a.inserted and a.success and a.checks["줄바꿈"] and a.checks["서식"]
    img_after = Outline.from_raw([{"type": "text", "paragraphs": ["앞 글"]}, {"type": "image", "images": 1},
                                  {"type": "text", "paragraphs": [""]}])
    b = Attempt("Y", "y")
    judge(b, {"type": "image", "file": "x"}, "image", before, img_after)
    assert b.success
    c = Attempt("Z", "z")
    judge(c, {"type": "divider"}, "divider", before, before)
    assert not c.inserted and not c.success


def test_versions_and_urls():
    assert is_newer("0.2.0", "0.1.9")
    assert is_newer("v1.0", "0.9.9")
    assert not is_newer("0.1.0", "0.1.0")
    assert not is_newer(None, "0.1.0")
    assert not is_newer("0.1", "0.1.0")
    assert api_url_for("https://yuunnmy.zemnnni.com/") == "https://api.zemnnni.com"
    assert api_url_for("http://127.0.0.1:1234") == "http://127.0.0.1:1234"


@pytest.mark.parametrize("name", ["", "../x.jpg", "a/b.jpg", "a\\b.jpg", "c:x.jpg", "..", "x?.jpg"])
def test_safe_file_name_rejects(name):
    with pytest.raises(PhotoError):
        safe_file_name(name)


def test_safe_file_name_keeps_export_name():
    assert safe_file_name("01_외관.jpg") == "01_외관.jpg"


def test_diagnose_describe_keeps_kinds_and_counts_only():
    from autopost.diagnose import describe

    line = describe({"components": [{"type": "text", "chars": 12, "images": 0, "selected": False},
                                    {"type": "image", "chars": 0, "images": 1, "selected": True}],
                     "selection": {"component": 1, "node": "div.se-module", "inTitle": False, "collapsed": True},
                     "active": "div.se-content", "focused": True, "uploading": 0,
                     "layers": ["div.se-popup", "a href=\"x\""]})
    assert line == ("컴포넌트 [text(12) image(img1)*] | 선택 1번 div.se-module | 활성 div.se-content"
                    " | 업로드 0 | 레이어 div.se-popup, ?")
    assert describe({}) == "컴포넌트 [] | 선택 없음 | 활성 none(포커스 없음) | 업로드 0"


def test_browser_args_look_like_a_normal_chrome():
    from pathlib import Path

    from autopost.browser import browser_args

    exe, profile = Path("chrome.exe"), Path("profile")
    app = browser_args(exe, profile, False)
    login = browser_args(exe, profile, False, "https://login.example/", debug_port=False)
    for args in (app, login):
        assert not any(a.startswith(("--enable-automation", "--no-sandbox", "--remote-debugging-pipe",
                                     "--disable-blink-features", "--headless")) for a in args), args
        assert f"--user-data-dir={profile}" in args
    assert "--remote-debugging-port=0" in app
    assert not any("remote-debugging" in a for a in login)
    assert login[-1] == "https://login.example/"
    assert "--headless=new" in browser_args(exe, profile, True)


def test_default_save_pattern_matches_real_naver_toast():
    """실제 네이버 알림은 "임시저장이 완료되었습니다."다(2026-12 확인). 0.1.1 패턴은 "저장이 완료"를 놓쳤다."""
    import re

    from autopost.config import default_values

    pattern = re.compile(default_values()["saveConfirmPattern"])
    assert pattern.search("임시저장이 완료되었습니다.")
    assert pattern.search("임시저장 되었습니다.")
    assert not pattern.search("저장")


@pytest.mark.parametrize("html, counts", [
    ("<p>보통 글만.</p>", {"bold": 0, "color": 0}),
    ("<p>보통 <b>굵 게</b></p>", {"bold": 2, "color": 0}),
    ("<p><strong>둘</strong><br>x</p><p><b>셋째</b></p>", {"bold": 3, "color": 0}),
    ("<p><span style=\"color:#d33\">빨<b>강</b></span>&nbsp;끝</p>", {"bold": 1, "color": 2}),
    ("<p><span style=\"background-color:#ff0\">형광 아님</span></p>", {"bold": 0, "color": 0}),
    ("<p><b><b>겹친</b> 굵게</b></p>", {"bold": 4, "color": 0}),
    ("<p><b>불 🔥 끝</b></p>", {"bold": 3, "color": 0}),
    ("<p><b>가족 👨\u200d👩\u200d👧</b></p>", {"bold": 7, "color": 0}),
    ("<p><b>🇰🇷</b></p>", {"bold": 2, "color": 0}),
    ("<p><b>👍🏽</b></p>", {"bold": 2, "color": 0}),
    ("<p><b>❤\ufe0f</b></p>", {"bold": 2, "color": 0}),
])
def test_mark_counts_counts_characters_without_spaces(html, counts):
    assert B.mark_counts({"type": "text", "html": html}) == counts


def test_mark_counts_for_quote_and_heading():
    assert B.mark_counts({"type": "quote", "text": "인용 글"}) == {}
    assert B.mark_counts({"type": "heading", "text": "소제목 글"}) == {}
    assert B.mark_counts({"type": "divider"}) == {}


@pytest.mark.parametrize("wanted, found, expected", [
    ({"bold": 0}, {"bold": 0, "color": 0}, ""),
    ({"bold": 5}, {"bold": 5}, ""),
    ({"bold": 5}, {"bold": 3}, ""),
    ({"bold": 0}, {"bold": 11}, "굵게 +11자"),
    ({"bold": 5}, {"bold": 9}, "굵게 +4자"),
    ({"bold": 0, "color": 0}, {"bold": 6, "color": 6}, "굵게 +6자·글자색 +6자"),
    ({}, {"italic": 1, "underline": 2, "strike": 3, "background": 4},
     "기울임 +1자·밑줄 +2자·취소선 +3자·배경색 +4자"),
])
def test_format_overflow_table(wanted, found, expected):
    assert format_overflow(wanted, found) == expected


def test_trailing_marks_sums_paragraphs_of_last_block():
    outline = Outline.from_raw([
        {"type": "text", "paragraphs": ["앞 블록"], "marks": [{"bold": 3}]},
        {"type": "image", "images": 1},
        {"type": "text", "paragraphs": ["앞 문단", "첫 줄\n둘째 줄", "셋째", ""],
         "marks": [{"bold": 3}, {"bold": 2, "color": 1}, {"bold": 2}, {}]},
    ])
    assert outline.trailing_marks(3) == {"bold": 4, "italic": 0, "underline": 0, "strike": 0, "color": 1,
                                         "background": 0, "baseBold": 0}
    assert outline.trailing_marks(5)["bold"] == 10


def test_judge_reports_bold_spread_from_previous_block():
    """원본에 굵게가 없는 블록이 에디터에서 굵으면(앞 블록의 굵게가 번짐) 서식 넘침으로 실패다."""
    block = {"type": "text", "html": "<p>뒤 블록 하나.</p>"}
    before = Outline.from_raw([{"type": "text", "paragraphs": ["끝은 굵게.", ""], "marks": [{"bold": 5}, {}]}])
    spread = Outline.from_raw([{"type": "text", "paragraphs": ["끝은 굵게.", "뒤 블록 하나."],
                                "marks": [{"bold": 5}, {"bold": 6}]}])
    a = Attempt("CLIPBOARD_PASTE", "x")
    judge(a, block, "text", before, spread)
    assert a.inserted and not a.success
    assert a.checks["서식 넘침 없음"] is False and a.error == "원본보다 서식이 넘침: 굵게 +6자"
    clean_after = Outline.from_raw([{"type": "text", "paragraphs": ["끝은 굵게.", "뒤 블록 하나."],
                                     "marks": [{"bold": 5}, {"bold": 0}]}])
    b = Attempt("CLIPBOARD_PASTE", "x")
    judge(b, block, "text", before, clean_after)
    assert b.success and b.checks["서식 넘침 없음"] and b.error is None
