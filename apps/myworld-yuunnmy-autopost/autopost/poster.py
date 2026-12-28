"""열린 글쓰기 창에 초안 하나를 넣고 임시저장한다. 발행은 누르지 않는다.

블록마다 naver-editor.json insertMethods 순서로 넣고, 먼저 쓴 방법이 아무것도 못 넣으면 다음 방법을 쓴다.
넣기 전후의 에디터 모양을 비교해 보고서에 남긴다.
"""

from __future__ import annotations

import time
from dataclasses import dataclass
from pathlib import Path
from urllib.parse import urlsplit, urlunsplit
from typing import Callable

from playwright.sync_api import Error as PlaywrightError

from autopost import blocks as B
from autopost.blocks import Draft
from autopost.config import EditorConfig
from autopost.editor import EditorError, EditorPage
from autopost.guard import PublishRefused
from autopost.methods import label
from autopost.outline import Outline, collapse
from autopost.report import Attempt, BlockResult, ReviewReport, clean

SKIP_NOT_SUPPORTED = "앱이 넣지 않는 블록(사람이 마무리)"
SPONSOR_CODE_FAILED = "협찬 코드가 들어가지 않았어요"
SKIP_AFTER_SPONSOR_CODE = "협찬 코드가 안 들어가 멈춤"
OVERFLOW_CHECK = "서식 넘침 없음"
OVERFLOW_ERROR = "원본보다 서식이 넘침: "
COVER_FAILED = "대표사진을 지정하지 못했어요. 네이버에서 직접 골라 주세요"
HASHTAG_CHECK = "해시태그"
PLACE_AS_TEXT = "지도 대신 주소를 글로 넣었어요"
PLACE_AS_NAME = "지도 대신 가게 이름을 글로 넣었어요"
PLACE_AS_PIN = "네이버에 없는 곳이라 지도에 직접 표시했어요"
PLACE_ADDRESS_MISSING = "지도 아래에 주소를 넣지 못했어요. 네이버에서 직접 적어 주세요."
PLACE_TWICE = "지도와 글이 함께 들어갔어요. 글에서 하나를 지워 주세요."
TAGS_TEXT_CHANGED = "태그를 다시 치다가 글 끝이 달라졌어요. 네이버에서 글 끝을 확인해 주세요."
PLACE_WINDOW_OPEN = "장소 창이 닫히지 않았어요. 글쓰기 창에서 장소 창을 닫고 글을 확인해 주세요."


def group_failed(k: str) -> str:
    """콜라주·슬라이드를 만들지 못해 리뷰를 멈출 때의 이유. 낱장으로 바꿔 넣지 않는다."""
    return f"{B.GROUP_NAMES[k]}를 만들지 못했어요"


def skip_after_group(k: str) -> str:
    return f"{B.GROUP_NAMES[k]}를 못 만들어 멈춤"


@dataclass
class MapWatch:
    """장소 블록 하나가 넣은 지도가 본문에 나타났는지 본다. earlier는 앞 장소들이 넣은(나타나지 않았을 수도 있는) 지도 이름,
    before는 이 블록을 넣기 전 본문, confirmed는 이 블록이 장소 창의 확인을 눌렀을 수 있는지."""

    name: str
    earlier: tuple[str, ...] = ()
    before: Outline | None = None
    confirmed: bool = False

    def arrived(self, now: Outline) -> bool:
        """새 지도가 이 블록의 것으로 확인되는지. 앞 장소의 지도가 모두 나와 있었으면 새 지도는 이 블록 것이다. 아직 안 나온 앞
        지도가 있으면 이름으로 가리고, 이름까지 같은 앞 지도가 안 나왔으면 그만큼 더 나타나야 한다."""
        if not self.confirmed or self.before is None or now.count("place") <= self.before.count("place"):
            return False
        if len(self.earlier) <= self.before.count("place"):
            return True
        had = self._same_name(self.before)
        owed = max(0, sum(B.same_place_name(self.name, n) for n in self.earlier) - had)
        return self._same_name(now) - had > owed

    def _same_name(self, outline: Outline) -> int:
        return sum(1 for c in outline.components
                   if c.type == "place" and any(B.same_place_name(self.name, t) for t in c.texts))


