/*
 * 증거 기록에서 로그인 값(토큰, 쿠키, 비밀번호, 키, 한 번 쓰는 코드)을 가린다. scripts/e2e-smoke.mjs 가 smoke-*.json 을 저장하기 직전에 한 번 부른다.
 *
 * 이름이 로그인 값인 칸은 글자·숫자뿐 아니라 그 아래의 배열·객체까지 가리고, 이름과 상관없이 토큰 모양인 글자도 가린다.
 * 가린 칸의 값이 다른 글에 섞여 있으면(주소에 맞게 바꿔 적은 모양 포함) 거기서도 가린다.
 * 단계, 주소, 상태, 오류 코드, 코드 표의 code, 나머지 응답은 그대로 두어 실패 원인을 볼 수 있다. 빈 값과 null, 참·거짓도 그대로 둔다(값이 오지 않은 것을 알 수 있다).
 */
export const MASK = '<가림>';
/*
 * 가리는 동안에는 글자마다 이 글자로 바꿔 자리를 그대로 두고, 끝에서 이어진 것을 MASK 하나로 적는다.
 * 자리가 그대로라 규칙 묶음 둘(hideStrict, hideNamed)을 원래 글에 따로 대고 어느 쪽이든 가린 글자를 모두 가릴 수 있다.
 */
const FILL = '\uE000';
const fill = (s) => FILL.repeat(s.length);
const filled = (_, head, value) => head + fill(value);
/*
 * 이름은 정규식 하나로 찾지 않고, 이어진 글자([\w-]+)를 통째로 떼어 낸 뒤 secretName 으로 본다.
 * 한 정규식에 "아무 글자나"를 여러 번 겹쳐 쓰면 긴 입력에서 되짚는 횟수가 길이의 제곱, 세제곱으로 는다.
 */
/* 이름 어디에 있어도 로그인 값으로 보는 낱말 */
const PARTIAL = /token|password|passwd|pwd|secret|cookie|authorization|credential/i;
/* 이름이 이것이거나 이것으로 끝나면 로그인 값으로 본다 */
const EXACT = /^(?:pw|sid|otp|jsessionid)$/i;
const KEY_END = /(?:session[_-]?(?:id|key)|(?:api|app|access|auth|client|private|signing|encryption)[_-]?key)$/i;
/* 이름이 code, link, url 로 끝나고 그 앞에 이 낱말이 있으면 로그인 값으로 본다 */
const CODE_WORD = /invite|auth|verif|reset|otp|sms|email|login|recovery/i;
const LINK_WORD = /reset|magic|invite|verif|login|confirm/i;
function secretName(name) {
  if (!/^[\w-]+$/.test(name)) return false;
  if (PARTIAL.test(name) || EXACT.test(name) || KEY_END.test(name)) return true;
  const end = /(?:code|link|url)$/i.exec(name);
  return end !== null && (/^code$/i.test(end[0]) ? CODE_WORD : LINK_WORD).test(name.slice(0, end.index));
}
/* 이름이 code 뿐인 칸은 오류 코드(AUTH041, NOT_FOUND, 400)가 아닐 때만 가린다 */
const CODE_KEY = /^code$/i;
const ERROR_CODE = /^(?:[A-Z][A-Z_]*\d{0,4}|[a-z]+(?:[_.-][a-z]+)*|\d{1,5})$/;
/* 분류·시리즈·태그 같은 코드 표의 줄: 이름표와 표에만 있는 칸이 있고, 모르는 칸은 없다. 이런 줄의 code 는 로그인 값이 아니다 */
const ITEM_LABELS = ['name', 'title', 'codeName'];
const ITEM_MARKS = ['postCount', 'sortOrder', 'useYn', 'etcYn', 'category', 'description'];
const ITEM_FIELDS = new Set(['code', 'id', 'extJson', ...ITEM_LABELS, ...ITEM_MARKS]);
/* 스모크가 만드는 분류·시리즈·태그의 이름(e2e-smoke.mjs 의 run) */
const SMOKE_ITEM = /^(?:smoke|fresh)-[a-z0-9]{8}$/;
/* 코드 표의 code 로 볼 글: 소문자 낱말로 되어 있고(go-study, e2e, java21), 글자와 숫자가 길게 섞인 조각이 없다. 섞였으면 표의 줄이어도 가린다 */
const WORD = /^\p{L}+$/u;
const WORD_WITH_DIGITS = /^(?:\d{1,4}|[a-z\d]{1,3}|[a-z]{3,}\d{1,2})$/;
function wordy(code) {
  if (SMOKE_ITEM.test(code)) return true;
  if (typeof code !== 'string' || code !== code.toLowerCase()) return false;
  const pieces = code.split(/[^\p{L}\d]+/u).filter(Boolean);
  const mixed = pieces.filter((piece) => !WORD.test(piece));
  return /\p{L}/u.test(code) && mixed.length <= 1 && mixed.every((piece) => WORD_WITH_DIGITS.test(piece));
}
const NOT_A_VALUE = /^(?:|null|true|false|undefined)$/i;

