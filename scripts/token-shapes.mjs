/*
 * 이름과 상관없이 토큰 모양인 글자의 규칙. 화면 기록(e2e-screens.mjs 의 scrubTokens)과 스모크 증거(evidence-scrub.mjs)가 함께 쓴다.
 * 토큰 모양을 더하거나 넓힐 때는 여기만 고친다.
 */
/* 점 셋으로 나뉜 토큰의 첫 조각이 될 수 있는 자리와 나머지. 이어진 글자의 처음에서만 찾아 긴 글에서도 한 번만 훑는다 */
const JWT_FIRST = /(?<![\w-])[\w-]+(?=\.[\w-]{8,}\.)/g;
const JWT_START = /\beyJ[\w-]{8,}$/;
const JWT_REST = /\.[\w-]{8,}\.[\w-]*/y;
const BEARER = /\b(Bearer\s+)([\w.~+/=-]{8,})/gi;
const PAIR = /\b((?:(?:access|refresh)_?token|token)=)([^&\s"'<>)\]]+)/gi;

/*
 * 개인 API 키(docs/reference/open-api.md): mwk_ 뒤에 영문·숫자. 앞 8자(keyPrefix)는 비밀이 아니라서 뒤가 5자 이상일 때만 바꾼다.
 * 주소에 맞게 바꿔 적었거나 이스케이프한 글, 줄이 나뉜 글에서도 찾도록 풀어 쓴 글에서 찾고, 원래 글의 그 자리를 바꾼다.
 */
const FILL = '\uE000';
const fill = (s) => FILL.repeat(s.length);
const KEY_LENGTH = 43;
const PREFIX_REST = 4;
/* 줄바꿈이 든 빈 곳. 앞의 묶음에 줄바꿈이 없어 긴 빈칸에서도 되짚지 않는다 */
const BREAK = String.raw`[ \t\\]*[\r\n][ \t\r\n\\]*`;
const HEAD = ['m', 'w', 'k', '_'].join(`(?:${BREAK})?`);
const KEY_HEAD = new RegExp(HEAD, 'g');
const KEY_RUN = /[0-9A-Za-z]*/y;
const KEY_BREAK = new RegExp(`${BREAK}(?=[0-9A-Za-z])(?!${HEAD})`, 'y');
const PERCENT = /%(?:25)*([\dA-Fa-f]{2})/y;
const SLASHES = /\\+/y;
const ESCAPE = /u00([\dA-Fa-f]{2})|([nrt"'/])/y;
const LETTERS = { n: '\n', r: '\r', t: '\t' };

const stickyAt = (rule, text, at) => {
  rule.lastIndex = at;
  return rule.exec(text);
};

/* % 로 바꿔 적은 글자 하나. [글자, 끝] */
function percentAt(text, at) {
  const m = text[at] === '%' && stickyAt(PERCENT, text, at);
  return m ? [String.fromCharCode(parseInt(m[1], 16)), PERCENT.lastIndex] : [text[at], at + 1];
}

/* \ 로 적은 글자 하나. 이어진 \ 는 한 번에 넘어간다 */
function escapeAt(text, at) {
  if (text[at] !== '\\') return [text[at], at + 1];
  stickyAt(SLASHES, text, at);
  const end = SLASHES.lastIndex;
  const m = stickyAt(ESCAPE, text, end);
  if (!m) return ['\\', end];
  return [m[1] ? String.fromCharCode(parseInt(m[1], 16)) : LETTERS[m[2]] ?? m[2], ESCAPE.lastIndex];
}

/* read 로 풀어 쓴 글. starts[i] 는 i 번째 글자가 원래 글에서 시작하는 자리다 */
function decoded({ text, starts }, read) {
  const chars = [];
  const from = [];
  for (let at = 0; at < text.length;) {
    const [char, end] = read(text, at);
    chars.push(char);
    from.push(starts[at]);
    at = end;
  }
  from.push(starts[text.length]);
  return { text: chars.join(''), starts: from };
}

/* head 뒤로 이어지는 키의 [마지막 글자 다음 자리, 글자 수] */
function keyEnd(text, head) {
  let end = head;
  let count = 0;
  for (let at = head; ;) {
    const run = stickyAt(KEY_RUN, text, at)[0].length;
    /* 앞 8자만 적힌 줄의 다음 줄이 이름: 값 이면 이어진 키가 아니다 */
    if (at !== head && count === PREFIX_REST && run < 20 && /[:=]/.test(text[at + run] ?? '')) break;
    count += run;
    if (run > 0) end = at + run;
    if (count >= KEY_LENGTH || !stickyAt(KEY_BREAK, text, at + run)) break;
    at = KEY_BREAK.lastIndex;
  }
  return [end, count];
}

export function replaceApiKeys(text, write) {
  if (!/[_%\\]/.test(text)) return text;
  const raw = { text, starts: Array.from({ length: text.length + 1 }, (_, i) => i) };
  const view = decoded(decoded(decoded(raw, percentAt), percentAt), escapeAt);
  let out = '';
  let done = 0;
  for (const m of view.text.matchAll(KEY_HEAD)) {
    const [end, count] = keyEnd(view.text, m.index + m[0].length);
    const to = view.starts[end];
    if (count <= PREFIX_REST || to <= done) continue;
    /* 앞 키와 겹치면 남은 뒤쪽을 바꾼다 */
    const from = Math.max(done, view.starts[m.index]);
    out += text.slice(done, from) + write(text.slice(from, to));
    done = to;
  }
  return out + text.slice(done);
}

function replaceJwt(text, write, overlap) {
  let out = '';
  let done = 0;
  for (const m of text.matchAll(JWT_FIRST)) {
    if (!overlap && m.index < done) continue;
    const at = m[0].search(/\beyJ/);
    if (at < 0 || !JWT_START.test(m[0].slice(at))) continue;
    JWT_REST.lastIndex = m.index + m[0].length;
    const end = JWT_REST.lastIndex + JWT_REST.exec(text)[0].length;
    const from = Math.max(done, m.index + at);
    out += text.slice(done, from) + write(text.slice(from, end));
    done = end;
  }
  return out + text.slice(done);
}

/*
 * 토큰 모양 글자를 write(글자)로 바꾼다. overlap 이면 앞 토큰의 둘째, 셋째 조각에서 다시 시작하는 토큰도 이어서 바꾼다.
 * overlap 은 증거 가리기가 쓴다. 거기서는 다른 규칙이 먼저 가린 조각에 키 모양이 끊기지 않도록 replaceApiKeys 를 원래 글에 따로 댄다.
 */
export function replaceTokens(text, write, { overlap = false } = {}) {
  const others = (w) => {
    const value = (_, head, token) => head + w(token);
    return replaceJwt(text, w, overlap).replace(BEARER, value).replace(PAIR, value);
  };
  if (overlap) return others(write);
  const keys = replaceApiKeys(text, fill);
  return keys === text ? others(write) : merged(text, [keys, others(fill)], write);
}

/* 바꾼 글들은 원래 글과 길이가 같다. 한 곳이라도 바뀐 글자를 이어진 만큼씩 write 로 바꾼다 */
function merged(text, filled, write) {
  const hidden = (i) => filled.some((t) => t[i] === FILL);
  let out = '';
  for (let from = 0, to = 0; from < text.length; from = to) {
    const run = hidden(from);
    for (to = from + 1; to < text.length && hidden(to) === run;) to++;
    out += run ? write(text.slice(from, to)) : text.slice(from, to);
  }
  return out;
}