class Poster:
    def __init__(self, config: EditorConfig, secrets: Callable[[], tuple[str, ...]] = lambda: (),
                 on_block: Callable[[int, int], None] = lambda i, n: None, diagnose: bool = False):
        self.config = config
        self.secrets = secrets
        self.on_block = on_block
        self.diagnose = diagnose
        self._maps: list[str] = []
        self._window_stuck = False
        self._no_pin_map = False

    def _note(self, editor: EditorPage, attempt: Attempt, when: str) -> None:
        """진단 모드면 그때의 에디터 상태(종류·선택·글자 수만)를 남긴다."""
        if self.diagnose:
            attempt.diagnosis.append(f"{when}: {editor.snapshot()}")

    def _clean(self, error: BaseException) -> str | None:
        return clean(str(error), self.secrets())

    def post(self, editor: EditorPage, draft: Draft, photos: dict[str, Path], rr: ReviewReport) -> None:
        """결과는 rr에 바로 채운다. PublishRefused는 그때까지의 결과를 rr에 둔 채 다시 던진다."""
        self._maps = []
        self._window_stuck = self._no_pin_map = False
        try:
            editor.type_title(draft.title)
            rr.title_ok = draft.title.strip() == editor.title_text()
        except (PlaywrightError, EditorError) as e:
            rr.title_ok = False
            rr.reason = self._clean(e)

        total = len(draft.blocks)
        for i, block in enumerate(draft.blocks, 1):
            self.on_block(i, total)
            result = BlockResult(index=i, type=str(block.get("type") or "?"), chars=B.char_count(block),
                                 files=B.image_files(block))
            rr.blocks.append(result)
            self.insert_block(editor, block, photos, result)
            if result.notice and result.notice not in rr.notices:
                rr.notices.append(result.notice)
            if result.warning and result.warning not in rr.warnings:
                rr.warnings.append(result.warning)
            if i == total and B.hashtags(block) and result.inserted:
                self._check_hashtags(editor, block, result, rr)
            k = B.kind(block)
            if k == "sponsorCode" and not result.inserted:
                self._stop(draft, i, rr, SKIP_AFTER_SPONSOR_CODE, sponsor_code_reason(i, result))
                return
            if k in B.GROUP_KINDS and not result.skipped and not (result.inserted and result.attempts
                                                                  and result.attempts[-1].success):
                self._stop(draft, i, rr, skip_after_group(k), group_failed(k))
                return

        cover_reason = self._set_cover(editor, draft, photos, rr)
        if self._window_stuck and not self._close_place_window(editor):
            rr.warnings.append(PLACE_WINDOW_OPEN)

        try:
            outline = editor.outline()
            rr.order_kept = outline.collapsed_types() == self.expected_types(draft, rr)
            if outline.count("place") > self.expected_types(draft, rr, False).count("place") and PLACE_TWICE not in rr.warnings:
                rr.warnings.append(PLACE_TWICE)
        except PlaywrightError:
            rr.order_kept = None

        try:
            rr.saved = editor.save()
        except (PlaywrightError, EditorError) as e:
            rr.saved = False
            rr.reason = self._clean(e)

        failed = [b for b in rr.blocks if not b.skipped and not b.inserted]
        overflow = [b for b in rr.blocks if b.inserted and b.attempts
                    and b.attempts[-1].checks.get(OVERFLOW_CHECK) is False]
        if not rr.saved:
            rr.result = "FAILED"
            rr.reason = "임시저장을 확인하지 못함" + (f": {rr.reason}" if rr.reason else "")
        elif failed:
            rr.result = "FAILED"
            rr.reason = f"블록 {len(failed)}개를 넣지 못함(" + ", ".join(str(b.index) for b in failed) + "번)"
        elif overflow:
            rr.result = "FAILED"
            rr.reason = (f"임시저장했지만 서식이 원본보다 넘친 블록 {len(overflow)}개("
                         + ", ".join(f"{b.index}번 {format_overflow_of(b)}" for b in overflow) + ")")
        else:
            rr.result = "SAVED"
            rr.reason = None
        if cover_reason:
            rr.warnings.append(f"{COVER_FAILED}({cover_reason})")

    def _set_cover(self, editor: EditorPage, draft: Draft, photos: dict[str, Path], rr: ReviewReport) -> str | None:
        """블록을 다 넣은 뒤 draft.cover_file 사진의 대표 버튼을 누른다. 실패해도 임시저장은 한다(이유를 돌려준다).
        cover_file이 없으면(옛 서버·대표사진을 안 고른 초안) 아무것도 하지 않고 네이버가 정한 대로 둔다."""
        name = draft.cover_file
        if not name:
            return None
        if name not in photos:
            rr.cover = f"지정 못 함({name}, 받은 사진에 없음)"
            return "받은 사진에 없는 파일"
        if not any(name in b.files and b.inserted for b in rr.blocks):
            rr.cover = f"지정 못 함({name}, 본문에 넣은 사진이 아님)"
            return "본문에 넣은 사진이 아님"
        try:
            reason = editor.set_cover(photos[name].name)
        except PublishRefused:
            raise
        except (PlaywrightError, EditorError) as e:
            reason = self._clean(e) or "대표 버튼을 누르지 못함"
        rr.cover = f"지정함({name})" if reason is None else f"지정 못 함({name}, {reason})"
        return reason

    def _check_hashtags(self, editor: EditorPage, block: dict, result: BlockResult, rr: ReviewReport) -> None:
        """마지막 태그 문단이 네이버 해시태그(getTags)로 읽혔는지 본다. 붙여넣기로 안 됐으면 그 문단만 키 입력으로 다시 친다.
        에디터가 해시태그를 알려 주지 않으면(가짜·옛 에디터) 보지 않는다."""
        wanted = B.hashtags(block)
        missing = self._missing_tags(editor, wanted)
        if missing is None:
            return
        attempt = result.attempts[-1]
        attempt.checks[HASHTAG_CHECK] = not missing
        if missing and attempt.method != "KEYBOARD":
            retry = Attempt("KEYBOARD", label("KEYBOARD") + " (태그 문단 다시 치기)")
            result.attempts.append(retry)
            start = time.monotonic()
            try:
                before = editor.outline().lines()
                retry.inserted = editor.retype_last_paragraph(B.plain_text(block))
                if not retry.inserted:
                    retry.error = "태그 문단을 비우지 못해 다시 치지 않음"
                if retry.inserted:
                    missing = self._missing_tags(editor, wanted) or []
                retry.checks["글"] = editor.outline().lines() == before
                retry.checks[HASHTAG_CHECK] = not missing
                retry.success = retry.inserted and all(retry.checks.values())
            except PublishRefused as e:
                retry.error = str(e)
                raise
            except (PlaywrightError, EditorError) as e:
                retry.error = self._clean(e)
            finally:
                retry.millis = int((time.monotonic() - start) * 1000)
            if not retry.checks.get("글"):
                rr.warnings.append(TAGS_TEXT_CHANGED)
        if missing:
            rr.warnings.append(f"해시태그로 들어가지 않은 태그 {len(missing)}개가 있어요. 네이버에서 태그를 확인해 주세요")

    @staticmethod
    def _missing_tags(editor: EditorPage, wanted: list[str]) -> list[str] | None:
        found = editor.tags()
        if found is None:
            return None
        have = {t.lower() for t in found}
        return [t for t in wanted if t.lower() not in have]

    @staticmethod
    def _stop(draft: Draft, failed_index: int, rr: ReviewReport, skip_reason: str, reason: str) -> None:
        """협찬 코드가 안 들어가거나 콜라주·슬라이드를 만들지 못하면 그 리뷰를 멈춘다: 나머지 블록을 넣지 않고
        임시저장도 누르지 않는다. 멈추게 한 블록과 뒤 블록은 보고서에 "멈춤"으로 보인다(낱장이 들어갔어도)."""
        rr.blocks[-1].stopped = reason
        for j, rest in enumerate(draft.blocks[failed_index:], failed_index + 1):
            rr.blocks.append(BlockResult(index=j, type=str(rest.get("type") or "?"), chars=B.char_count(rest),
                                         files=B.image_files(rest), skipped=skip_reason, stopped=skip_reason))
        rr.saved = False
        rr.result, rr.reason = "FAILED", reason

    def expected_types(self, draft: Draft, rr: ReviewReport, collapsed: bool = True) -> list[str]:
        types: list[str] = []
        for block, result in zip(draft.blocks, rr.blocks):
            if result.skipped or not result.inserted:
                continue
            k = B.kind(block)
            if result.placed_as:
                types += result.placed_as
            elif k == "sponsorCode":
                types.append("image")
            elif k in B.GROUP_KINDS:
                types += [ck for ck, _ in B.group_chunks(k, result.files, int(self.config.get("imageGroupMax", 10)))]
            else:
                types += ["image"] * len(result.files) if k == "image" else [k]
        return collapse(types) if collapsed else types

    def insert_block(self, editor: EditorPage, block: dict, photos: dict[str, Path], result: BlockResult) -> None:
        k = B.kind(block)
        if k is None:
            result.skipped = SKIP_NOT_SUPPORTED
            return
        if k == "place":
            self._insert_place(editor, block, result)
            return
        if k == "sponsorCode":
            self._insert_sponsor_code(editor, block, result)
            return
        if k == "image" or k in B.GROUP_KINDS:
            if not result.files:
                result.skipped = "사진 파일 이름이 없는 사진 블록"
                return
            missing = [f for f in result.files if f not in photos]
            if missing:
                result.attempts.append(Attempt("NONE", "사진 찾기", error="받은 사진에 없는 파일: " + ", ".join(missing)))
                return
            if k in B.GROUP_KINDS:
                result.inserted = self._insert_group(editor, block, k, [photos[f] for f in result.files], result)
                return
            result.inserted = all(self._insert_with_methods(editor, block, k, [photos[f]], result)
                                  for f in result.files)
            return
        if k == "text" and not B.lines(block):
            result.skipped = "빈 글 블록"
            return
        result.inserted = self._insert_with_methods(editor, block, k, [], result)

    def _insert_group(self, editor, block, k, files: list[Path], result: BlockResult) -> bool:
        """묶음 사진을 imageGroupMax장 이하 묶음으로 나눠 순서대로 넣는다(B.group_chunks). 한 묶음이라도 제 모양으로
        들어가지 않으면 그 뒤 묶음은 넣지 않는다(마지막 시도가 실패라 post가 리뷰를 멈춘다)."""
        chunks = B.group_chunks(k, [str(f) for f in files], int(self.config.get("imageGroupMax", 10)))
        by_name = {str(f): f for f in files}
        inserted = False
        for n, (ck, names) in enumerate(chunks, 1):
            note = f" ({n}/{len(chunks)}묶음 {len(names)}장)" if len(chunks) > 1 else ""
            ok = self._insert_with_methods(editor, block, ck, [by_name[x] for x in names], result, note)
            inserted = inserted or ok
            if not (ok and result.attempts and result.attempts[-1].success):
                break
        return inserted

    def _insert_with_methods(self, editor, block, k, files: list[Path], result: BlockResult, note: str = "") -> bool:
        for method in self.config.methods_for(k):
            attempt = Attempt(method, label(method) + note)
            result.attempts.append(attempt)
            self._attempt(editor, block, k, method, files, attempt)
            if attempt.inserted:
                return True
        return False

    def _attempt(self, editor: EditorPage, block: dict, k: str, method: str, files: list[Path], attempt: Attempt) -> None:
        start = time.monotonic()
        before: Outline | None = None
        try:
            attempt.caret_start = editor.caret().describe()
            self._note(editor, attempt, "넣기 전")
            before = editor.outline()
            attempt.caret_move = self._perform(editor, block, k, method, files)
            attempt.caret_ready = editor.caret().describe()
            self._note(editor, attempt, "넣은 직후")
            after, uploaded = self._wait_for_change(editor, k, before, len(files))
            self._note(editor, attempt, "기다린 뒤")
            judge(attempt, block, k, before, after, len(files))
            if k == "image" or k in B.GROUP_KINDS:
                attempt.checks["업로드"] = uploaded
                attempt.success = attempt.success and uploaded
                if not uploaded:
                    attempt.error = f"사진 올리기가 {self.config.imageTimeoutMs}ms 안에 끝나지 않음"
            attempt.caret_after = editor.caret().describe()
        except PublishRefused as e:
            attempt.error = str(e)
            raise
        except (PlaywrightError, EditorError, OSError) as e:
            attempt.error = self._clean(e)
            self._note(editor, attempt, "오류 뒤")
            if k in B.GROUP_KINDS and before is not None:
                attempt.inserted = self._photos_arrived(editor, before)
        finally:
            attempt.millis = int((time.monotonic() - start) * 1000)

    @staticmethod
    def _photos_arrived(editor: EditorPage, before: Outline) -> bool:
        """묶음 사진을 넣다 오류가 났을 때 사진이 (낱장으로라도) 들어갔는지. 들어갔으면 다음 방법으로 다시 넣지 않는다."""
        try:
            editor.settle()
            now = editor.outline()
        except PlaywrightError:
            return True
        return now.image_total() > before.image_total() or editor.uploading() > 0

    def _perform(self, editor: EditorPage, block: dict, k: str, method: str, files: list[Path]) -> str:
        """넣기 전에 캐럿을 끝 글 문단으로 옮기고 넣는다. 캐럿을 옮긴 방법을 돌려준다."""
        html, text = B.to_html(block), B.plain_text(block)
        if method in ("CLIPBOARD_PASTE", "PASTE_EVENT", "KEYBOARD"):
            how = self._prepare_text(editor, block)
            if method == "CLIPBOARD_PASTE":
                editor.clipboard_paste(html, text)
            elif method == "PASTE_EVENT":
                editor.paste_event(html, text)
            else:
                editor.type_paragraphs(B.paragraphs(block))
        elif method == "TOOLBAR" and k == "heading":
            how = self._prepare_text(editor, block)
            editor.set_heading_format()
            how += self._clear_formats(editor)
            editor.insert_text(text)
        elif method == "TOOLBAR":
            how = editor.move_to_end_paragraph()
            if k == "divider":
                editor.click_divider_button()
            else:
                how += self._clear_formats(editor)
                editor.click_quote_button()
                how += self._clear_formats(editor)
                editor.insert_text(text)
        elif method == "FILE_CHOOSER":
            how = editor.move_to_end_paragraph()
            editor.choose_files_with_image_button(files)
            if k in B.GROUP_KINDS:
                editor.choose_image_layout(k)
        elif method == "FILE_INPUT":
            how = editor.move_to_end_paragraph()
            editor.set_file_input(files)
            if k in B.GROUP_KINDS:
                editor.choose_image_layout(k)
        elif method == "IMAGE_PASTE_EVENT":
            how = editor.move_to_end_paragraph()
            for f in files:
                editor.paste_image_event(f)
        else:
            raise EditorError(f"모르는 넣기 방법: {method}")
        return how

    @staticmethod
    def _prepare_text(editor: EditorPage, block: dict) -> str:
        """새 글 문단을 열고, 그 문단을 본문 서식·블록 정렬로 맞추고 켜진 인라인 서식을 끈다(앞 문단의 소제목·
        가운데 정렬·굵게를 이어받지 않게)."""
        how = editor.start_new_paragraph()
        editor.set_paragraph_format("text")
        editor.set_alignment(B.first_alignment(block))
        return how + Poster._clear_formats(editor)

    @staticmethod
    def _clear_formats(editor: EditorPage) -> str:
        """글이 들어가는 모든 블록 앞의 공통 서식 끄기(굵게·기울임·밑줄·취소선·글자색·배경색). 끈 것이 있으면 설명을 돌려준다."""
        cleared = editor.clear_inline_formats()
        return f", 서식 끔({','.join(cleared)})" if cleared else ""

    def _wait_for_change(self, editor: EditorPage, k: str, before: Outline, count: int) -> tuple[Outline, bool]:
        """사진은 사진이 든 컴포넌트가 count만큼 늘고 업로드 중 표시가 사라질 때까지 기다린다. 묶음 사진은 그 종류
        컴포넌트가 하나 늘어 사진이 count장 들거나, 본문 사진이 count장 늘(낱장으로 들어간 것) 때까지. (모양, 다 올렸는지)."""
        if k in B.GROUP_KINDS:
            deadline = time.monotonic() + self.config.imageTimeoutMs / 1000
            while time.monotonic() < deadline:
                now = editor.outline()
                group = now.last_of(k)
                made = now.loaded(k) > before.loaded(k) and group is not None and group.images >= count
                if (made or now.image_total() >= before.image_total() + count) and editor.uploading() == 0:
                    editor.settle()
                    return editor.outline(), True
                editor.page.wait_for_timeout(300)
            return editor.outline(), False
        if k == "image":
            deadline = time.monotonic() + self.config.imageTimeoutMs / 1000
            while time.monotonic() < deadline:
                if editor.outline().loaded("image") >= before.loaded("image") + count and editor.uploading() == 0:
                    editor.settle()
                    return editor.outline(), True
                editor.page.wait_for_timeout(300)
            return editor.outline(), False
        editor.settle()
        return editor.outline(), True

    def _insert_place(self, editor: EditorPage, block: dict, result: BlockResult) -> None:
        """장소 검색으로 지도를 넣는다. 맞는 곳이 없고 좌표가 있으면 지도에 핀을 놓고, 그것도 안 되면 그 자리에 이름과 주소를
        글로 넣는다."""
        name, address = B.place_target(block)
        if not name:
            result.skipped = "가게 이름이 없는 장소 블록"
            return
        watch = MapWatch(name, tuple(self._maps))
        try:
            self._insert_named_place(editor, block, address, watch, result)
        finally:
            if watch.confirmed:
                self._maps.append(name)

    def _insert_named_place(self, editor: EditorPage, block: dict, address: str, watch: MapWatch,
                            result: BlockResult) -> None:
        name = watch.name
        attempt = Attempt("PLACE_SEARCH", label("PLACE_SEARCH"))
        result.attempts.append(attempt)
        start = time.monotonic()
        listed = True
        try:
            attempt.caret_start = editor.caret().describe()
            self._note(editor, attempt, "넣기 전")
            watch.before = editor.outline()
            attempt.caret_move = editor.move_to_end_paragraph() + self._clear_formats(editor)
            attempt.caret_ready = editor.caret().describe()
            placed = editor.insert_place(name, address)
            if self.diagnose:
                attempt.diagnosis += ["검색 단계 " + st.diagnosis() for st in placed.stages]
            self._note(editor, attempt, "넣은 직후")
            result.detail, listed = placed.reason, placed.listed
            watch.confirmed = listed
            if placed.reason is None:
                self._wait_for_place(editor, watch)
                judge_place(attempt, block, watch, editor.outline())
                attempt.caret_after = editor.caret().describe()
                if not attempt.inserted:
                    result.detail = "장소를 골랐지만 본문에 지도가 생기지 않음"
        except PublishRefused as e:
            attempt.error = str(e)
            raise
        except (PlaywrightError, EditorError) as e:
            attempt.error = self._clean(e)
            result.detail = "장소 검색을 끝내지 못함"
            watch.confirmed = True
            attempt.inserted = self._place_arrived(editor, watch)
        finally:
            attempt.millis = int((time.monotonic() - start) * 1000)
        result.inserted = attempt.inserted
        closed = self._close_place_window(editor)
        if not result.inserted:
            if not closed:
                attempt.error = attempt.error or "장소 창을 닫지 못함"
            point = None if listed or not closed else B.place_point(block)
            left_ms = self.config.placeMaxMs - (time.monotonic() - start) * 1000
            pinned = point is not None and self._insert_pin(editor, block, point, watch, left_ms, result)
            if result.inserted:
                self._finish_pin(editor, address, result)
            else:
                self._insert_place_text(editor, address, watch, pinned, result)

    def _insert_pin(self, editor: EditorPage, block: dict, point: tuple[float, float], watch: MapWatch,
                    left_ms: float, result: BlockResult) -> bool:
        """지도에 핀을 놓아 본다. 들어갔으면 result.inserted가 True다. 돌려주는 값은 핀을 시도했는지. 한 장소에서 지도
        객체를 찾지 못했으면 그 글의 나머지 장소는 시도하지 않는다."""
        if self._no_pin_map or left_ms <= 0 or "PLACE_PIN" not in self.config.methods_for("place"):
            return False
        attempt = Attempt("PLACE_PIN", label("PLACE_PIN"))
        result.attempts.append(attempt)
        start = time.monotonic()
        try:
            editor.refocus_end()
            pin = editor.insert_pin(watch.name, point, min(left_ms, self.config.pinTimeoutMs))
            watch.confirmed = pin.confirmed
            self._no_pin_map = pin.map_missing
            if pin.step is None:
                self._wait_for_place(editor, watch)
            else:
                attempt.error = f"'{pin.step}'에서 멈춤: {clean(pin.error, self.secrets())}"
            self._close_place_window(editor)
            judge_place(attempt, block, watch, editor.outline())
            attempt.caret_after = editor.caret().describe()
        except PublishRefused as e:
            attempt.error = str(e)
            raise
        except (PlaywrightError, EditorError) as e:
            attempt.error = attempt.error or self._clean(e)
            watch.confirmed = True
            attempt.inserted = self._place_arrived(editor, watch)
        finally:
            attempt.millis = int((time.monotonic() - start) * 1000)
        result.inserted = attempt.inserted
        return True

    def _finish_pin(self, editor: EditorPage, address: str, result: BlockResult) -> None:
        """핀으로 넣은 지도 바로 아래에 리뷰의 주소를 글 한 줄로 넣는다."""
        result.notice, result.placed_as = PLACE_AS_PIN, ["place"]
        if not address:
            return
        try:
            editor.refocus_end()
        except (PlaywrightError, EditorError) as e:
            result.attempts[-1].error = result.attempts[-1].error or self._clean(e)
        if self._insert_with_methods(editor, B.place_address_block(address), "text", [], result):
            result.placed_as = ["place", "text"]
        else:
            result.warning = PLACE_ADDRESS_MISSING

    def _close_place_window(self, editor: EditorPage) -> bool:
        """장소 창이 남아 있으면 닫는다. 못 닫으면 기억해 두고 임시저장 전에 한 번 더 닫아 본다."""
        try:
            editor.close_place_window()
            self._window_stuck = False
        except (PlaywrightError, EditorError):
            self._window_stuck = True
        return not self._window_stuck

    def _wait_for_place(self, editor: EditorPage, watch: MapWatch) -> None:
        deadline = time.monotonic() + self.config.placeTimeoutMs / 1000
        while not watch.arrived(editor.outline()) and time.monotonic() < deadline:
            editor.page.wait_for_timeout(300)
        editor.settle()

    @staticmethod
    def _place_arrived(editor: EditorPage, watch: MapWatch) -> bool:
        """오류가 났어도 이 장소의 지도가 이미 들어갔는지. 들어갔으면 글로 또 넣지 않는다."""
        try:
            editor.settle()
            return watch.arrived(editor.outline())
        except PlaywrightError:
            return False

    def _insert_place_text(self, editor: EditorPage, address: str, watch: MapWatch, pinned: bool,
                           result: BlockResult) -> None:
        """이름과 주소를 글로 넣는다. 그 사이 이 장소의 지도가 늦게 나타났으면 방금 넣은 글만 지운다. 앞 장소의 지도이거나 어느
        것인지 모르면 글을 남긴다(post가 끝에 지도 수를 세어 알린다). 핀으로 넣은 지도(pinned)면 주소
        줄은 지도 아래에 다시 넣는다."""
        try:
            editor.refocus_end()
        except (PlaywrightError, EditorError) as e:
            result.attempts[-1].error = result.attempts[-1].error or self._clean(e)
        if self._place_arrived(editor, watch):
            result.inserted = True
            if pinned:
                self._finish_pin(editor, address, result)
            return
        result.placed_as = ["text"]
        result.inserted = self._insert_with_methods(editor, B.place_text_block(watch.name, address), "text", [], result)
        if not result.inserted:
            return
        result.notice = PLACE_AS_TEXT if address else PLACE_AS_NAME
        if not self._place_arrived(editor, watch):
            return
        if self._remove_place_text(editor, address, watch):
            result.placed_as = result.notice = None
            result.detail = "지도가 늦게 나타나 대신 넣은 글을 지움"
            if pinned:
                self._finish_pin(editor, address, result)
        else:
            result.notice, result.warning = None, PLACE_TWICE

    @staticmethod
    def _remove_place_text(editor: EditorPage, address: str, watch: MapWatch) -> bool:
        """방금 글로 넣은 이름과 주소를 지우고, 본문 글이 장소를 넣기 전과 같고 지도가 남아 있는지 본다."""
        try:
            if not editor.remove_lines(B.lines(B.place_text_block(watch.name, address))):
                return False
            after = editor.outline()
        except (PlaywrightError, EditorError):
            return False
        return after.lines() == watch.before.lines() and watch.arrived(after)

    def _insert_sponsor_code(self, editor: EditorPage, block: dict, result: BlockResult) -> None:
        """협찬 코드(거른 HTML)를 클립보드 text/html로 올려 끝 문단에서 Ctrl+V. 이미지·링크가 산 채로 들어갔는지 본다."""
        attempt = Attempt("CLIPBOARD_PASTE", label("CLIPBOARD_PASTE"))
        result.attempts.append(attempt)
        start = time.monotonic()
        try:
            attempt.caret_start = editor.caret().describe()
            self._note(editor, attempt, "넣기 전")
            before = len(editor.outline().components)
            attempt.caret_move = editor.start_new_paragraph()
            attempt.caret_ready = editor.caret().describe()
            editor.clipboard_paste(B.to_html(block), B.code_text(block))
            self._note(editor, attempt, "넣은 직후")
            deadline = time.monotonic() + self.config.imageTimeoutMs / 1000
            while True:
                judge_sponsor_code(attempt, block, before, editor.media())
                if (attempt.success and editor.uploading() == 0) or time.monotonic() >= deadline:
                    break
                editor.page.wait_for_timeout(300)
            editor.settle()
            judge_sponsor_code(attempt, block, before, editor.media())
            self._note(editor, attempt, "기다린 뒤")
            attempt.caret_after = editor.caret().describe()
            result.inserted = attempt.success
        except PublishRefused as e:
            attempt.error = str(e)
            raise
        except (PlaywrightError, EditorError) as e:
            attempt.error = self._clean(e)
            self._note(editor, attempt, "오류 뒤")
        finally:
            attempt.millis = int((time.monotonic() - start) * 1000)


