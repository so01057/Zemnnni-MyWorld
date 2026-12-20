"""인용구·소제목도 넣기 전에 서식을 끄고 서식 넘침을 검사한다(T-40by). 브라우저 없이 가짜 에디터로 본다. 글은 지어낸 것이다."""

from __future__ import annotations

from autopost import blocks as B
from autopost.blocks import Draft
from autopost.config import EditorConfig, default_values
from autopost.editor import Caret
from autopost.outline import Outline
from autopost.poster import OVERFLOW_CHECK, Poster
from autopost.report import ReviewReport


class FakePage:
    def wait_for_timeout(self, ms):
        pass


class StickyEditor:
    """굵게로 끝난 글 뒤에 캐럿에 굵게가 남는 에디터. 서식을 끄면(clear_inline_formats) 남은 굵게가 사라진다.

    heading_bold는 소제목이 기본으로 굵은 것(문단 서식이 굵기를 주므로 인라인 굵게로 세지 않음), spread_heading은 소제목
    글자에도 굵게가 인라인으로 걸리는 에디터.
    """

    def __init__(self, can_clear: bool = True, heading_inline_bold: bool = False):
        self.page = FakePage()
        self.can_clear = can_clear
        self.heading_inline_bold = heading_inline_bold
        self.sticky = False
        self.components: list[dict] = []
        self.calls: list[str] = []
        self.fmt = "text"

    def type_title(self, title): pass
    def title_text(self): return ""
    def caret(self): return Caret("caret", "text", True)
    def snapshot(self): return ""
    def settle(self, ms=None): pass
    def uploading(self): return 0
    def start_new_paragraph(self): return "새 문단"
    def move_to_end_paragraph(self): return "끝 문단"
    def set_alignment(self, align): return True
    def save(self): return True

    def set_paragraph_format(self, name):
        self.fmt = name
        return True

    def set_heading_format(self):
        self.fmt = "sectionTitle"

    def clear_inline_formats(self):
        self.calls.append("clear")
        if self.can_clear and self.sticky:
            self.sticky = False
            return ["bold"]
        return []

    def _add(self, kind, text, bold_chars, ends_bold=False):
        self.components.append({"type": kind, "paragraphs": [text], "marks": [{"bold": bold_chars}]})
        self.sticky = ends_bold

    def clipboard_paste(self, html, text):
        self.calls.append("paste")
        n = len(text.replace(" ", ""))
        if "<b>" in html:
            own = B.mark_counts({"type": "text", "html": html})["bold"]
            self._add("text", text, own + (n - own if self.sticky else 0), ends_bold=html.rstrip().endswith("</b></p>"))
        else:
            self._add("text", text, n if self.sticky else 0)

    def click_quote_button(self):
        self.calls.append("quote")
        self.quote_pending = True

    def insert_text(self, text):
        self.calls.append("type")
        n = len(text.replace(" ", ""))
        if getattr(self, "quote_pending", False):
            self.quote_pending = False
            self._add("quote", text, n if self.sticky else 0)
        else:
            inline = n if (self.sticky or self.heading_inline_bold) else 0
            self._add("heading", text, inline)

    def outline(self):
        return Outline.from_raw(self.components)


def run(editor, blocks):
    config = EditorConfig({**default_values(), "settleMs": 0,
                           "insertMethods": {"text": ["CLIPBOARD_PASTE"], "heading": ["TOOLBAR"], "quote": ["TOOLBAR"]}})
    rr = ReviewReport(review_id="R", label="리뷰 R-FAKE")
    Poster(config).post(editor, Draft(review_id="R", title="", blocks=blocks, version=1), {}, rr)
    return rr


BOLD_END = {"type": "text", "html": "<p>보통 <b>끝은 굵게</b></p>"}
QUOTE = {"type": "quote", "text": "지어낸 인용구입니다."}
HEADING = {"type": "heading", "text": "지어낸 소제목"}
AFTER = {"type": "text", "html": "<p>뒤 글입니다.</p>"}


def overflow(rr, index):
    return rr.blocks[index].attempts[-1].checks.get(OVERFLOW_CHECK)


def test_quote_after_bold_text_is_cleared_before_and_after_quote_button():
    editor = StickyEditor()
    rr = run(editor, [BOLD_END, QUOTE])
    assert rr.result == "SAVED", rr
    assert editor.components[1]["marks"] == [{"bold": 0}]
    assert editor.calls == ["clear", "paste", "clear", "quote", "clear", "type"]
    assert overflow(rr, 1) is True


def test_heading_after_bold_text_is_cleared():
    editor = StickyEditor()
    rr = run(editor, [BOLD_END, HEADING])
    assert rr.result == "SAVED", rr
    assert editor.components[1]["marks"] == [{"bold": 0}]


def test_text_after_quote_has_no_bold():
    editor = StickyEditor()
    rr = run(editor, [{"type": "quote", "text": "인용"}, AFTER])
    assert rr.result == "SAVED", rr
    assert editor.components[-1]["marks"] == [{"bold": 0}]


def test_quote_and_heading_overflow_are_reported_when_formats_cannot_be_cleared():
    editor = StickyEditor(can_clear=False)
    rr = run(editor, [BOLD_END, QUOTE])
    assert rr.result == "FAILED"
    assert overflow(rr, 1) is False
    assert rr.reason.startswith("임시저장했지만 서식이 원본보다 넘친 블록 1개(2번 굵게 +")


def test_heading_with_default_bold_is_not_a_false_overflow():
    editor = StickyEditor(heading_inline_bold=True)
    rr = run(editor, [HEADING])
    assert rr.result == "SAVED", rr
    assert overflow(rr, 0) is True
