"""글쓰기 창 하나. 에디터가 든 프레임(네이버는 mainFrame iframe 안)을 찾고, 넣기 방법마다 필요한 동작을 한다.

클릭·키는 모두 guard를 지난다.
"""

from __future__ import annotations

import base64
import re
import time
from pathlib import Path

from playwright.sync_api import Error as PlaywrightError

from autopost import guard
from autopost.blocks import same_place_name
from autopost.config import EditorConfig
from autopost.outline import Outline


class EditorError(Exception):
    """에디터에서 찾거나 하지 못한 일. 문구는 고정이고 글 내용·주소가 없다."""


OUTLINE_JS = """
(cfg) => {
  const clean = (s) => (s || '').replace(/\\u200b/g, '').replace(/\\u00a0/g, ' ');
  return [...document.querySelectorAll(cfg.component)].map((c) => {
    let type = 'other';
    for (const [name, cls] of Object.entries(cfg.types)) {
      if (c.classList.contains(cls)) { type = name; break; }
    }
    const ps = [...c.querySelectorAll(cfg.paragraph)];
    const formats = new Set();
    for (const p of ps) {
      const cs = getComputedStyle(p);
      if (['center', 'right', 'justify'].includes(cs.textAlign)) formats.add('align:' + cs.textAlign);
      if (parseInt(cs.fontWeight, 10) >= 600) formats.add('bold');
      for (const el of p.querySelectorAll('*')) {
        const s = getComputedStyle(el);
        if (parseInt(s.fontWeight, 10) >= 600) formats.add('bold');
        if (s.color !== cs.color) formats.add('color');
      }
    }
    return {type, paragraphs: ps.map((p) => clean(p.innerText)), images: c.querySelectorAll('img').length,
            formats: [...formats].sort()};
  });
}
"""

CLIPBOARD_WRITE_JS = """
async ({html, text}) => {
  await navigator.clipboard.write([new ClipboardItem({
    'text/html': new Blob([html], {type: 'text/html'}),
    'text/plain': new Blob([text], {type: 'text/plain'})
  })]);
}
"""

PASTE_EVENT_JS = """
({html, text, fileBase64, fileName, fileType}) => {
  const dt = new DataTransfer();
  if (fileBase64) {
    const bin = atob(fileBase64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    dt.items.add(new File([bytes], fileName, {type: fileType}));
  } else {
    dt.setData('text/html', html);
    dt.setData('text/plain', text);
  }
  const sel = getSelection();
  let target = document.activeElement || document.body;
  if (sel && sel.anchorNode) {
    target = sel.anchorNode.nodeType === 1 ? sel.anchorNode : sel.anchorNode.parentElement;
  }
  target.dispatchEvent(new ClipboardEvent('paste', {clipboardData: dt, bubbles: true, cancelable: true}));
}
"""

BODY_TEXT_JS = "() => document.body ? document.body.innerText : ''"

CONTENT_TYPES = {".png": "image/png", ".webp": "image/webp", ".heic": "image/heic", ".gif": "image/gif"}