def sponsor_code_reason(index: int, result: BlockResult) -> str:
    """멈춘 이유를 블록 번호와 어긋난 검사 이름으로 적는다. 주소·코드는 적지 않는다."""
    attempt = result.attempts[-1] if result.attempts else None
    wrong = [name for name, ok in (attempt.checks if attempt else {}).items() if not ok]
    detail = ", ".join(wrong) if wrong else (attempt.error if attempt and attempt.error else "이유를 알 수 없음")
    return f"{SPONSOR_CODE_FAILED}({index}번 블록 협찬 코드, 어긋난 검사: {detail}). 뒤 블록은 넣지 않고 임시저장도 하지 않았어요"


def normalize_url(url: str) -> str:
    """주소 비교용. scheme·host는 소문자, 빈 path는 /, 기본 포트(80·443)는 뺀다. path·query·fragment는 그대로 둔다."""
    try:
        parts = urlsplit(url.strip())
        host = (parts.hostname or "").lower()
        port = parts.port
    except ValueError:
        return url.strip()
    if not parts.scheme or not host:
        return url.strip()
    scheme = parts.scheme.lower()
    if ":" in host:
        host = f"[{host}]"
    if port and not (scheme == "http" and port == 80 or scheme == "https" and port == 443):
        host = f"{host}:{port}"
    userinfo = parts.netloc.rpartition("@")[0]
    if userinfo:
        host = f"{userinfo}@{host}"
    return urlunsplit((scheme, host, parts.path or "/", parts.query, parts.fragment))


