"""협찬 코드(T-40bc): 초안 맨 위 sponsorBanner 블록의 code를 클립보드 HTML로 붙이고, 안 들어가면 그 리뷰를 멈춘다.

브라우저 없이 파이썬 가짜 에디터로 Poster 흐름을 본다(가짜 에디터 html로 보는 것은 test_browser.py). 코드는 지어낸 것이다.
"""

from __future__ import annotations

import re
import sys

import pytest

from autopost import blocks as B
from autopost.blocks import Draft
from autopost.clipboard import WindowsClipboard, kept_clipboard
from autopost.config import EditorConfig, default_values
from autopost.editor import Caret
from autopost.flow import EditorDriver
from autopost.guard import PublishRefused
from autopost.outline import Outline
from autopost.poster import SKIP_AFTER_SPONSOR_CODE, SPONSOR_CODE_FAILED, Poster, judge_sponsor_code
from autopost.report import Attempt, ReviewReport

IMG = "https://sponsor.example.test/traffic.php?code=T40BC-fake&amp;v=1"
IMG_READ = "https://sponsor.example.test/traffic.php?code=T40BC-fake&v=1"
LINK = "https://sponsor.example.test/campaign/fake"
CODE = f'<a href="{LINK}" target="_blank" rel="noopener noreferrer"><img src="{IMG}"></a>'
SPONSOR_TEXT = "<p style=\"text-align:center\"><b>업체로부터 무료 식사를 제공받아 작성한 후기입니다.</b></p>"


def code_block(code: str = CODE) -> dict:
    return {"type": "sponsorBanner", "code": code,
            "codeSummary": {"linkHost": "sponsor.example.test", "links": 1, "images": 1}}


def draft(*blocks: dict) -> Draft:
    return Draft("R-FAKE", 1, "[시험] 지어낸 협찬 코드 글", list(blocks))


def test_kind_and_code_parts():
    assert B.kind(code_block()) == "sponsorCode"
    assert B.kind({"type": "sponsorBanner", "code": "  "}) is None
    assert B.kind({"type": "sponsorBanner", "bannerFile": "00_협찬배너.png", "linkUrl": LINK}) is None
    assert B.to_html(code_block()) == CODE
    assert B.code_images(code_block()) == [IMG_READ]
    assert B.code_links(code_block()) == [LINK]
    assert B.code_text(code_block()) == ""
    assert B.code_text(code_block(CODE + "<p>지어낸 캠페인 문구</p>")) == "지어낸 캠페인 문구"
    assert B.char_count(code_block()) == 0


def media(images=(), links=()):
    return {"images": list(images), "links": list(links)}


def test_judge_sponsor_code():
    a = Attempt("CLIPBOARD_PASTE", "")
    judge_sponsor_code(a, code_block(), 1, [media([IMG_READ], [LINK]), media()])
    assert a.success and a.inserted and a.error is None, a.checks

    a = Attempt("CLIPBOARD_PASTE", "")
    judge_sponsor_code(a, code_block(), 1, [media(), media()])
    assert not a.inserted and not a.success and not a.checks["이미지"]

    a = Attempt("CLIPBOARD_PASTE", "")
    judge_sponsor_code(a, code_block(), 1, [media(["https://postfiles.example.test/rehosted.png"], [LINK])])
    assert a.inserted and not a.success
    assert a.checks["이미지"] and not a.checks["이미지 주소 그대로"] and a.checks["링크 주소 그대로"]

    a = Attempt("CLIPBOARD_PASTE", "")
    judge_sponsor_code(a, code_block(), 1, [media([IMG_READ])])
    assert not a.success and not a.checks["링크"]

    a = Attempt("CLIPBOARD_PASTE", "")
    judge_sponsor_code(a, code_block(), 3, [media(["x"]), media(), media([IMG_READ], [LINK])])
    assert not a.success and not a.checks["맨 위"]


