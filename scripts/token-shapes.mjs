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

/* 토큰 모양 글자를 write(글자)로 바꾼다. overlap 이면 앞 토큰의 둘째, 셋째 조각에서 다시 시작하는 토큰도 이어서 바꾼다 */
export function replaceTokens(text, write, { overlap = false } = {}) {
  const value = (_, head, token) => head + write(token);
  return replaceJwt(text, write, overlap).replace(BEARER, value).replace(PAIR, value);
}