def judge_sponsor_code(attempt: Attempt, block: dict, before: int, media: list[dict]) -> None:
    """협찬 코드를 넣은 뒤 판정. 새로 생긴 자리(넣기 전 마지막 컴포넌트부터)가 맨 위이고, 그 안에 이미지와 링크가
    있으며, 코드 속 이미지 주소(쿼리까지)와 링크 주소가 바뀌지 않았는지 본다. 보고서에는 주소를 남기지 않는다.
    """
    def non_empty(m: dict) -> bool:
        return bool(m.get("images") or m.get("links"))

    start = max(0, before - 1)
    added = media[start:]
    images = [src for m in added for src in m.get("images") or []]
    links = [href for m in added for href in m.get("links") or []]
    attempt.inserted = bool(images or links)
    attempt.checks["맨 위"] = not any(non_empty(m) for m in media[:start])
    attempt.checks["이미지"] = bool(images)
    attempt.checks["링크"] = bool(links)
    seen_images = {normalize_url(src) for src in images}
    seen_links = {normalize_url(href) for href in links}
    attempt.checks["이미지 주소 그대로"] = all(normalize_url(src) in seen_images for src in B.code_images(block))
    attempt.checks["링크 주소 그대로"] = all(normalize_url(href) in seen_links for href in B.code_links(block))
    attempt.success = all(attempt.checks.values())
    attempt.error = None if attempt.success else "협찬 코드의 이미지·링크가 그대로 들어가지 않음"


