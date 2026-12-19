"""진단 모드(--diagnose). 블록을 넣을 때마다 에디터 상태를 한 줄로 보고서에 남긴다.

남기는 것: 컴포넌트 종류·순서·선택 상태·글자 수·사진 수, 활성 요소와 selection이 있는 곳(태그·클래스 이름),
업로드 중 표시 개수, 보이는 팝업·레이어의 클래스 이름. 글 내용·블로그 아이디·쿠키·주소는 남기지 않는다.
"""

from __future__ import annotations

import re

SNAPSHOT_JS = """
(cfg) => {
  const safe = /^[A-Za-z][A-Za-z0-9_-]{0,60}$/;
  const cls = (el) => {
    if (!el || !el.classList) return '';
    return [...el.classList].filter((c) => safe.test(c)).slice(0, 4).join('.');
  };
  const tag = (el) => {
    if (!el || !el.tagName) return 'none';
    const c = cls(el);
    return el.tagName.toLowerCase() + (c ? '.' + c : '');
  };
  const typeOf = (c) => {
    for (const [name, k] of Object.entries(cfg.types)) if (c.classList.contains(k)) return name;
    return 'other';
  };
  const visible = (e) => e.getClientRects().length > 0;
  const comps = [...document.querySelectorAll(cfg.component)];
  const selectedOf = (c) => !!(cfg.selected && (c.matches(cfg.selected) || c.querySelector(cfg.selected)));
  const components = comps.map((c) => ({
    type: typeOf(c),
    selected: selectedOf(c),
    chars: (c.innerText || '').replace(/[\\s\\u200b]/g, '').length,
    images: c.querySelectorAll('img').length,
  }));
  const sel = getSelection();
  let selection = null;
  if (sel && sel.rangeCount > 0 && sel.anchorNode) {
    const node = sel.anchorNode.nodeType === 1 ? sel.anchorNode : sel.anchorNode.parentElement;
    const comp = node ? node.closest(cfg.component) : null;
    selection = {component: comp ? comps.indexOf(comp) : -1, node: tag(node),
                 inTitle: !!(node && node.closest(cfg.title)), collapsed: sel.isCollapsed};
  }
  const ae = document.activeElement;
  const layers = cfg.layers ? [...document.querySelectorAll(cfg.layers)].filter(visible).map(tag).slice(0, 4) : [];
  const uploading = cfg.uploading ? [...document.querySelectorAll(cfg.uploading)].filter(visible).length : 0;
  return {components, selection, active: tag(ae), focused: document.hasFocus(), uploading, layers};
}
"""

_SAFE_TAG = re.compile(r"^[a-z0-9-]+(\.[A-Za-z][A-Za-z0-9_-]{0,60})*$")


def _tag(value) -> str:
    text = str(value or "none")
    return text if _SAFE_TAG.match(text) else "?"


def describe(raw) -> str:
    """스냅샷 하나를 한 줄로. *는 선택된 컴포넌트, 괄호는 글자 수(사진은 사진 수)."""
    raw = raw or {}
    parts = []
    for c in raw.get("components") or []:
        kind = str(c.get("type") or "?")
        size = f"img{int(c.get('images') or 0)}" if kind == "image" else str(int(c.get("chars") or 0))
        parts.append(f"{kind}({size}){'*' if c.get('selected') else ''}")
    line = "컴포넌트 [" + " ".join(parts) + "]"
    sel = raw.get("selection")
    if sel:
        where = "제목" if sel.get("inTitle") else (
            f"{int(sel.get('component'))}번" if int(sel.get("component", -1)) >= 0 else "본문 밖")
        line += f" | 선택 {where} {_tag(sel.get('node'))}{'' if sel.get('collapsed') else ' 범위'}"
    else:
        line += " | 선택 없음"
    line += f" | 활성 {_tag(raw.get('active'))}{'' if raw.get('focused') else '(포커스 없음)'}"
    line += f" | 업로드 {int(raw.get('uploading') or 0)}"
    layers = [_tag(x) for x in raw.get("layers") or []]
    if layers:
        line += " | 레이어 " + ", ".join(layers)
    return line