@pytest.mark.parametrize("code_href, seen_href, ok", [
    ("https://sponsor.example.test", "https://sponsor.example.test/", True),
    ("https://sponsor.example.test/", "https://sponsor.example.test/", True),
    ("https://sponsor.example.test/", "https://sponsor.example.test", True),
    ("https://Sponsor.Example.TEST", "https://sponsor.example.test/", True),
    ("HTTPS://sponsor.example.test", "https://sponsor.example.test/", True),
    ("https://sponsor.example.test:443", "https://sponsor.example.test/", True),
    ("http://sponsor.example.test:80/a", "http://sponsor.example.test/a", True),
    ("https://sponsor.example.test/?c=Fake1", "https://sponsor.example.test/?c=Fake1", True),
    ("https://sponsor.example.test?c=Fake1", "https://sponsor.example.test/?c=Fake1", True),
    ("https://sponsor.example.test/?c=Fake1", "https://sponsor.example.test/?c=fake1", False),
    ("https://sponsor.example.test/a", "https://sponsor.example.test/a/", False),
    ("https://sponsor.example.test:8443", "https://sponsor.example.test/", False),
    ("https://sponsor.example.test", "https://other.example.test/", False),
    ("https://sponsor.example.test/campaign/fake", "https://sponsor.example.test/campaign/other", False),
])
def test_judge_sponsor_link_normalized(code_href, seen_href, ok):
    code = f'<a href="{code_href}"><img src="{IMG}"></a>'
    a = Attempt("CLIPBOARD_PASTE", "")
    judge_sponsor_code(a, code_block(code), 1, [media([IMG_READ], [seen_href]), media()])
    assert a.checks["링크 주소 그대로"] is ok, a.checks
    assert a.success is ok


def test_judge_sponsor_image_src_must_stay():
    a = Attempt("CLIPBOARD_PASTE", "")
    judge_sponsor_code(a, code_block(), 1, [media([IMG_READ.replace("&v=1", "&v=2")], [LINK])])
    assert not a.checks["이미지 주소 그대로"] and not a.success
    a = Attempt("CLIPBOARD_PASTE", "")
    judge_sponsor_code(a, code_block(), 1, [media(["HTTPS://Sponsor.Example.Test/traffic.php?code=T40BC-fake&v=1"], [LINK])])
    assert a.success


class FakePage:
    def wait_for_timeout(self, ms):
        pass


class FakeEditor:
    """Poster가 부르는 EditorPage 동작만 흉내 낸다. pasted_images: keep·drop·rehost."""

    def __init__(self, pasted_images: str = "keep", link_trailing_slash: bool = False):
        self.pasted_images = pasted_images
        self.link_trailing_slash = link_trailing_slash
        self.page = FakePage()
        self.title = ""
        self.components: list[dict] = [{"type": "text", "paragraphs": [""], "images": [], "links": []}]
        self.pastes: list[str] = []
        self.saved = 0

    def type_title(self, title):
        self.title = title

    def title_text(self):
        return self.title

    def caret(self):
        return Caret("caret", "text", True)

    def snapshot(self):
        return ""

    def settle(self, ms=None):
        pass

    def uploading(self):
        return 0

    def start_new_paragraph(self):
        return "이미 끝 빈 문단"

    def move_to_end_paragraph(self):
        return "이미 끝 빈 문단"

    def set_paragraph_format(self, name):
        return True

    def set_alignment(self, align):
        return True

    def clear_inline_formats(self):
        return []

    def _drop_empty_last(self):
        last = self.components[-1] if self.components else None
        if last and last["type"] == "text" and not any(p.strip() for p in last["paragraphs"]):
            self.components.pop()

    def clipboard_paste(self, html, text):
        self.pastes.append(html)
        self._drop_empty_last()
        found = {"type": "sponsorBanner", "code": html}
        if B.code_images(found):
            if self.pasted_images != "drop":
                src = B.code_images(found) if self.pasted_images == "keep" else ["https://postfiles.example.test/x.png"]
                self.components.append({"type": "image", "paragraphs": [], "images": src, "links": self._links(found)})
        else:
            self.components.append({"type": "text", "paragraphs": text.split("\n"), "images": [], "links": []})
        self.components.append({"type": "text", "paragraphs": [""], "images": [], "links": []})

    def _links(self, found):
        links = B.code_links(found)
        if not self.link_trailing_slash:
            return links
        return [h + "/" if re.fullmatch(r"https?://[^/?#]+", h) else h for h in links]

    def outline(self):
        return Outline.from_raw([{"type": c["type"], "paragraphs": c["paragraphs"], "images": len(c["images"])}
                                 for c in self.components])

    def media(self):
        return [{"images": c["images"], "links": c["links"]} for c in self.components]

    def save(self):
        self.saved += 1
        return True


def config():
    return EditorConfig({**default_values(), "imageTimeoutMs": 50, "settleMs": 0})


def post(editor: FakeEditor, d: Draft) -> ReviewReport:
    rr = ReviewReport(review_id=d.review_id, label="리뷰 R-FAKE")
    Poster(config()).post(editor, d, {}, rr)
    return rr