def judge(attempt: Attempt, block: dict, k: str, before: Outline, after: Outline, count: int = 1) -> None:
    """넣기 전후 모양으로 판정한다. 글은 끝에 그 줄들이 그대로 붙었는지, 사진·구분선·장소는 늘고 맨 끝에 있는지 본다.

    넣었는지(inserted)는 그 종류가 실제로 늘었는지로 본다. 캐럿을 옮기며 생긴 빈 문단은 넣은 것으로 치지 않는다.
    """
    if k in B.GROUP_KINDS:
        judge_group(attempt, k, before, after, count)
        return
    if k in ("image", "divider", "place"):
        attempt.inserted = after.count(k) > before.count(k)
        added = after.count(k) >= before.count(k) + max(1, count)
        attempt.checks["종류"] = added
        attempt.checks["위치"] = added and after.last_non_empty_type() == k
        attempt.success = attempt.checks["위치"]
        return
    expected = B.lines(block)
    now, old = after.lines(), before.lines()
    attempt.inserted = now != old
    joined_expected = " ".join(expected).strip()
    joined_new = " ".join(now[min(len(old), len(now)):]).strip()
    attempt.checks["글"] = joined_new.endswith(joined_expected)
    attempt.checks["줄바꿈"] = len(now) >= len(expected) and now[len(now) - len(expected):] == expected
    attempt.checks["종류"] = after.last_non_empty_type() == k
    attempt.success = attempt.checks["글"] and attempt.checks["종류"]
    wanted = B.formats(block)
    if wanted:
        attempt.checks["서식"] = wanted <= after.formats_from(len(before.components) - 1)
    if k in ("text", "quote", "heading"):
        found = after.trailing_marks(len(expected))
        wanted = B.mark_counts(block)
        if k == "heading":
            wanted["bold"] = wanted.get("bold", 0) + found.get("baseBold", 0)
        over = format_overflow(wanted, found)
        attempt.checks[OVERFLOW_CHECK] = not over
        if over:
            attempt.success = False
            attempt.error = OVERFLOW_ERROR + over


