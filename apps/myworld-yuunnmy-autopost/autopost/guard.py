"""발행 안전장치. 앱의 모든 클릭과 키 입력이 이곳을 지난다.

누르거나 키를 보내기 전에 대상(과 그것을 감싼 버튼·링크)의 글자와 속성에 "발행"이나 "publish"가
있으면 PublishRefused로 멈춘다. 앱은 임시저장 버튼만 누르고 발행은 절대 누르지 않는다.
"""

from __future__ import annotations

from typing import Any, Iterable, Mapping

FORBIDDEN_WORDS = ("발행", "publish")


class PublishRefused(Exception):
    """발행으로 보이는 대상을 누르려 해서 멈춤."""


def contains_forbidden(value: str | None) -> bool:
    if not value or not value.strip():
        return False
    lower = value.lower()
    return any(word in lower for word in FORBIDDEN_WORDS)


def check(purpose: str, text: str | None, attributes: Mapping[str, Any] | None) -> None:
    """purpose는 무엇을 누르려 했는지(고정 이름, 글 내용이 아님)."""
    if contains_forbidden(text):
        raise PublishRefused(f"발행으로 보이는 대상이라 누르지 않음: {purpose} (글자)")
    for key, value in (attributes or {}).items():
        if contains_forbidden(str(key)) or contains_forbidden(None if value is None else str(value)):
            raise PublishRefused(f"발행으로 보이는 대상이라 누르지 않음: {purpose} (속성 {key})")


# 대상 자신과 가장 가까운 버튼·링크의 글자·속성. 본문 편집 칸(contenteditable) 안의 글은 버튼이 아니므로 보지 않는다
# (리뷰 글에 "발행"이라는 낱말이 있어도 끝 문단을 누를 수 있게).
DESCRIBE_TARGET = """
el => {
  const pick = (node) => {
    const attrs = {};
    if (!node || !node.attributes) return {text: '', attrs};
    for (const at of node.attributes) attrs[at.name] = at.value;
    const text = [node.innerText || '', node.textContent || '', node.value || ''].join(' ');
    return {text, attrs};
  };
  const owner = el.closest ? el.closest('button, a, [role=button], input[type=submit], input[type=button]') : null;
  if (!owner && el.isContentEditable) return null;
  const self = pick(el);
  const up = owner && owner !== el ? pick(owner) : {text: '', attrs: {}};
  const attrs = {};
  for (const [k, v] of Object.entries(self.attrs)) attrs[k] = v;
  for (const [k, v] of Object.entries(up.attrs)) attrs['owner.' + k] = v;
  return {text: self.text + ' ' + up.text, attrs};
}
"""

# 키는 포커스 있는 요소로 간다. 포커스가 발행 버튼에 있으면 Enter가 발행이 되므로 먼저 본다.
# activeElement가 iframe이면(장소 검색 창, 네이버가 띄우는 다른 레이어) 같은 출처일 때 그 안으로 내려간다.
# 다른 출처라 내려갈 수 없는 프레임은 guard_focus가 페이지의 모든 프레임을 따로 보므로 거기서 걸린다.
DESCRIBE_ACTIVE = """
() => {
  let doc = document;
  let el = doc.activeElement;
  for (let depth = 0; el && depth < 10 && (el.tagName === 'IFRAME' || el.tagName === 'FRAME'); depth++) {
    let inner = null;
    try { inner = el.contentDocument; } catch (e) { inner = null; }
    if (!inner) return null;
    doc = inner;
    el = doc.activeElement;
  }
  if (!el || el === doc.body || el.isContentEditable) return null;
  const owner = el.closest('button, a, [role=button], input[type=submit], input[type=button]');
  if (!owner) return null;
  const attrs = {};
  for (const at of owner.attributes) attrs[at.name] = at.value;
  return {text: [owner.innerText || '', owner.textContent || '', owner.value || ''].join(' '), attrs};
}
"""


def _check_described(described: Any, purpose: str) -> None:
    if not isinstance(described, dict):
        return
    check(purpose, str(described.get("text") or ""), described.get("attrs") or {})


def guard(locator, purpose: str) -> None:
    _check_described(locator.evaluate(DESCRIBE_TARGET), purpose)


def click(locator, purpose: str) -> None:
    guard(locator, purpose)
    locator.click()


def press_on(locator, purpose: str, key: str) -> None:
    """그 요소에 포커스를 두고 키를 보낸다(페이지 키보드는 포커스가 다른 데 가 있으면 엉뚱한 곳에 간다)."""
    guard(locator, purpose)
    locator.press(key)


def guard_focus(frames: Iterable, purpose: str) -> None:
    """frames는 페이지의 살아 있는 프레임 모두(EditorPage.focus_frames). 어느 프레임에 포커스가 있어도 본다."""
    for frame in frames:
        if frame.is_detached():
            continue
        try:
            described = frame.evaluate(DESCRIBE_ACTIVE)
        except Exception:
            if frame.is_detached():
                continue
            described = frame.evaluate(DESCRIBE_ACTIVE)
        _check_described(described, purpose)


def press(page, frames: Iterable, key: str) -> None:
    guard_focus(list(frames), f"키 {key}")
    page.keyboard.press(key)


def insert_text(page, frames: Iterable, text: str) -> None:
    guard_focus(list(frames), "글자 입력")
    page.keyboard.insert_text(text)


def fill(locator, purpose: str, text: str) -> None:
    """검색 칸 같은 입력 칸에 글자를 넣는다. 칸 자신과 감싼 버튼을 먼저 본다."""
    guard(locator, purpose)
    locator.fill(text)