def test_code_block_goes_first_then_rest_and_saves():
    editor = FakeEditor()
    rr = post(editor, draft(code_block(), {"type": "text", "html": SPONSOR_TEXT},
                            {"type": "text", "html": "<p>지어낸 본문입니다.</p>"}))
    assert rr.result == "SAVED", rr
    assert editor.pastes[0] == CODE
    assert editor.saved == 1
    assert [b.status for b in rr.blocks] == ["넣음", "넣음", "넣음"]
    assert rr.blocks[0].attempts[0].checks == {"맨 위": True, "이미지": True, "링크": True,
                                              "이미지 주소 그대로": True, "링크 주소 그대로": True}
    assert editor.media()[0] == {"images": [IMG_READ], "links": [LINK]}
    assert rr.order_kept


def test_pathless_link_saved_when_editor_adds_trailing_slash():
    code = f'<a href="https://sponsor.example.test"><img src="{IMG}"></a>'
    editor = FakeEditor(link_trailing_slash=True)
    rr = post(editor, draft(code_block(code), {"type": "text", "html": SPONSOR_TEXT},
                            {"type": "text", "html": "<p>지어낸 본문입니다.</p>"}))
    assert rr.result == "SAVED", rr
    assert editor.media()[0]["links"] == ["https://sponsor.example.test/"]
    assert [b.status for b in rr.blocks] == ["넣음", "넣음", "넣음"]
    assert editor.saved == 1 and rr.reason is None


@pytest.mark.parametrize("pasted", ["drop", "rehost"])
def test_stops_review_when_code_does_not_go_in(pasted):
    editor = FakeEditor(pasted)
    rr = post(editor, draft(code_block(), {"type": "text", "html": SPONSOR_TEXT},
                            {"type": "image", "file": "01_a.png"}))
    assert rr.result == "FAILED" and rr.reason.startswith(SPONSOR_CODE_FAILED)
    assert "1번 블록" in rr.reason and "sponsor.example.test" not in rr.reason
    assert not rr.saved and editor.saved == 0
    assert editor.pastes == [CODE]
    assert [b.status for b in rr.blocks] == ["멈춤"] * 3 and not rr.blocks[0].inserted
    assert [b.skipped for b in rr.blocks[1:]] == [SKIP_AFTER_SPONSOR_CODE] * 2
    assert [b.index for b in rr.blocks] == [1, 2, 3]
    assert "sponsor.example.test" not in str([a.error for b in rr.blocks for a in b.attempts])


def test_banner_without_code_is_still_skipped():
    editor = FakeEditor()
    rr = post(editor, draft({"type": "sponsorBanner", "bannerFile": "00_협찬배너.png", "linkUrl": LINK},
                            {"type": "text", "html": SPONSOR_TEXT}))
    assert rr.result == "SAVED"
    assert rr.blocks[0].skipped and rr.blocks[1].status == "넣음"
    assert editor.pastes == [SPONSOR_TEXT]


class FakeClipboard:
    def __init__(self, snapshot=((13, b"x"),)):
        self.snapshot = None if snapshot is None else list(snapshot)
        self.restored: list = []

    def save(self):
        return self.snapshot

    def restore(self, snapshot):
        self.restored.append(snapshot)
        return True


def test_kept_clipboard_restores_even_on_error():
    clip = FakeClipboard()
    with pytest.raises(PublishRefused):
        with kept_clipboard(clip):
            raise PublishRefused("시험")
    assert clip.restored == [[(13, b"x")]]

    unreadable = FakeClipboard(None)
    with kept_clipboard(unreadable):
        pass
    assert unreadable.restored == []


class FakeNaver:
    def __init__(self, editor):
        self.editor = editor

    def secrets(self):
        return ()

    def prepare(self):
        return self.editor


def test_editor_driver_restores_clipboard_after_each_review():
    clip = FakeClipboard()
    editor = FakeEditor("drop")
    driver = EditorDriver(FakeNaver(editor), lambda: Poster(config()), clip)
    rr = ReviewReport(review_id="R-FAKE", label="리뷰 R-FAKE")
    driver.post(draft(code_block()), {}, rr)
    assert rr.reason.startswith(SPONSOR_CODE_FAILED)
    assert len(clip.restored) == 1


@pytest.mark.skipif(sys.platform != "win32", reason="Windows 클립보드")
def test_windows_clipboard_round_trip():
    """실제 Windows 클립보드에 지어낸 글을 올렸다가 처음 내용으로 되돌린다(테스트 앞뒤로 사용자 클립보드도 되돌린다)."""
    clip = WindowsClipboard()
    original = clip.save()
    assert original is not None
    try:
        with kept_clipboard(clip):
            assert clip.restore([(13, "지어낸 클립보드\0".encode("utf-16-le"))])
            assert clip.save()[0][1].decode("utf-16-le").startswith("지어낸 클립보드")
        assert clip.save() == original
    finally:
        clip.restore(original)