def judge_place(attempt: Attempt, block: dict, watch: MapWatch, after: Outline) -> None:
    """장소 판정. 늘어난 지도가 이 장소의 것으로 확인되지 않으면(앞 장소의 늦은 지도) 넣지 못한 것으로 본다."""
    judge(attempt, block, "place", watch.before, after, 1)
    if attempt.inserted and not watch.arrived(after):
        attempt.inserted = attempt.success = attempt.checks["종류"] = attempt.checks["위치"] = False


def judge_group(attempt: Attempt, k: str, before: Outline, after: Outline, count: int) -> None:
    """콜라주·슬라이드를 넣은 뒤 판정. 그 종류 컴포넌트가 늘고, 맨 끝에 있고, 사진이 블록의 사진 수만큼 들었는지 본다.

    넣었는지(inserted)는 본문 사진이 늘었는지로도 본다. 낱장으로 들어갔으면 넣은 것이지만 실패라 다음 방법으로
    다시 넣지 않고(사진이 겹치지 않게) 그 리뷰를 멈춘다.
    """
    name = B.GROUP_NAMES[k]
    group = after.last_of(k)
    attempt.inserted = after.count(k) > before.count(k) or after.image_total() > before.image_total()
    attempt.checks["종류"] = after.count(k) > before.count(k)
    attempt.checks["사진 수"] = attempt.checks["종류"] and group is not None and group.images == count
    attempt.checks["위치"] = attempt.checks["종류"] and after.last_non_empty_type() == k
    attempt.success = all(attempt.checks.values())
    if not attempt.success and attempt.error is None:
        if not attempt.checks["종류"]:
            attempt.error = f"{name} 컴포넌트가 생기지 않음"
        elif not attempt.checks["사진 수"]:
            attempt.error = f"{name}의 사진이 {group.images if group else 0}장(블록은 {count}장)"
        else:
            attempt.error = f"{name}가 본문 맨 끝에 있지 않음"


MARK_NAMES = {"bold": "굵게", "italic": "기울임", "underline": "밑줄", "strike": "취소선", "color": "글자색",
              "background": "배경색"}


def format_overflow_of(result: BlockResult) -> str:
    error = result.attempts[-1].error or ""
    return error[len(OVERFLOW_ERROR):] if error.startswith(OVERFLOW_ERROR) else error


def format_overflow(wanted: dict[str, int], found: dict[str, int]) -> str:
    """원본보다 그 서식이 걸린 글자가 많은 서식을 "굵게 +12자·글자색 +3자"처럼. 없으면 빈 문자열.

    원본에서 서식이 없는 글자가 에디터에서 그 서식이면(앞 블록의 굵게가 번지는 것) 그만큼 많아진다.
    """
    parts = [f"{label} +{found.get(name, 0) - wanted.get(name, 0)}자" for name, label in MARK_NAMES.items()
             if found.get(name, 0) > wanted.get(name, 0)]
    return "·".join(parts)