/* 이미 가린 자리(FILL)를 넘어가면 그 뒤의 이름까지 값으로 먹으므로 거기서 멈춘다 */
/* 이름과 구분 글자(HEAD), 그 바로 뒤의 값(VALUE). hidePairs 가 이어서 찾는다 */
/* JSON 으로 읽지 못한 원문에 든 "accessToken":"…", 숫자, 배열, 객체. 따옴표 앞에 \ 가 붙은 것(글 속의 JSON)도 본다 */
const JSON_HEAD = /(?<slash>\\?)"(?<name>[\w-]+)\k<slash>"(?<sep>\s*:\s*)/g;
const JSON_VALUE = /\[[^\]]*\]?|\{[^{}]*\}?|\\"(?:(?!\\").)*(?:\\")?|"(?:[^"\\]|\\.)*"?|-?\d[\w.+-]*/y;
/* 폼과 쿼리의 password=…, 주소에 맞게 바꿔 적은 password%3D… */
const PAIR_HEAD = /(?<![\w-])(?<name>[\w-]+)(?<sep>=|%3D)/gi;
const PAIR_VALUE = /(?:(?!%26)[^&\s"'<>)\]\\;,\uE000])+/iy;
/* 머리글과 로그의 password: … */
const LINE_HEAD = /(?<![\w-])(?<name>[\w-]+)(?<sep>\s*:\s*)/g;
const LINE_VALUE = /[^\s"',;&<>{}[\]\\\uE000]+/y;
const COOKIE_LINE = /(?<![\w-])((?:set-)?cookie\s*:\s*)([^\r\n"]+)/gi;
const AUTH_LINE = /(?<![\w-])((?:proxy-)?authorization\s*:\s*)((?:[A-Za-z]+\s+)?)([^\s"',]+)/gi;
const BEARER = /\b(Bearer(?:\s+|%20|\+))([\w.~+/=%-]{8,})/gi;
const BASIC = /\b(Basic(?:\s+|%20|\+))(?=[A-Za-z0-9+/%]*[0-9+/=%])([A-Za-z0-9+/=%]{8,})/g;

/*
 * hideStrict 의 규칙. 이름이 이 낱말로 끝나는 칸과 토큰 모양 글자만 보되, 값이 끝나는 자리를 넓게 잡는다.
 * 토큰 모양은 scripts/e2e-screens.mjs 의 scrubTokens 와 같다. 달라지지 않는지 시험이 본다.
 */
const STRICT_KEY = /^[\w-]*(?:token|password|passwd|secret|cookie|authorization)$/i;
const STRICT_FIELD = /("[\w-]*(?:token|password|passwd|secret|cookie|authorization)"\s*:\s*")((?:[^"\\]|\\.)+)/gi;
const STRICT_BEARER = /\b(Bearer\s+)([\w.~+/=-]{8,})/gi;
const STRICT_PAIR = /\b((?:(?:access|refresh)_?token|token)=)([^&\s"'<>)\]\uE000]+)/gi;
/* 점 셋으로 나뉜 토큰의 첫 조각이 될 수 있는 자리와 나머지. 이어진 글자의 처음에서만 찾아 긴 글에서도 한 번만 훑는다 */
const JWT_FIRST = /(?<![\w-])[\w-]+(?=\.[\w-]{8,}\.)/g;
const JWT_START = /\beyJ[\w-]{8,}$/;
const JWT_REST = /\.[\w-]{8,}\.[\w-]*/y;

/* 이보다 짧은 값은 다른 글의 한가운데에서는 찾아 가리지 않는다. 상관없는 글자까지 지워진다 */
const MIN_ECHO = 6;
/* 이 길이부터는 앞뒤가 글자·숫자가 아닌 자리에서만 찾아 가린다 */
const MIN_ECHO_WORD = 3;
/* 쿠키처럼 이름=값 이 이어진 값은 이 길이 이상인 값 조각도 찾아 가린다 */
const MIN_ECHO_PIECE = 12;
const NEVER_ECHO = /^(?:bearer|basic|null|true|false|undefined)$/i;

const leaf = (value) => ['string', 'number'].includes(typeof value) && value !== '';
/* 숫자는 짧으면 다른 글에서 찾지 않는다 */
const echoed = (value) => typeof value === 'string' || String(value).length >= MIN_ECHO;
const container = (value) => value !== null && typeof value === 'object';
const keepsCode = (name, value) => CODE_KEY.test(name) && ERROR_CODE.test(String(value));
function codeItem(row) {
  const keys = Object.keys(row);
  const labels = ITEM_LABELS.map((k) => row[k]).filter((v) => typeof v === 'string' && v !== '');
  return labels.length > 0 && keys.every((k) => ITEM_FIELDS.has(k)) && keys.some((k) => ITEM_MARKS.includes(k)) && wordy(row.code);
}
/* row 는 key 칸이 든 객체다 */
function hidden(key, value, row) {
  if (secretName(key)) return leaf(value) || container(value);
  return CODE_KEY.test(key) && leaf(value) && !keepsCode(key, value) && !codeItem(row);
}

function leavesIn(value, found) {
  if (leaf(value)) { if (echoed(value)) found.add(String(value)); }
  else if (container(value)) for (const v of Object.values(value)) leavesIn(v, found);
  return found;
}

function secretsIn(value, found = new Set()) {
  if (container(value)) {
    for (const [key, v] of Object.entries(value)) {
      if (hidden(key, v, value)) leavesIn(v, found);
      else secretsIn(v, found);
    }
  }
  return found;
}

/* 가린 칸의 값마다 다른 글에서 찾을 모양: 그대로, 주소에 맞게 바꿔 적은 것, JSON 글 속에 적은 것, 이름=값 조각 */
function echoes(secrets) {
  const found = new Set();
  for (const secret of secrets) {
    if (secret === MASK || NEVER_ECHO.test(secret)) continue;
    const pieces = secret.includes('=') ? secret.split(/;\s*/).map((p) => p.slice(p.indexOf('=') + 1)).filter((p) => p.length >= MIN_ECHO_PIECE) : [];
    for (const s of [secret, ...pieces]) {
      const encoded = encodeURIComponent(s.toWellFormed());
      for (const shape of [s, encoded, encoded.replaceAll('%20', '+'), JSON.stringify(s).slice(1, -1)]) found.add(shape);
    }
  }
  return [...found].filter((s) => s.length >= MIN_ECHO_WORD).sort((a, b) => b.length - a.length);
}

const escaped = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
function hideEchoes(text, shapes) {
  return shapes.reduce((t, s) => (s.length >= MIN_ECHO
    ? t.replaceAll(s, fill(s))
    : t.replace(new RegExp(`(?<![A-Za-z0-9])${escaped(s)}(?![A-Za-z0-9])`, 'g'), fill(s))), text);
}

function strictSecretsIn(value, found = new Set()) {
  if (container(value)) {
    for (const [key, v] of Object.entries(value)) {
      if (STRICT_KEY.test(key) && leaf(v)) found.add(String(v));
      else strictSecretsIn(v, found);
    }
  }
  return found;
}

function hideJwt(text) {
  let out = '';
  let done = 0;
  for (const m of text.matchAll(JWT_FIRST)) {
    const at = m[0].search(/\beyJ/);
    if (at < 0 || !JWT_START.test(m[0].slice(at))) continue;
    JWT_REST.lastIndex = m.index + m[0].length;
    const end = JWT_REST.lastIndex + JWT_REST.exec(text)[0].length;
    const from = Math.max(done, m.index + at);
    out += text.slice(done, from) + FILL.repeat(end - from);
    done = end;
  }
  return out + text.slice(done);
}

/* 이름과 상관없이 토큰 모양인 글자 */
const hideTokens = (text) => hideJwt(text).replace(STRICT_BEARER, filled).replace(STRICT_PAIR, filled);

function hideStrict(text, secrets) {
  return hideTokens(secrets.reduce((t, s) => t.replaceAll(s, fill(s)), text).replace(STRICT_FIELD, filled));
}

/* 이름이 로그인 값인 자리의 값을 가린다. 이름이 아니면 그 이름 바로 뒤부터 다시 찾는다 */
function hidePairs(text, head, valueAt, write) {
  let out = '';
  let done = 0;
  head.lastIndex = 0;
  for (let m = head.exec(text); m; m = head.exec(text)) {
    const { slash = '', name } = m.groups;
    const start = m.index + m[0].length;
    valueAt.lastIndex = start;
    const value = secretName(name) || CODE_KEY.test(name) ? valueAt.exec(text)?.[0] : undefined;
    if (value === undefined) {
      head.lastIndex = start - m.groups.sep.length - (head === JSON_HEAD ? slash.length + 1 : 0);
      continue;
    }
    head.lastIndex = start + value.length;
    const masked = write(name, value);
    if (masked === null) continue;
    out += text.slice(done, start) + masked;
    done = head.lastIndex;
  }
  return out + text.slice(done);
}

/* 글 속에서 이름이나 모양으로 알 수 있는 로그인 값 */
function hideNamed(text) {
  const lines = text
    .replace(BEARER, filled)
    .replace(BASIC, filled)
    .replace(COOKIE_LINE, filled)
    .replace(AUTH_LINE, (_, head, scheme, value) => head + scheme + fill(value));
  const fields = hidePairs(lines, JSON_HEAD, JSON_VALUE, (name, value) => {
    const [, open, bare, close] = /^(\\?"|)([^]*?)(\\?"|)$/.exec(value);
    return NOT_A_VALUE.test(bare) || keepsCode(name, bare) ? null : open + fill(bare) + close;
  });
  const pairs = hidePairs(fields, PAIR_HEAD, PAIR_VALUE, (name, value) => (keepsCode(name, value) ? null : fill(value)));
  return hideTokens(hidePairs(pairs, LINE_HEAD, LINE_VALUE, (name, value) => (NOT_A_VALUE.test(value) || NEVER_ECHO.test(value) || keepsCode(name, value) ? null : fill(value))));
}

/* 길이가 같은 두 글에서 어느 쪽이든 가려진 글자를 모두 가리고, 이어진 것을 MASK 하나로 적는다 */
function merged(a, b) {
  let out = '';
  let from = 0;
  while (from < a.length) {
    const hiddenRun = a[from] === FILL || b[from] === FILL;
    let to = from + 1;
    while (to < a.length && (a[to] === FILL || b[to] === FILL) === hiddenRun) to++;
    out += hiddenRun ? MASK : a.slice(from, to);
    from = to;
  }
  return out;
}

export function scrubEvidence(record) {
  const shapes = echoes(secretsIn(record));
  const strict = [...strictSecretsIn(record)].filter((s) => s.length >= MIN_ECHO && s !== MASK).sort((a, b) => b.length - a.length);
  const text = (s) => merged(hideStrict(s, strict), hideNamed(hideEchoes(s, shapes)));
  const mask = (value) => {
    if (leaf(value)) return MASK;
    if (Array.isArray(value)) return value.map(mask);
    if (container(value)) return Object.fromEntries(Object.entries(value).map(([key, v]) => [text(key), mask(v)]));
    return value;
  };
  const walk = (value) => {
    if (typeof value === 'string') return text(value);
    if (Array.isArray(value)) return value.map(walk);
    if (container(value)) return Object.fromEntries(Object.entries(value).map(([key, v]) => [text(key), hidden(key, v, value) ? mask(v) : walk(v)]));
    return value;
  };
  return walk(record);
}
