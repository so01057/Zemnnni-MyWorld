"""글쓰기 창 하나. 에디터가 든 프레임(네이버는 mainFrame iframe 안)을 찾고, 넣기 방법마다 필요한 동작을 한다.

클릭·키는 모두 guard를 지난다.
"""

from __future__ import annotations

import base64
import re
import time
from dataclasses import dataclass
from pathlib import Path
from urllib.parse import parse_qs, urlsplit

from playwright.sync_api import Error as PlaywrightError

from autopost import guard
from autopost.blocks import (GROUP_NAMES, PlaceStage, closest_place, distance_m, pick_place, place_add_failed_reason,
                             place_candidate_shapes, place_not_found_reason, place_queries, place_results_related)
from autopost.config import EditorConfig
from autopost.diagnose import SNAPSHOT_JS, describe
from autopost.outline import Outline


class EditorError(Exception):
    """에디터에서 찾거나 하지 못한 일. 문구는 고정이고 글 내용·주소가 없다."""


OUTLINE_JS = """
(cfg) => {
  const clean = (s) => (s || '').replace(/\\u200b/g, '').replace(/\\u00a0/g, ' ');
  const clear = (b) => !b || b === 'transparent' || /^rgba\\(.*,\\s*0\\)$/.test(b);
  // 문단의 인라인 서식마다 그 서식이 걸린 글자 수(공백 빼고, 코드 포인트 단위라 blocks.mark_counts와 같다). 문단 자체의 굵기·색과 다른 글자만 센다.
  // 굵은 글자 가운데 b·strong·인라인 font-weight 밖의 글자(에디터 스타일로 굵은 글자)는 baseBold로도 센다.
  const marksOf = (p) => {
    const out = {bold: 0, italic: 0, underline: 0, strike: 0, color: 0, background: 0, baseBold: 0};
    const ps = getComputedStyle(p);
    const base = parseInt(ps.fontWeight, 10) >= 600;
    const walker = document.createTreeWalker(p, NodeFilter.SHOW_TEXT);
    for (let t = walker.nextNode(); t; t = walker.nextNode()) {
      const el = t.parentElement;
      if (!el || (cfg.placeholder && el.closest(cfg.placeholder))) continue;
      const n = [...clean(t.textContent).replace(/\\s/g, '')].length;
      if (!n) continue;
      const s = getComputedStyle(el);
      if (!base && parseInt(s.fontWeight, 10) >= 600) {
        out.bold += n;
        let tagged = false;
        for (let e = el; e && e !== p; e = e.parentElement) {
          if (/^(B|STRONG)$/.test(e.tagName) || (e.style && e.style.fontWeight)) { tagged = true; break; }
        }
        if (!tagged) out.baseBold += n;
      }
      if (s.fontStyle !== ps.fontStyle) out.italic += n;
      if (s.color !== ps.color) out.color += n;
      let underline = false, strike = false, background = false;
      for (let e = el; e && e !== p; e = e.parentElement) {
        const es = getComputedStyle(e);
        const line = es.textDecorationLine || '';
        underline = underline || line.includes('underline');
        strike = strike || line.includes('line-through');
        background = background || !clear(es.backgroundColor);
      }
      if (underline) out.underline += n;
      if (strike) out.strike += n;
      if (background) out.background += n;
    }
    return out;
  };
  // 지도 카드 안의 글을 요소마다 하나씩. 지도 이름이 어느 요소에 있든 찾는다.
  const textsOf = (c) => [...c.querySelectorAll('*')]
    .map((e) => clean([...e.childNodes].filter((n) => n.nodeType === 3).map((n) => n.textContent).join('')).trim())
    .filter(Boolean);
  return [...document.querySelectorAll(cfg.component)].map((c) => {
    let type = 'other';
    for (const [name, cls] of Object.entries(cfg.types)) {
      if (c.classList.contains(cls)) { type = name; break; }
    }
    const ps = [...c.querySelectorAll(cfg.paragraph)];
    const textOf = (p) => {
      if (!cfg.placeholder || !p.querySelector(cfg.placeholder)) return p.innerText;
      const copy = p.cloneNode(true);
      copy.querySelectorAll(cfg.placeholder).forEach((e) => e.remove());
      return copy.textContent;
    };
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
    return {type, paragraphs: ps.map((p) => clean(textOf(p))), images: c.querySelectorAll('img').length,
            formats: [...formats].sort(), marks: ps.map(marksOf), texts: type === 'place' ? textsOf(c) : []};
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

# 컴포넌트마다 이미지 주소와 링크 주소. 협찬 코드를 넣은 뒤 이미지·링크가 산 채로 들어갔는지 본다.
# 네이버 에디터는 사진에 건 링크를 DOM(a[href])에 두지 않고 문서 데이터(SmartEditor 편집기의 getDocumentData(),
# 사진 컴포넌트의 src·link)에만 둔다(2026-12-20 시험 블로그에서 확인). 그 데이터가 있으면 그것을, 없으면(가짜 에디터)
# DOM의 img[src]·a[href]·data-linkdata를 본다. 임시저장은 이 문서 데이터를 저장한다.
MEDIA_JS = """
(cfg) => {
  const collect = (node, out) => {
    if (Array.isArray(node)) { node.forEach((n) => collect(n, out)); return out; }
    if (!node || typeof node !== 'object') return out;
    for (const [k, v] of Object.entries(node)) {
      if (k === 'src' && typeof v === 'string' && v) out.images.push(v);
      else if (k === 'link' && typeof v === 'string' && v) out.links.push(v);
      else if (k === 'link' && v && typeof v.url === 'string' && v.url) out.links.push(v.url);
      else if (v && typeof v === 'object') collect(v, out);
    }
    return out;
  };
  try {
    const editors = (window.SmartEditor && window.SmartEditor._editors) || {};
    for (const ed of Object.values(editors)) {
      if (!ed || typeof ed.getDocumentData !== 'function') continue;
      const data = ed.getDocumentData();
      const doc = data && (data.document || data);
      const comps = doc && doc.components;
      if (!Array.isArray(comps)) continue;
      return comps.filter((c) => c && c['@ctype'] !== 'documentTitle')
                  .map((c) => collect(c, {images: [], links: [], from: 'document'}));
    }
  } catch (err) {
    console.warn('[autopost] document data', err && err.name);
  }
  return [...document.querySelectorAll(cfg.component)].map((c) => {
    const links = [...c.querySelectorAll('a[href]')].map((a) => a.getAttribute('href'));
    for (const e of [c, ...c.querySelectorAll('[data-linkdata]')]) {
      let data = null;
      try { data = JSON.parse(e.getAttribute('data-linkdata') || 'null'); } catch (err) { data = null; }
      if (data && typeof data.link === 'string' && data.link) links.push(data.link);
    }
    return {images: [...c.querySelectorAll('img')].map((i) => i.getAttribute('src') || ''), links, from: 'dom'};
  });
}
"""

BODY_TEXT_JS = "() => document.body ? document.body.innerText : ''"

CARET_JS = """
(cfg) => {
  const comps = [...document.querySelectorAll(cfg.component)];
  const typeOf = (c) => {
    for (const [name, cls] of Object.entries(cfg.types)) if (c.classList.contains(cls)) return name;
    return 'other';
  };
  const lastOf = (c) => c === comps[comps.length - 1];
  const drawn = cfg.caret ? [...document.querySelectorAll(cfg.caret)].find((e) => e.getBoundingClientRect().height > 0) : null;
  if (drawn) {
    const r = drawn.getBoundingClientRect();
    const y = r.top + r.height / 2;
    const inside = (el) => { const b = el.getBoundingClientRect(); return y >= b.top && y <= b.bottom; };
    const title = document.querySelector(cfg.title);
    if (title && inside(title)) return {where: 'title'};
    const c = comps.find(inside);
    if (c) return {where: 'caret', type: typeOf(c), last: lastOf(c)};
  }
  if (cfg.selected) {
    const picked = comps.find((c) => c.matches(cfg.selected) || c.querySelector(cfg.selected));
    if (picked) return {where: 'selected', type: typeOf(picked), last: lastOf(picked)};
  }
  const sel = getSelection();
  if (!sel || sel.rangeCount === 0 || !sel.anchorNode) return {where: 'none'};
  const node = sel.anchorNode.nodeType === 1 ? sel.anchorNode : sel.anchorNode.parentElement;
  if (!node) return {where: 'none'};
  if (node.closest(cfg.title)) return {where: 'title'};
  const c = node.closest(cfg.component);
  if (!c) return {where: 'none'};
  return {where: 'caret', type: typeOf(c), last: lastOf(c)};
}
"""

# 대표사진(T-40dc). 네이버 문서 데이터(getDocumentData)의 사진마다 fileName·represent·id가 있고, id가 DOM 사진 단위의 id다
# (2026-12-23 시험 블로그에서 확인: 낱장·콜라주·슬라이드 모두 같은 모양). 문서 데이터가 없으면(가짜 에디터) img alt가
# 파일 이름인 사진의 단위를 찾는다. 찾은 단위에 표시(data-autopost-cover)를 달아 Playwright가 누를 수 있게 한다.
# 협찬 코드 이미지는 파일 이름이 없어(붙여 넣은 외부 이미지) 맞지 않는다. 돌려주는 값: {found, represent, button}.
COVER_JS = """
(cfg) => {
  const MARK = 'data-autopost-cover';
  document.querySelectorAll('[' + MARK + ']').forEach((e) => e.removeAttribute(MARK));
  let unit = null, represent = null;
  try {
    const editors = (window.SmartEditor && window.SmartEditor._editors) || {};
    for (const ed of Object.values(editors)) {
      if (!ed || typeof ed.getDocumentData !== 'function') continue;
      const data = ed.getDocumentData();
      const doc = data && (data.document || data);
      let hit = null;
      const walk = (n) => {
        if (hit || !n || typeof n !== 'object') return;
        if (Array.isArray(n)) { n.forEach(walk); return; }
        if (n['@ctype'] === 'image' && n.fileName === cfg.file) { hit = n; return; }
        for (const v of Object.values(n)) if (v && typeof v === 'object') walk(v);
      };
      walk(doc && doc.components);
      if (hit) {
        represent = hit.represent === true;
        unit = hit.id ? document.getElementById(hit.id) : null;
        if (!unit) return {found: true, represent, button: 'none', unit: false};
      }
      break;
    }
  } catch (err) {
    console.warn('[autopost] cover document data', err && err.name);
  }
  if (!unit) {
    const img = [...document.querySelectorAll(cfg.component + ' img')].find((i) => i.getAttribute('alt') === cfg.file);
    unit = img ? (img.closest(cfg.unit) || img.parentElement) : null;
  }
  if (!unit) return {found: represent !== null, represent, button: 'none', unit: false};
  unit.setAttribute(MARK, '1');
  const button = unit.querySelector(cfg.button);
  return {found: true, represent, unit: true,
          button: button ? (button.matches(cfg.active) ? 'on' : 'off') : 'none'};
}
"""

COVER_UNIT = "[data-autopost-cover]"
COVER_TRIES = 3

# 네이버가 본문에서 읽은 해시태그(SmartEditor getTags, 발행 창의 태그가 이것). 2026-12-23 시험 블로그에서 붙여넣기·키 입력
# 모두 본문 `#낱말`을 태그로 읽는 것을 확인했다. 그 함수가 없는 에디터면 null.
TAGS_JS = """
() => {
  try {
    const editors = (window.SmartEditor && window.SmartEditor._editors) || {};
    for (const ed of Object.values(editors)) {
      if (!ed || typeof ed.getTags !== 'function') continue;
      const tags = ed.getTags();
      return Array.isArray(tags) ? tags.map(String) : null;
    }
  } catch (err) {
    console.warn('[autopost] tags', err && err.name);
  }
  return null;
}
"""

# 마지막 컴포넌트의 index번째 문단부터 끝까지 비었고 캐럿이 그 문단에 있는지. 네이버는 캐럿을 SVG로 그리므로 보이면 그 자리로 본다.
CARET_IN_EMPTY_JS = r"""
(cfg) => {
  const comps = [...document.querySelectorAll(cfg.component)];
  const last = comps[comps.length - 1];
  const ps = last ? [...last.querySelectorAll(cfg.paragraph)].slice(cfg.index) : [];
  if (!ps.length || ps.some((p) => p.innerText.replace(/\u200b/g, '').trim())) return false;
  const drawn = cfg.caret ? [...document.querySelectorAll(cfg.caret)].find((e) => e.getBoundingClientRect().height > 0) : null;
  if (drawn) {
    const c = drawn.getBoundingClientRect(), box = ps[0].getBoundingClientRect();
    const y = c.top + c.height / 2;
    return y >= box.top && y <= box.bottom;
  }
  const sel = getSelection();
  return !!sel && sel.isCollapsed && !!sel.anchorNode && ps[0].contains(sel.anchorNode);
}
"""

# 본문에서 줄들이 lines와 같은 이어진 문단(한 컴포넌트 안, 맨 뒤 것)에 0부터 번호 표시를 달고 문단 수를 돌려준다. 네이버는
# <br>로 이은 한 문단을 두 문단으로 나누기도 해서 문단 수는 보지 않는다. 없으면 0.
MARK_LINES_JS = r"""
(cfg) => {
  const MARK = 'data-autopost-remove';
  document.querySelectorAll('[' + MARK + ']').forEach((e) => e.removeAttribute(MARK));
  const linesOf = (p) => p.innerText.replace(/\u200b/g, '').split('\n').map((l) => l.replace(/\s+/g, ' ').trim()).filter(Boolean);
  const want = cfg.lines.join('\n');
  for (const c of [...document.querySelectorAll(cfg.component)].reverse()) {
    const ps = [...c.querySelectorAll(cfg.paragraph)];
    for (let last = ps.length - 1; last >= 0; last--) {
      let got = [];
      for (let first = last; first >= 0 && got.length < cfg.lines.length; first--) {
        const lines = linesOf(ps[first]);
        if (!lines.length) break;
        got = [...lines, ...got];
        if (got.join('\n') !== want) continue;
        ps.slice(first, last + 1).forEach((p, n) => p.setAttribute(MARK, String(n)));
        return last - first + 1;
      }
    }
  }
  return 0;
}
"""

# 이름 100자와 주소 200자가 접히는 줄 수보다 넉넉한 되풀이 한도.
REMOVE_LINES_MAX = 20

# 문단의 첫 글자 줄 한가운데(문단 왼쪽 위에서 잰 자리). 글이 없으면 null.
TEXT_POINT_JS = """
(p) => {
  p.scrollIntoView({block: 'center'});
  let text = null;
  const walker = document.createTreeWalker(p, NodeFilter.SHOW_TEXT);
  for (let t = walker.nextNode(); t && !text; t = walker.nextNode()) {
    if (!t.textContent.replace(/[\\s\\u200b]/g, '')) continue;
    const range = document.createRange();
    range.selectNodeContents(t);
    text = [...range.getClientRects()].find((r) => r.width > 0 && r.height > 0);
  }
  const box = p.getBoundingClientRect();
  return text ? {x: text.left + text.width / 2 - box.left, y: text.top + text.height / 2 - box.top} : null;
}
"""

VISIBLE_COUNT_JS = """
(selector) => [...document.querySelectorAll(selector)].filter((e) => e.getClientRects().length > 0).length
"""

BELOW_LAST_JS = """
({component, offset}) => {
  const comps = [...document.querySelectorAll(component)];
  const last = comps[comps.length - 1];
  if (!last) return {el: null};
  last.scrollIntoView({block: 'center'});
  const r = last.getBoundingClientRect();
  const x = r.left + Math.min(40, r.width / 2);
  const y = r.bottom + offset;
  const el = document.elementFromPoint(x, y);
  const host = last.parentElement;
  if (!el || last.contains(el) || !host || el === host.ownerDocument.body || !host.contains(el)) return {el: null};
  const e = el.getBoundingClientRect();
  return {el, x: x - e.left, y: y - e.top};
}
"""

# 아래 빈 자리가 없으면 {el: null}을 돌려준다(null을 돌려주면 JSHandle.get_property가 TypeError로 실패했다).
BELOW_LAST_OFFSET_PX = 20

# 장소 창의 검색 결과(보이는 항목의 이름·주소)와 "결과 없음" 표시. mark면 지금 보이는 것에 표시를 달아, 검색 뒤
# 새로 그려진 것(fresh)과 구분한다. 네이버가 같은 요소를 다시 쓰면 fresh가 0이라 시간까지 기다린다.
PLACE_RESULTS_JS = """
(cfg) => {
  const MARK = 'data-autopost-seen';
  const shown = (el) => { const r = el.getBoundingClientRect(); return r.width > 0 && r.height > 0; };
  const text = (el) => (el ? el.innerText || el.textContent || '' : '').replace(/\\s+/g, ' ').trim();
  const items = [...document.querySelectorAll(cfg.item)].filter(shown);
  const nones = cfg.none ? [...document.querySelectorAll(cfg.none)].filter(shown) : [];
  if (cfg.mark) { for (const el of [...items, ...nones]) el.setAttribute(MARK, '1'); }
  return {
    items: items.map((li) => ({
      name: text(li.querySelector(cfg.name)) || text(li),
      address: cfg.address ? text(li.querySelector(cfg.address)) : '',
    })),
    fresh: [...items, ...nones].filter((el) => !el.hasAttribute(MARK)).length,
    none: nones.length,
  };
}
"""


# 장소 창 지도(네이버 지도 JS)의 객체는 공개된 길이 없어 지도 요소의 React 안쪽(감싼 컴포넌트의 state.map)에서 꺼낸다
# (2026-12-28 확인). 찾으면 가장 크게 확대해 그 좌표로 옮기고 지금 한가운데 [경도, 위도]를, 못 찾으면 null을 돌려준다.
MOVE_MAP_JS = """
(cfg) => {
  const isMap = (o) => {
    try { return !!o && ['getCenter', 'setCenter', 'setZoom'].every((n) => typeof o[n] === 'function'); }
    catch (e) { return false; }
  };
  const host = document.querySelector(cfg.map);
  const key = host && Object.keys(host).find((k) => /^__react(Fiber|InternalInstance)/.test(k));
  let map = null;
  for (let f = key ? host[key] : null, depth = 0; f && depth < 40 && !map; f = f.return, depth++) {
    const owner = f.stateNode;
    if (owner && !(owner instanceof Node)) map = [owner.state && owner.state.map, owner.map].find(isMap) || null;
  }
  if (!map || !window.naver || !window.naver.maps) return null;
  map.setZoom(cfg.zoom, false);
  map.setCenter(new window.naver.maps.LatLng(cfg.lat, cfg.lng));
  const now = map.getCenter();
  return [now.lng(), now.lat()];
}
"""

PIN_ZOOM = 19
PIN_SETTLE_MS = 600
PIN_LIMIT_M = 20
PIN_MAP_STEP = "지도 객체 찾기"
PIN_CONFIRM_STEP = "확인"

PLACE_OPEN_SETTLE_MS = 500
PLACE_CLOSE_WAIT_MS = 2_000


def _lookup_point(url: str, path: str) -> tuple[float, float] | None:
    """핀을 놓을 때 네이버가 보내는 주소 조회 요청이면 그 좌표 (경도, 위도), 아니면 None."""
    parts = urlsplit(url)
    if not parts.path.endswith(path):
        return None
    query = parse_qs(parts.query)
    try:
        return float(query["longitude"][0]), float(query["latitude"][0])
    except (KeyError, ValueError):
        return None


def _place_items(state: dict) -> list[tuple[str, str]]:
    return [(str(i.get("name") or ""), str(i.get("address") or "")) for i in state["items"]]


@dataclass(frozen=True)
class PlaceSearch:
    """검색 한 번의 결과. typed는 검색 칸의 실제 값이 검색어와 같았는지, related는 결과가 검색어와 관련 있는지."""

    results: list[tuple[str, str]]
    typed: bool
    retried: bool
    related: bool | None


@dataclass(frozen=True)
class PlaceInsert:
    """장소 넣기 결과. reason이 있으면 넣지 않고 창을 닫았다. stages는 검색 단계마다 결과 수·첫 결과 이름.
    listed는 이름과 주소가 맞는 곳을 찾았는지(찾고도 못 넣었을 수 있다)."""

    reason: str | None
    stages: list[PlaceStage]
    listed: bool = True


@dataclass(frozen=True)
class PinInsert:
    """핀 넣기 결과. 끝까지 갔으면 step은 None, 아니면 멈춘 단계 이름. 좌표와 주소는 담지 않는다."""

    step: str | None = None
    error: str | None = None

    @property
    def confirmed(self) -> bool:
        """확인을 눌렀을 수 있는지. 그러면 지도가 나중에라도 나타날 수 있다."""
        return self.step in (None, PIN_CONFIRM_STEP)

    @property
    def map_missing(self) -> bool:
        return self.step == PIN_MAP_STEP


# 문단 안에서 다른 요소에 가리지 않은 점. 네이버는 캐럿을 SVG로 문단 위에 그려서, 가운데 정렬 빈 문단의 한가운데를
# 누르면 캐럿이 클릭을 가로챈다(Playwright가 누를 수 있을 때까지 기다리다 시간이 지남). 오른쪽 끝부터 찾는다.
FREE_POINT_JS = """
(el) => {
  el.scrollIntoView({block: 'center'});
  const r = el.getBoundingClientRect();
  if (r.width < 4 || r.height < 2) return null;
  const y = r.height / 2;
  for (const x of [r.width - 3, 3, r.width * 0.75, r.width * 0.25, r.width / 2]) {
    const hit = document.elementFromPoint(r.left + x, r.top + y);
    if (hit && el.contains(hit)) return {x, y};
  }
  return null;
}
"""

CONTENT_TYPES = {".png": "image/png", ".webp": "image/webp", ".heic": "image/heic", ".gif": "image/gif"}


@dataclass(frozen=True)
class Caret:
    """캐럿이 어디 있는지. 보고서에 종류만 남긴다(글은 남기지 않음)."""

    where: str
    type: str | None = None
    last: bool = False

    @staticmethod
    def from_raw(raw) -> "Caret":
        raw = raw or {}
        return Caret(str(raw.get("where") or "none"), raw.get("type"), bool(raw.get("last")))

    def at_end_text(self) -> bool:
        return self.where == "caret" and self.type == "text" and self.last

    def describe(self) -> str:
        if self.where == "selected":
            return f"{self.type} 선택됨" + ("" if self.last else "(중간)")
        if self.where == "caret":
            return f"{self.type}" + ("·끝" if self.last else "·중간")
        if self.where == "title":
            return "제목"
        return "없음"


class EditorPage:
    def __init__(self, page, frame, config: EditorConfig):
        self.page = page
        self.frame = frame
        self.config = config
        self._color_none: dict[str, str] = {}
        self._deletes = 0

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
        """키 입력 전 안전장치가 볼 프레임: 메인·에디터뿐 아니라 살아 있는 프레임 모두."""
        return self._live_frames()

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
            "placeholder": self.config.placeholder,
        }))

    def media(self) -> list[dict]:
        """컴포넌트마다 {images: [src], links: [href]}. 보고서에는 주소를 남기지 않고 비교 결과만 남긴다."""
        return list(self.frame.evaluate(MEDIA_JS, {"component": self.config.component}) or [])

    def caret(self) -> Caret:
        try:
            return Caret.from_raw(self.frame.evaluate(CARET_JS, {
                "component": self.config.component,
                "title": self.config.title,
                "types": self.config.componentTypes,
                "selected": self.config.selectedComponent,
                "caret": self.config.caret,
            }))
        except PlaywrightError:
            return Caret("none")

    def snapshot(self) -> str:
        """진단 모드용 한 줄: 에디터 프레임의 컴포넌트·선택·활성 요소, 메인 페이지의 활성 요소·레이어."""
        cfg = {"component": self.config.component, "title": self.config.title, "types": self.config.componentTypes,
               "selected": self.config.selectedComponent, "uploading": self.config.uploadingIndicator,
               "layers": self.config.layerSelector}
        try:
            line = describe(self.frame.evaluate(SNAPSHOT_JS, cfg))
            if self.frame != self.page.main_frame:
                top = self.page.main_frame.evaluate(SNAPSHOT_JS, {**cfg, "component": "_none_", "uploading": ""})
                line += f" | 바깥 활성 {describe(top).split('| 활성 ', 1)[1]}"
            return line
        except PlaywrightError as e:
            return "진단 실패: " + str(e).split("\n", 1)[0][:80]

    def uploading(self) -> int:
        """보이는 업로드 중 표시 개수."""
        return int(self.frame.evaluate(VISIBLE_COUNT_JS, self.config.uploadingIndicator) or 0)

    def move_to_end_paragraph(self) -> str:
        """캐럿을 문서 맨 끝 글 문단에 둔다. 쓴 방법을 돌려준다.

        사진을 올린 뒤 네이버 에디터는 사진 컴포넌트를 고른 상태로 두어 다음 붙여넣기·키 입력이 버려진다.
        마지막이 글 문단이면 그 끝을 누르고, 아니면 본문 끝 영역 → 마지막 컴포넌트 아래 빈 자리 → Enter 순서로 해 본다.
        """
        if self._caret_in_empty_last_paragraph():
            return "이미 끝 빈 문단"
        steps = (("마지막 문단", self._click_last_paragraph), ("본문 끝 영역", self._click_end_area),
                 ("마지막 아래 빈 자리", self._click_below_last), ("Enter 새 문단", self._press_enter))
        for name, step in steps:
            if step():
                self.page.wait_for_timeout(100)
                if self.caret().at_end_text():
                    return name
        return "못 옮김"

    def refocus_end(self) -> None:
        """장소 창처럼 포커스를 가져간 창을 닫은 뒤 본문 끝을 눌러 포커스를 되돌린다. 캐럿이 끝 빈 문단에 남아 보여도
        입력은 본문으로 가지 않을 수 있어 move_to_end_paragraph와 달리 꼭 누른다. 새 문단은 만들지 않는다."""
        for step in (self._click_last_paragraph, self._click_end_area, self._click_below_last):
            if step():
                self.page.wait_for_timeout(100)
                if self.caret().at_end_text():
                    return

    def _caret_in_empty_last_paragraph(self) -> bool:
        """사진을 올린 뒤 네이버는 사진 아래 빈 글 문단을 만들고 캐럿을 거기 둔다. 그러면 누르지 않고 그대로 쓴다."""
        if not self.caret().at_end_text():
            return False
        shape = self.outline().components
        return bool(shape) and shape[-1].type == "text" and not any(p.strip() for p in shape[-1].paragraphs)

    def _click_last_paragraph(self) -> bool:
        components = self.frame.locator(self.config.component)
        count = components.count()
        if count == 0:
            return False
        shape = self.outline().components
        if not shape or shape[-1].type != "text":
            return False
        paragraph = components.nth(count - 1).locator(self.config.paragraph).last
        if paragraph.count() == 0:
            return False
        point = paragraph.evaluate(FREE_POINT_JS)
        if point is None:
            return False
        guard.guard(paragraph, "본문 마지막 문단")
        paragraph.click(position=point)
        guard.press(self.page, self.focus_frames(), "End")
        return True

    def _click_end_area(self) -> bool:
        selector = self.config.endArea
        if not selector:
            return False
        area = self.frame.locator(selector).first
        if area.count() == 0 or not area.is_visible():
            return False
        guard.click(area, "본문 끝 영역")
        return True

    def _click_below_last(self) -> bool:
        handle = self.frame.evaluate_handle(BELOW_LAST_JS, {"component": self.config.component,
                                                            "offset": BELOW_LAST_OFFSET_PX})
        try:
            target = handle.get_property("el").as_element()
            if target is None:
                return False
            x = handle.get_property("x").json_value()
            y = handle.get_property("y").json_value()
            guard.guard(target, "마지막 컴포넌트 아래 빈 자리")
            target.click(position={"x": x, "y": y})
            return True
        finally:
            handle.dispose()

    def _press_enter(self) -> bool:
        if self.frame.locator(self.config.component).count() == 0:
            return False
        guard.press(self.page, self.focus_frames(), "Enter")
        return True

    def start_new_paragraph(self) -> str:
        """끝 글 문단에 캐럿을 두고, 그 문단에 글이 있으면 새 문단을 연다. 캐럿을 옮긴 방법을 돌려준다."""
        how = self.move_to_end_paragraph()
        components = self.outline().components
        if not components:
            return how
        last = components[-1]
        if last.type != "text" or (last.paragraphs and last.paragraphs[-1].strip()):
            guard.press(self.page, self.focus_frames(), "Enter")
        return how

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

    def _pick_option(self, button_selector: str, option_selector: str, purpose: str) -> bool:
        """툴바 드롭다운을 열고 그 안의 선택지를 누른다. 버튼이 없는 에디터면 False(아무것도 누르지 않음)."""
        if not button_selector or not option_selector:
            return False
        button = self.frame.locator(button_selector).first
        if button.count() == 0 or not button.is_visible():
            return False
        option = self.frame.locator(option_selector).first
        if not (option.count() > 0 and option.is_visible()):
            guard.click(button, purpose + " 메뉴")
            self.page.wait_for_timeout(200)
        if option.count() == 0 or not option.is_visible():
            guard.press(self.page, self.focus_frames(), "Escape")
            return False
        guard.click(option, purpose)
        self.page.wait_for_timeout(200)
        return True

    def set_alignment(self, align: str) -> bool:
        """캐럿이 있는 문단의 정렬. 네이버는 붙여 넣은 글에 그 문단의 정렬을 쓰고 새 문단은 앞 문단 정렬을 이어받는다."""
        option = (self.config.get("alignOption") or "").replace("{align}", align)
        return self._pick_option(self.config.get("alignButton"), option, "정렬")

    def set_paragraph_format(self, name: str) -> bool:
        """캐럿이 있는 문단의 문단 서식(text 본문, sectionTitle 소제목)."""
        option = (self.config.get("textFormatOption") or "").replace("{format}", name)
        return self._pick_option(self.config.get("textFormatButton"), option, "문단 서식")

    def clear_inline_formats(self) -> list[str]:
        """캐럿 자리에 켜져 있는 인라인 서식을 끈다. 끈 서식 이름을 돌려준다.

        네이버는 굵게나 글자색으로 끝난 글을 붙여 넣은 뒤 그 서식을 캐럿에 남겨, 다음에 붙여 넣는 서식 없는 글을 모두
        그 서식으로 감싼다(2026-12-21 시험 블로그에서 확인). 굵게·기울임·밑줄·취소선은 켜진 툴바 버튼을 다시 누르고,
        글자색·배경색은 색 메뉴의 "색상 없음"을 누른다.
        """
        active = self.config.get("toolbarActive") or ""
        if not active:
            return []
        cleared: list[str] = []
        for name, selector in (self.config.get("inlineFormatButtons") or {}).items():
            button = self._visible(selector)
            if button is None or not button.evaluate("(b, active) => b.matches(active)", active):
                continue
            guard.click(button, f"서식 끄기({name})")
            self.page.wait_for_timeout(100)
            cleared.append(name)
        for name, selector in (self.config.get("colorPickers") or {}).items():
            if self._clear_color(name, selector, active):
                cleared.append(name)
        return cleared

    def _visible(self, selector: str):
        found = self.frame.locator(selector).first
        return found if found.count() > 0 and found.is_visible() else None

    def _indicator(self, button) -> str:
        selector = self.config.get("colorIndicator") or ""
        if not selector:
            return ""
        return str(button.evaluate(
            "(b, sel) => { const i = b.querySelector(sel); return i ? getComputedStyle(i).backgroundColor : ''; }",
            selector) or "")

    def _clear_color(self, name: str, selector: str, active: str) -> bool:
        """색 메뉴를 열어 "색상 없음"을 누른다. 그 전에 다른 색이 골라져 있었으면 True.

        색 버튼은 켜짐 표시가 없고 지금 색을 버튼 안 색 막대로만 보인다. 이 글쓰기 창에서 "색상 없음" 상태일 때의
        막대 색을 기억해 두고, 막대가 그대로면 메뉴를 열지 않는다. 이미 "색상 없음"이어도 메뉴를 버튼으로 닫지 않고
        "색상 없음"을 누른다. 버튼으로 닫으면 캐럿이 빠져 다음 붙여넣기가 들어가지 않았다(2026-12-21 시험 블로그).
        """
        button = self._visible(selector)
        none_selector = self.config.get("colorNone") or ""
        if button is None or not none_selector:
            return False
        if name in self._color_none and self._color_none[name] == self._indicator(button):
            return False
        guard.click(button, f"{name} 메뉴")
        self.page.wait_for_timeout(200)
        none = self._visible(none_selector)
        if none is None:
            guard.press(self.page, self.focus_frames(), "Escape")
            return False
        picked = not none.evaluate("(e, active) => e.matches(active)", active)
        guard.click(none, f"서식 끄기({name})")
        self.page.wait_for_timeout(100)
        self._color_none[name] = self._indicator(button)
        return picked

    def set_heading_format(self) -> None:
        if not self.set_paragraph_format("sectionTitle"):
            raise EditorError("문단 서식(소제목) 버튼을 찾지 못했습니다.")

    def insert_text(self, text: str) -> None:
        guard.insert_text(self.page, self.focus_frames(), text)

    def click_divider_button(self) -> None:
        guard.click(self.frame.locator(self.config.dividerButton).first, "구분선 버튼")

    def click_quote_button(self) -> None:
        guard.click(self.frame.locator(self.config.quoteButton).first, "인용구 버튼")
        self.page.wait_for_timeout(300)

    def choose_files_with_image_button(self, photos: list[Path]) -> None:
        with self.page.expect_file_chooser(timeout=10_000) as chooser:
            guard.click(self.frame.locator(self.config.imageButton).first, "사진 버튼")
        chooser.value.set_files([str(p) for p in photos])

    def set_file_input(self, photos: list[Path]) -> None:
        self.frame.locator(self.config.fileInput).first.set_input_files([str(p) for p in photos], timeout=5_000)

    def choose_image_layout(self, layout: str) -> None:
        """사진 여러 장을 고른 뒤 뜨는 "사진 첨부 방식" 창에서 콜라주(collage)·슬라이드(slide)를 고른다.

        창이 뜨지 않거나 그 선택지가 없으면 EditorError. 선택지가 없으면 창을 닫아(아무것도 넣지 않음) 낱장으로
        들어가지 않게 한다.
        """
        cfg = self.config
        name = GROUP_NAMES.get(layout, layout)
        popup = self._wait_for(cfg.imageLayoutPopup, cfg.actionTimeoutMs)
        if popup is None:
            raise EditorError(f"사진 첨부 방식 창이 뜨지 않아 {name}를 고르지 못했습니다.")
        option = self._find_in_frames(cfg.imageLayoutOption.replace("{layout}", layout))
        if option is None:
            close = self._find_in_frames(cfg.imageLayoutClose)
            if close is not None:
                guard.click(close.first, "사진 첨부 방식 창 닫기")
            raise EditorError(f"사진 첨부 방식 창에 {name} 선택지가 없습니다.")
        if self._layout_option_disabled(option.first):
            close = self._find_in_frames(cfg.imageLayoutClose)
            if close is not None:
                guard.click(close.first, "사진 첨부 방식 창 닫기")
            raise EditorError(f"사진 첨부 방식 창의 {name} 선택지가 꺼져 있습니다(한 번에 묶을 수 있는 장수를 넘었을 수 있음).")
        guard.click(option.first, f"사진 첨부 방식({name})")

    def _layout_option_disabled(self, option) -> bool:
        """선택지가 꺼져 있는지(그 선택지·감싼 칸·안의 입력에 imageLayoutDisabled가 맞거나 누를 수 없음). 꺼진 선택지를
        누르면 Playwright가 actionTimeoutMs 동안 기다리다 끝나므로 누르기 전에 본다."""
        try:
            return bool(option.evaluate(
                """(e, sel) => {
                  const box = e.closest('li') || e.parentElement || e;
                  if (e.closest(sel) || box.matches(sel) || box.querySelector(sel)) return true;
                  return getComputedStyle(e).pointerEvents === 'none';
                }""", self.config.get("imageLayoutDisabled") or "[disabled]"))
        except PlaywrightError:
            return False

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

    def insert_place(self, name: str, address: str) -> PlaceInsert:
        """장소 버튼 → 검색어 단계마다 검색 → 이름·주소가 맞는 결과를 넣는다. 끝까지 없거나 맞는 결과를 넣지 못하면
        장소 창을 닫고 단계별 결과 수가 든 이유를 돌려준다."""
        cfg = self.config
        guard.click(self.frame.locator(cfg.placeButton).first, "장소 버튼")
        if self._wait_for(cfg.placeSearchInput, cfg.placeTimeoutMs) is None:
            raise EditorError("장소 검색 칸을 찾지 못했습니다.")
        frame = self._frame_with(cfg.placeSearchInput)
        self.page.wait_for_timeout(PLACE_OPEN_SETTLE_MS)
        stages: list[PlaceStage] = []
        for label, query in place_queries(name, address):
            began = time.monotonic()
            search = self._search_place(frame, query)
            results = search.results
            index = pick_place(name, address, results)
            stages.append(PlaceStage(label, len(results), results[0][0] if results else None, search.typed,
                                     search.retried, search.related,
                                     tuple(place_candidate_shapes(name, address, results)),
                                     None if index is not None else closest_place(name, address, results),
                                     int((time.monotonic() - began) * 1000)))
            if index is not None:
                try:
                    self._add_place(frame, index)
                except (PlaywrightError, EditorError):
                    self._cancel_place()
                    return PlaceInsert(place_add_failed_reason(stages), stages)
                return PlaceInsert(None, stages)
        self._cancel_place()
        return PlaceInsert(place_not_found_reason(stages), stages, listed=False)

    def insert_pin(self, name: str, point: tuple[float, float], limit_ms: float) -> PinInsert:
        """장소 창의 "지도에 직접 표시"로 point(경도, 위도)에 핀을 놓고 이름을 붙여 넣는다. 네이버가 핀 자리로 보내는 주소
        조회의 좌표가 PIN_LIMIT_M 안이고 이름 칸의 값이 name과 같을 때만 추가를 누른다. 장소 등록·제보 단추는 누르지 않는다.
        limit_ms가 지나거나 어느 단계든 실패하면 그 단계 이름을 돌려준다(창은 부른 쪽이 닫는다)."""
        cfg = self.config
        deadline = time.monotonic() + limit_ms / 1000
        looked_up: list[tuple[float, float]] = []

        def left_ms() -> float:
            left = (deadline - time.monotonic()) * 1000
            if left <= 0:
                raise EditorError("핀을 놓는 시간이 지남")
            self.page.set_default_timeout(min(left, cfg.actionTimeoutMs))
            return left

        def wait(done, why: str) -> None:
            while not done():
                if time.monotonic() >= deadline:
                    raise EditorError(why)
                self.page.wait_for_timeout(100)
            left_ms()

        def on_request(request) -> None:
            spot = _lookup_point(request.url, cfg.pinLookupPath)
            if spot is not None:
                looked_up.append(spot)

        step = "장소 창 열기"
        self.page.on("request", on_request)
        try:
            guard.click(self.frame.locator(cfg.placeButton).first, "장소 버튼")
            if self._wait_for(cfg.placeSearchInput, min(left_ms(), cfg.placeTimeoutMs)) is None:
                raise EditorError("장소 검색 칸을 찾지 못했습니다.")
            frame = self._frame_with(cfg.placeSearchInput)
            self.page.wait_for_timeout(PLACE_OPEN_SETTLE_MS)
            left_ms()

            step = "지도에 직접 표시 켜기"
            toggle = frame.locator(cfg.pinToggle).first
            guard.click(frame.locator(cfg.pinToggleLabel).first, "지도에 직접 표시")
            wait(toggle.is_checked, "지도에 직접 표시가 켜지지 않음")

            # 켜면 지도가 기본 자리로 돌아간다. 옮긴 뒤 다시 불러 그대로인지 보고, 돌아갔으면 또 옮긴다.
            step = PIN_MAP_STEP
            where = {"map": cfg.pinMap, "zoom": PIN_ZOOM, "lng": point[0], "lat": point[1]}
            self.page.wait_for_timeout(PIN_SETTLE_MS)
            if frame.evaluate(MOVE_MAP_JS, where) is None:
                raise EditorError("지도 객체를 찾지 못함")
            step = "지도 옮기기"
            self.page.wait_for_timeout(PIN_SETTLE_MS)
            center = frame.evaluate(MOVE_MAP_JS, where)
            if center is None or distance_m(point, (center[0], center[1])) > PIN_LIMIT_M:
                raise EditorError("지도가 좌표로 옮겨지지 않음")
            self.page.wait_for_timeout(PIN_SETTLE_MS // 2)
            left_ms()

            step = "핀 자리 확인"
            looked_up.clear()
            guard.click(frame.locator(cfg.pinMap).first, "지도 한가운데")
            wait(lambda: bool(looked_up), "주소 조회를 보지 못함")
            name_box = frame.locator(cfg.pinName).first
            name_box.wait_for()
            left_ms()

            step = "이름 넣기"
            guard.fill(name_box, "위치명 칸", name)
            if name_box.input_value() != name:
                raise EditorError("이름 칸의 값이 다름")

            step = "핀 자리 확인"
            if distance_m(point, looked_up[-1]) > PIN_LIMIT_M:
                raise EditorError(f"핀이 {PIN_LIMIT_M}m 넘게 어긋남")

            step = "추가"
            left_ms()
            guard.click(frame.locator(cfg.pinAddButton).first, "핀 추가 버튼")
            confirm = frame.locator(cfg.placeConfirmButton).first
            wait(confirm.is_enabled, "추가한 뒤 확인 버튼이 켜지지 않음")
            step = PIN_CONFIRM_STEP
            guard.click(confirm, "장소 확인 버튼")
            return PinInsert()
        except (PlaywrightError, EditorError) as e:
            return PinInsert(step, str(e))
        finally:
            self.page.remove_listener("request", on_request)
            self.page.set_default_timeout(cfg.actionTimeoutMs)

    def _frame_with(self, selector: str):
        for f in self._live_frames():
            try:
                loc = f.locator(selector)
                if loc.count() > 0 and loc.first.is_visible():
                    return f
            except PlaywrightError:
                continue
        raise EditorError("장소 검색 칸을 찾지 못했습니다.")

    def _place_state(self, frame, mark: bool = False) -> dict:
        return frame.evaluate(PLACE_RESULTS_JS, {
            "mark": mark,
            "item": self.config.placeResult,
            "name": self.config.placeResultName,
            "address": self.config.placeResultAddress,
            "none": self.config.placeNoResult,
        })

    def _search_place(self, frame, query: str) -> "PlaceSearch":
        """검색 칸에 검색어를 넣고 Enter. 새로 그려진 결과 목록이 이 검색어와 관련 있거나 "결과 없음"이 보일 때까지
        기다린다. 새 목록이 검색어와 무관하면(앞 검색·추천 목록) 더 기다리고, 절반이 지나도 그대로면 검색어를 다시 넣고
        한 번 더 검색한다(검색 버튼이 보이면 누르고, 아니면 Enter). 끝까지 무관하면 그 목록을 돌려준다(맞추기에서 걸러짐).
        실제 장소 창은 결과 요소를 다시 쓰고 글자만 바꾸기도 해서(2026-12-22 확인), 새 요소가 없어도 목록 내용이
        검색 전과 달라지면 바뀐 것으로 본다."""
        cfg = self.config
        shown = _place_items(self._place_state(frame, mark=True))
        search = frame.locator(cfg.placeSearchInput).first
        typed = self._type_place_query(search, query)
        guard.press_on(search, "장소 검색 칸", "Enter")
        start = time.monotonic()
        half = start + cfg.placeTimeoutMs / 2000
        deadline = start + cfg.placeTimeoutMs / 1000
        retried = changed = False
        while time.monotonic() < deadline:
            self.page.wait_for_timeout(250)
            state = self._place_state(frame)
            results = _place_items(state)
            changed = changed or bool(state["fresh"]) or results != shown
            if changed and results and place_results_related(query, results):
                self.page.wait_for_timeout(250)
                results = _place_items(self._place_state(frame))
                return PlaceSearch(results, typed, retried, place_results_related(query, results))
            if changed and not results and state["none"]:
                return PlaceSearch([], typed, retried, None)
            if not retried and time.monotonic() > half:
                retried = True
                shown = _place_items(self._place_state(frame, mark=True))
                typed = self._type_place_query(search, query) and typed
                button = frame.locator(cfg.placeSearchButton).first
                if button.count() > 0 and button.is_visible():
                    guard.click(button, "장소 검색 버튼")
                else:
                    guard.press_on(search, "장소 검색 칸", "Enter")
                changed = False
        results = _place_items(self._place_state(frame))
        return PlaceSearch(results, typed, retried, place_results_related(query, results) if results else None)

    def _type_place_query(self, search, query: str) -> bool:
        """검색 칸에 검색어를 넣고, 칸의 실제 값이 검색어와 같은지 돌려준다(진단용, 값은 남기지 않음)."""
        guard.fill(search, "장소 검색 칸", query)
        try:
            return search.input_value(timeout=2_000).strip() == query.strip()
        except PlaywrightError:
            return False

    def _add_place(self, frame, index: int) -> None:
        """index는 보이는 결과 가운데 번호다(_search_place와 같다). 숨은 옛 결과가 DOM에 남아도 건너뛰고 센다."""
        cfg = self.config
        item = frame.locator(cfg.placeResult).filter(visible=True).nth(index)
        item.scroll_into_view_if_needed()
        item.hover()
        add = item.locator(cfg.placeAddButton).first
        if add.count() == 0:
            add_any = self._find_in_frames(cfg.placeAddButton)
            if add_any is None:
                raise EditorError("장소 추가 버튼을 찾지 못했습니다.")
            add = add_any.first
        guard.click(add, "장소 추가 버튼")
        self.page.wait_for_timeout(300)
        confirm = self._find_in_frames(cfg.placeConfirmButton)
        if confirm is not None:
            guard.click(confirm.first, "장소 확인 버튼")

    def _cancel_place(self) -> None:
        cancel = self._find_in_frames(self.config.placeCancelButton)
        if cancel is not None:
            guard.click(cancel.first, "장소 창 닫기")
        else:
            guard.press(self.page, self.focus_frames(), "Escape")
        self.page.wait_for_timeout(300)

    def close_place_window(self) -> None:
        """장소 창이 남아 있으면 닫고, 사라질 때까지 잠깐 기다린다. 그래도 남으면 EditorError. 검색 칸 선택자가 맞지 않아
        창을 못 알아본 때도 닫도록 닫기 버튼이 보이는지도 본다."""
        deadline = time.monotonic() + PLACE_CLOSE_WAIT_MS / 1000
        while any(self._find_in_frames(s) is not None for s in (self.config.placeSearchInput, self.config.placeCancelButton)):
            if time.monotonic() >= deadline:
                raise EditorError("장소 창을 닫지 못했습니다.")
            self._cancel_place()

    def cover_state(self, file_name: str) -> dict:
        return dict(self.frame.evaluate(COVER_JS, {
            "file": file_name, "component": self.config.component, "unit": ".se-module-image, .se-component",
            "button": self.config.get("coverButton") or "", "active": self.config.get("coverActive") or "",
        }) or {})

    @staticmethod
    def cover_on(state: dict) -> bool:
        """문서 데이터가 있으면 그 represent, 없으면 대표 버튼의 켜짐 표시."""
        if state.get("represent") is not None:
            return bool(state["represent"])
        return state.get("button") == "on"

    def set_cover(self, file_name: str) -> str | None:
        """그 파일 이름의 사진(낱장·콜라주·슬라이드 안)의 대표 버튼을 누르고 켜졌는지 본다. 됐으면 None, 아니면 이유.

        네이버는 슬라이드에서 보이지 않는 사진의 대표 버튼을 그리지 않거나 눌러도 받지 않는다(2026-12-23 확인). 그 사진
        단위를 화면에 보이게 하고, 버튼이 없으면 슬라이드 다음 버튼으로 넘긴 뒤 누른다. 안 켜지면 COVER_TRIES번까지 다시 한다.
        """
        if not self.config.get("coverButton"):
            return "대표 버튼 선택자(coverButton)가 비어 있음"
        state = self.cover_state(file_name)
        for _ in range(COVER_TRIES):
            if not state.get("found"):
                return "대표로 고를 사진을 본문에서 찾지 못함"
            if self.cover_on(state):
                return None
            if not state.get("unit"):
                return "대표로 고를 사진의 자리를 화면에서 찾지 못함"
            unit = self.frame.locator(COVER_UNIT).first
            unit.scroll_into_view_if_needed()
            unit.hover()
            self.page.wait_for_timeout(300)
            button = unit.locator(self.config.coverButton).first
            if button.count() == 0:
                self._show_in_group(file_name)
                button = unit.locator(self.config.coverButton).first
            if button.count() > 0:
                guard.click(button, "대표 버튼")
                self.settle()
            state = self.cover_state(file_name)
        if self.cover_on(state):
            return None
        return "대표 버튼을 눌러도 켜지지 않음" if state.get("button") != "none" else "대표 버튼을 찾지 못함"

    def _show_in_group(self, file_name: str) -> None:
        """슬라이드에서 그 사진의 대표 버튼이 그려질 때까지 다음 버튼을 누른다(묶음 최대 장수만큼)."""
        selector = self.config.get("imageGroupNext") or ""
        if not selector:
            return
        component = self.frame.locator(self.config.component).filter(has=self.frame.locator(COVER_UNIT))
        for _ in range(int(self.config.get("imageGroupMax", 10))):
            nxt = component.locator(selector).first
            if nxt.count() == 0 or not nxt.is_visible():
                return
            guard.click(nxt, "슬라이드 다음 사진")
            self.page.wait_for_timeout(300)
            if not self.cover_state(file_name).get("unit"):
                return
            unit = self.frame.locator(COVER_UNIT).first
            unit.scroll_into_view_if_needed()
            unit.hover()
            if unit.locator(self.config.coverButton).count() > 0:
                return

    def tags(self) -> list[str] | None:
        """네이버가 본문에서 읽은 해시태그. 에디터가 알려 주지 않으면 None."""
        try:
            found = self.frame.evaluate(TAGS_JS)
        except PlaywrightError:
            return None
        return [str(t) for t in found] if isinstance(found, list) else None

    def retype_last_paragraph(self, text: str) -> bool:
        """본문 마지막 문단(글이 text와 같을 때만)을 지우고 키 입력으로 다시 친다. Enter를 치지 않아 자동완성 창이 있어도 가로챌
        키가 없다. 그 문단만 비었고 캐럿이 거기 있을 때만 친다. 아니면 지운 글을 되돌리고 False(아무것도 치지 않음)."""
        before = self.outline()
        last = before.components[-1] if before.components else None
        filled = [i for i, p in enumerate(last.paragraphs) if p.strip()] if last and last.type == "text" else []
        if not filled or last.paragraphs[filled[-1]].split() != text.split():
            return False
        lines = before.lines()
        if not (self.remove_lines([" ".join(text.split())]) and self.outline().lines() == lines[:-1]
                and self._caret_in_empty(filled[-1])):
            self._undo_removal(lines)
            return False
        guard.insert_text(self.page, self.focus_frames(), text)
        self.settle()
        return True

    def _caret_in_empty(self, index: int) -> bool:
        return bool(self.frame.evaluate(CARET_IN_EMPTY_JS, {
            "component": self.config.component, "paragraph": self.config.paragraph, "caret": self.config.caret,
            "index": index}))

    def _undo_removal(self, lines: list[str]) -> None:
        """본문 줄이 lines로 돌아올 때까지 되돌리기를 누른다. 앞 블록까지 되돌리지 않게 remove_lines가 지운 횟수만큼만 누른다."""
        for _ in range(self._deletes):
            if self.outline().lines() == lines:
                return
            guard.press(self.page, self.focus_frames(), "ControlOrMeta+Z")
            self.page.wait_for_timeout(200)

    def remove_lines(self, lines: list[str]) -> bool:
        """본문에서 줄들이 lines와 같은 마지막 문단(들)의 글만 지운다. 빈 문단은 남는다(그 자리에서 더 지우면 앞의 사진이나
        지도가 지워질 수 있음). 글을 찾지 못했으면 False이고 아무것도 지우지 않는다. 지워졌는지는 부른 쪽이 본문으로 본다.

        네이버는 스크립트로 만든 선택(Range)을 지우지 않는다(2026-12-28 확인). 사람처럼 세 번 눌러 고르고 Delete를 친다. 그러면
        보이는 한 줄만 골라져서 문단이 빌 때까지 되풀이한다. 빈 문단은 우리 글의 앞 문단에만 합친다."""
        self._deletes = 0
        count = self.frame.evaluate(MARK_LINES_JS, {"component": self.config.component,
                                                    "paragraph": self.config.paragraph, "lines": lines}) if lines else 0
        for n in reversed(range(count)):
            paragraph = self.frame.locator(f"[data-autopost-remove='{n}']").first
            for _ in range(REMOVE_LINES_MAX):
                point = paragraph.evaluate(TEXT_POINT_JS)
                if point is None:
                    break
                guard.guard(paragraph, "지울 문단")
                paragraph.click(position=point, click_count=3)
                self.page.wait_for_timeout(100)
                guard.press(self.page, self.focus_frames(), "Delete")
                self._deletes += 1
                self.page.wait_for_timeout(200)
            else:
                return False
            if n > 0:
                guard.press(self.page, self.focus_frames(), "Backspace")
                self.page.wait_for_timeout(200)
        self.settle()
        return count > 0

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

    def save_count(self) -> int | None:
        """저장 버튼 옆 임시저장 글 수. 없으면 None."""
        selector = self.config.get("saveCount")
        if not selector:
            return None
        for f in self._live_frames():
            try:
                found = f.locator(selector).first
                if found.count() > 0:
                    digits = re.sub(r"\D", "", found.inner_text())
                    return int(digits) if digits else None
            except PlaywrightError:
                continue
        return None

    def save(self) -> bool:
        """임시저장을 누르고, 저장 확인 문구가 새로 보이거나 임시저장 글 수가 늘면 True."""
        before = self.count_save_confirm()
        count_before = self.save_count()
        self.click_save()
        deadline = time.monotonic() + self.config.saveTimeoutMs / 1000
        while time.monotonic() < deadline:
            if self.count_save_confirm() > before:
                return True
            count = self.save_count()
            if count is not None and count_before is not None and count > count_before:
                return True
            self.page.wait_for_timeout(300)
        return False
