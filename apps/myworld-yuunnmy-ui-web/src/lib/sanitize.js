/**
 * @파일명 : sanitize
 * @설명 : 초안 text 블록 html을 화면에 넣기 전에 허용 목록만 남기는 거르기(순수 함수).
 *        서버(blocks.Sanitize)가 이미 걸렀지만 innerHTML로 넣는 곳은 화면도 한 번 더 지킨다.
 *        허용: p(style text-align: left·center·right·justify), b, strong, br, span(style color: #rgb·#rrggbb·rgb(r,g,b)).
 *        script·style·iframe·svg 같은 요소는 내용째 지우고, 그 밖의 허용하지 않은 태그는 벗겨 글만 남긴다.
 *        속성은 style 말고 모두 지우고, 주석·선언도 지운다. 글은 다시 이스케이프한다(올바른 문자 참조는 그대로 둔다).
 */

const ALLOWED = {
  p: { style: { 'text-align': /^(left|center|right|justify)$/ } },
  b: {},
  strong: {},
  br: {},
  span: { style: { color: /^(#[0-9a-f]{3}|#[0-9a-f]{6}|rgb\(\s*\d{1,3}\s*,\s*\d{1,3}\s*,\s*\d{1,3}\s*\))$/ } },
};

const VOID = new Set(['br', 'img', 'hr', 'input', 'meta', 'link', 'area', 'base', 'col', 'embed', 'param', 'source', 'track', 'wbr']);

/* 내용까지 지우는 요소 */
const DROP_WITH_CONTENT = new Set([
  'script', 'style', 'iframe', 'svg', 'math', 'object', 'embed', 'noscript', 'template', 'textarea', 'title',
  'xmp', 'noembed', 'noframes', 'select', 'frameset', 'frame', 'head', 'plaintext', 'canvas', 'audio', 'video',
]);

const ENTITY = /^&(#\d{1,7}|#x[0-9a-f]{1,6}|[a-z][a-z0-9]{1,31});/i;

/* 글을 다시 이스케이프한다. &는 올바른 문자 참조의 시작이면 그대로 둔다 */
export function escapeText(text) {
  let out = '';
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (c === '<') out += '&lt;';
    else if (c === '>') out += '&gt;';
    else if (c === '"') out += '&quot;';
    else if (c === '&') out += ENTITY.test(text.slice(i)) ? '&' : '&amp;';
    else out += c;
  }
  return out;
}

/* 태그 끝 '>'의 위치. 따옴표 안의 '>'는 건너뛴다. 없으면 -1 */
function tagEnd(html, from) {
  let quote = null;
  for (let i = from; i < html.length; i++) {
    const c = html[i];
    if (quote) { if (c === quote) quote = null; } else if (c === '"' || c === "'") quote = c;
    else if (c === '>') return i;
  }
  return -1;
}

function parseAttributes(source) {
  const attrs = [];
  const re = /([^\s"'>/=]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+)))?/g;
  let m;
  while ((m = re.exec(source))) attrs.push([m[1].toLowerCase(), m[2] ?? m[3] ?? m[4] ?? '']);
  return attrs;
}

/* 허용한 style 선언만 남긴다. 값에 문자 참조·주석·url 같은 것이 섞이면 정규식에 걸리지 않아 빠진다 */
function cleanStyle(value, rules) {
  const kept = [];
  for (const decl of value.split(';')) {
    const at = decl.indexOf(':');
    if (at < 0) continue;
    const prop = decl.slice(0, at).trim().toLowerCase();
    const val = decl.slice(at + 1).trim().toLowerCase();
    if (rules[prop] && rules[prop].test(val) && !kept.some((k) => k.startsWith(`${prop}:`))) kept.push(`${prop}:${val}`);
  }
  return kept.join(';');
}

function openTag(name, attrSource) {
  const rules = ALLOWED[name].style;
  let out = `<${name}`;
  if (rules) {
    const style = parseAttributes(attrSource).find(([k]) => k === 'style');
    const clean = style ? cleanStyle(style[1], rules) : '';
    if (clean) out += ` style="${clean}"`;
  }
  return `${out}>`;
}

/* 내용째 지우는 요소의 끝(같은 이름의 닫는 태그 뒤)을 찾는다. 같은 요소가 안에 또 열리면 깊이를 센다. 없으면 끝까지 */
function skipElement(html, name, from) {
  const re = new RegExp(`<(/?)${name}(?=[\\s/>])[^>]*>`, 'gi');
  re.lastIndex = from;
  let depth = 1;
  let m;
  while ((m = re.exec(html))) {
    if (m[1]) depth -= 1;
    else if (!m[0].endsWith('/>')) depth += 1;
    if (depth === 0) return re.lastIndex;
  }
  return html.length;
}

export function sanitizeHtml(input) {
  const html = typeof input === 'string' ? input : '';
  const stack = [];
  let out = '';
  let i = 0;
  while (i < html.length) {
    const lt = html.indexOf('<', i);
    if (lt < 0) { out += escapeText(html.slice(i)); break; }
    out += escapeText(html.slice(i, lt));
    if (html.startsWith('<!--', lt)) {
      const end = html.indexOf('-->', lt + 4);
      i = end < 0 ? html.length : end + 3;
      continue;
    }
    if (html[lt + 1] === '!' || html[lt + 1] === '?') {
      const end = html.indexOf('>', lt);
      i = end < 0 ? html.length : end + 1;
      continue;
    }
    const m = /^<(\/?)([a-zA-Z][a-zA-Z0-9-]*)/.exec(html.slice(lt, lt + 64));
    if (!m) { out += '&lt;'; i = lt + 1; continue; }
    const end = tagEnd(html, lt + m[0].length);
    if (end < 0) { i = html.length; break; }
    const closing = m[1] === '/';
    const name = m[2].toLowerCase();
    const attrSource = html.slice(lt + m[0].length, end);
    i = end + 1;
    if (DROP_WITH_CONTENT.has(name)) {
      if (!closing && !attrSource.trim().endsWith('/')) i = skipElement(html, name, i);
      continue;
    }
    if (!ALLOWED[name]) continue;
    if (closing) {
      const at = stack.lastIndexOf(name);
      if (at < 0) continue;
      while (stack.length > at) out += `</${stack.pop()}>`;
      continue;
    }
    if (VOID.has(name)) { out += `<${name}>`; continue; }
    out += openTag(name, attrSource);
    stack.push(name);
  }
  while (stack.length) out += `</${stack.pop()}>`;
  return out;
}