class EditorPage:
    def __init__(self, page, frame, config: EditorConfig):
        self.page = page
        self.frame = frame
        self.config = config

    @staticmethod
    def open(page, config: EditorConfig, url: str) -> "EditorPage":
        page.set_default_timeout(config.actionTimeoutMs)
        page.goto(url, timeout=config.editorTimeoutMs)
        deadline = time.monotonic() + config.editorTimeoutMs / 1000
        while time.monotonic() < deadline:
            for candidate in page.frames:
                try:
                    if not candidate.is_detached() and candidate.locator(config.title).count() > 0:
                        return EditorPage(page, candidate, config)
                except PlaywrightError:
                    continue
            page.wait_for_timeout(500)
        raise EditorError("글쓰기 에디터(제목 칸)를 찾지 못했습니다.")

    def settle(self, ms: int | None = None) -> None:
        self.page.wait_for_timeout(self.config.settleMs if ms is None else ms)

    def focus_frames(self) -> list:
        frames = [self.page.main_frame]
        if self.frame != self.page.main_frame:
            frames.append(self.frame)
        return frames

    def _live_frames(self):
        return [f for f in self.page.frames if not f.is_detached()]

    def dismiss_popups(self) -> int:
        """이어 쓰기·도움말 같은 팝업을 닫는다. 닫은 개수."""
        closed = 0
        for selector in self.config.popupCloseButtons:
            for f in self._live_frames():
                button = f.locator(selector).first
                if button.count() > 0 and button.is_visible():
                    guard.click(button, "팝업 닫기")
                    self.page.wait_for_timeout(300)
                    closed += 1
        return closed

    def type_title(self, title: str) -> None:
        guard.click(self.frame.locator(self.config.title).first, "제목 칸")
        guard.insert_text(self.page, self.focus_frames(), title)

    def title_text(self) -> str:
        return self.frame.locator(self.config.title).first.inner_text().replace("​", "").strip()

    def outline(self) -> Outline:
        return Outline.from_raw(self.frame.evaluate(OUTLINE_JS, {
            "component": self.config.component,
            "paragraph": self.config.paragraph,
            "types": self.config.componentTypes,
        }))

    def focus_end(self) -> None:
        """본문 맨 끝에 캐럿을 둔다. 마지막이 글 컴포넌트가 아니면 그 컴포넌트를 고르고 아래로 내린다."""
        components = self.frame.locator(self.config.component)
        count = components.count()
        if count == 0:
            return
        last = components.nth(count - 1)
        shape = self.outline().components
        if shape and shape[-1].type == "text":
            guard.click(last.locator(self.config.paragraph).last, "본문 마지막 문단")
            guard.press(self.page, self.focus_frames(), "End")
            return
        guard.click(last, "본문 마지막 컴포넌트")
        guard.press(self.page, self.focus_frames(), "ArrowDown")

    def start_new_paragraph(self) -> None:
        """끝에 캐럿을 두고, 마지막 문단에 글이 있으면 새 문단을 연다."""
        self.focus_end()
        components = self.outline().components
        if not components:
            return
        last = components[-1]
        if last.type != "text" or (last.paragraphs and last.paragraphs[-1].strip()):
            guard.press(self.page, self.focus_frames(), "Enter")

    def clipboard_paste(self, html: str, text: str) -> None:
        """Windows 클립보드를 덮어쓴다(화면 안내: 동작 중에는 마우스·키보드를 건드리지 않는다)."""
        self.page.bring_to_front()
        arg = {"html": html, "text": text}
        try:
            self.page.main_frame.evaluate(CLIPBOARD_WRITE_JS, arg)
        except PlaywrightError:
            self.frame.evaluate(CLIPBOARD_WRITE_JS, arg)
        guard.press(self.page, self.focus_frames(), "ControlOrMeta+V")

    def paste_event(self, html: str, text: str) -> None:
        guard.guard_focus(self.focus_frames(), "paste 이벤트")
        self.frame.evaluate(PASTE_EVENT_JS, {"html": html, "text": text, "fileBase64": "", "fileName": "", "fileType": ""})

    def paste_image_event(self, photo: Path) -> None:
        guard.guard_focus(self.focus_frames(), "사진 paste 이벤트")
        content_type = CONTENT_TYPES.get(photo.suffix.lower(), "image/jpeg")
        data = base64.b64encode(photo.read_bytes()).decode("ascii")
        self.frame.evaluate(PASTE_EVENT_JS, {"html": "", "text": "", "fileBase64": data,
                                             "fileName": photo.name, "fileType": content_type})

    def type_paragraphs(self, paragraphs: list[list[str]]) -> None:
        for p, lines in enumerate(paragraphs):
            if p > 0:
                guard.press(self.page, self.focus_frames(), "Enter")
            for i, line in enumerate(lines):
                if i > 0:
                    guard.press(self.page, self.focus_frames(), "Shift+Enter")
                guard.insert_text(self.page, self.focus_frames(), line)

    def click_divider_button(self) -> None:
        guard.click(self.frame.locator(self.config.dividerButton).first, "구분선 버튼")

    def insert_quote_with_button(self, text: str) -> None:
        guard.click(self.frame.locator(self.config.quoteButton).first, "인용구 버튼")
        self.page.wait_for_timeout(300)
        guard.insert_text(self.page, self.focus_frames(), text)

    def choose_files_with_image_button(self, photos: list[Path]) -> None:
        with self.page.expect_file_chooser(timeout=10_000) as chooser:
            guard.click(self.frame.locator(self.config.imageButton).first, "사진 버튼")
        chooser.value.set_files([str(p) for p in photos])

    def set_file_input(self, photos: list[Path]) -> None:
        self.frame.locator(self.config.fileInput).first.set_input_files([str(p) for p in photos], timeout=5_000)

    def _find_in_frames(self, selector: str):
        for f in self._live_frames():
            try:
                loc = f.locator(selector)
                if loc.count() > 0 and loc.first.is_visible():
                    return loc
            except PlaywrightError:
                continue
        return None

    def _wait_for(self, selector: str, timeout_ms: int):
        deadline = time.monotonic() + timeout_ms / 1000
        while time.monotonic() < deadline:
            found = self._find_in_frames(selector)
            if found is not None:
                return found
            self.page.wait_for_timeout(250)
        return None

    def insert_place(self, name: str, query: str) -> str | None:
        """장소 버튼 → 검색 → 첫 결과 이름이 name과 같을 때만 넣는다. 넣지 않았으면 이유를 돌려준다."""
        cfg = self.config
        guard.click(self.frame.locator(cfg.placeButton).first, "장소 버튼")
        search = self._wait_for(cfg.placeSearchInput, cfg.placeTimeoutMs)
        if search is None:
            raise EditorError("장소 검색 칸을 찾지 못했습니다.")
        guard.fill(search.first, "장소 검색 칸", query)
        guard.press(self.page, self.focus_frames(), "Enter")
        results = self._wait_for(cfg.placeResult, cfg.placeTimeoutMs)
        if results is None:
            self._cancel_place()
            return "장소 검색 결과가 없어 건너뜀"
        first = results.first
        name_loc = first.locator(cfg.placeResultName).first
        found = name_loc.inner_text() if name_loc.count() > 0 else first.inner_text()
        if not same_place_name(name, found):
            self._cancel_place()
            return "첫 검색 결과의 이름이 가게 이름과 달라 건너뜀"
        add = first.locator(cfg.placeAddButton).first
        if add.count() == 0:
            add_any = self._find_in_frames(cfg.placeAddButton)
            if add_any is None:
                self._cancel_place()
                raise EditorError("장소 추가 버튼을 찾지 못했습니다.")
            add = add_any.first
        guard.click(add, "장소 추가 버튼")
        self.page.wait_for_timeout(300)
        confirm = self._find_in_frames(cfg.placeConfirmButton)
        if confirm is not None:
            guard.click(confirm.first, "장소 확인 버튼")
        return None

    def _cancel_place(self) -> None:
        cancel = self._find_in_frames(self.config.placeCancelButton)
        if cancel is not None:
            guard.click(cancel.first, "장소 창 닫기")
        else:
            guard.press(self.page, self.focus_frames(), "Escape")
        self.page.wait_for_timeout(300)

    def click_save(self) -> None:
        """임시저장 버튼을 찾아 누른다. 어느 프레임에도 없으면 EditorError."""
        for f in self._live_frames():
            button = f.locator(self.config.saveButton).first
            if button.count() > 0:
                guard.click(button, "임시저장 버튼")
                return
        raise EditorError("임시저장 버튼을 찾지 못했습니다.")

    def count_save_confirm(self) -> int:
        """모든 프레임 글자에서 저장 확인 문구가 몇 번 보이는지. 누르기 전후를 비교한다."""
        pattern = re.compile(self.config.saveConfirmPattern)
        total = 0
        for f in self._live_frames():
            try:
                total += len(pattern.findall(str(f.evaluate(BODY_TEXT_JS))))
            except PlaywrightError:
                continue
        return total

    def save(self) -> bool:
        before = self.count_save_confirm()
        self.click_save()
        deadline = time.monotonic() + self.config.saveTimeoutMs / 1000
        while time.monotonic() < deadline:
            if self.count_save_confirm() > before:
                return True
            self.page.wait_for_timeout(300)
        return False
