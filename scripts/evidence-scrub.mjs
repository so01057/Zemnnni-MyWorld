/*
 * 증거 기록에서 로그인 값(토큰, 쿠키, 비밀번호, 키, 한 번 쓰는 코드)을 가린다. scripts/e2e-smoke.mjs 가 smoke-*.json 을 저장하기 직전에 한 번 부른다.
 *
 * 이름이 로그인 값인 칸은 글자·숫자뿐 아니라 그 아래의 배열·객체까지 가리고, 이름과 상관없이 토큰 모양인 글자도 가린다.
 * 가린 칸의 값이 다른 글에 섞여 있으면(주소에 맞게 바꿔 적은 모양 포함) 거기서도 가린다.
 * 단계, 주소, 상태, 오류 코드, 코드 표의 code, 나머지 응답은 그대로 두어 실패 원인을 볼 수 있다. 빈 값과 null, 참·거짓도 그대로 둔다(값이 오지 않은 것을 알 수 있다).
 */
import { scrubTokens } from './e2e-screens.mjs';

export const MASK = '<가림>';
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
const SLUG = /^(?=[\d-]*[a-z])[a-z\d]+(?:-[a-z\d]+)*$/;
const NOT_A_VALUE = /^(?:|null|true|false|undefined)$/i;

/* 이름과 구분 글자(HEAD), 그 바로 뒤의 값(VALUE). hidePairs 가 이어서 찾는다 */
/* JSON 으로 읽지 못한 원문에 든 "accessToken":"…", 숫자, 배열, 객체. 따옴표 앞에 \ 가 붙은 것(글 속의 JSON)도 본다 */
const JSON_HEAD = /(?<slash>\\?)"(?<name>[\w-]+)\k<slash>"(?<sep>\s*:\s*)/g;
const JSON_VALUE = /\[[^\]]*\]?|\{[^{}]*\}?|\\"(?:(?!\\").)*(?:\\")?|"(?:[^"\\]|\\.)*"?|-?\d[\w.+-]*/y;
/* 폼과 쿼리의 password=…, 주소에 맞게 바꿔 적은 password%3D… */
const PAIR_HEAD = /(?<![\w-])(?<name>[\w-]+)(?<sep>=|%3D)/gi;
const PAIR_VALUE = /(?:(?!%26)[^&\s"'<>)\]\\;,])+/iy;
/* 머리글과 로그의 password: … */
const LINE_HEAD = /(?<![\w-])(?<name>[\w-]+)(?<sep>\s*:\s*)/g;
const LINE_VALUE = /[^\s"',;&<>{}[\]\\]+/y;
const COOKIE_LINE = /(?<![\w-])((?:set-)?cookie\s*:\s*)[^\r\n"]+/gi;
const AUTH_LINE = /(?<![\w-])((?:proxy-)?authorization\s*:\s*)(?:([A-Za-z]+)\s+)?[^\s"',]+/gi;
const BEARER = /\b(Bearer(?:\s+|%20|\+))[\w.~+/=%-]{8,}/gi;
const BASIC = /\b(Basic(?:\s+|%20|\+))(?=[A-Za-z0-9+/%]*[0-9+/=%])[A-Za-z0-9+/=%]{8,}/g;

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
  return labels.length > 0 && keys.every((k) => ITEM_FIELDS.has(k)) && keys.some((k) => ITEM_MARKS.includes(k))
    && (SLUG.test(row.code) || labels.includes(row.code));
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
      const encoded = encodeURIComponent(s);
      for (const shape of [s, encoded, encoded.replaceAll('%20', '+'), JSON.stringify(s).slice(1, -1)]) found.add(shape);
    }
  }
  return [...found].filter((s) => s.length >= MIN_ECHO_WORD).sort((a, b) => b.length - a.length);
}

const escaped = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
function hideEchoes(text, shapes) {
  return shapes.reduce((t, s) => (s.length >= MIN_ECHO
    ? t.replaceAll(s, MASK)
    : t.replace(new RegExp(`(?<![A-Za-z0-9])${escaped(s)}(?![A-Za-z0-9])`, 'g'), MASK)), text);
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
    const masked = write(name, value, slash);
    if (masked === null) continue;
    out += text.slice(done, start) + masked;
    done = head.lastIndex;
  }
  return out + text.slice(done);
}

/* 글 속에서 이름이나 모양으로 알 수 있는 로그인 값 */
function hideNamed(text) {
  const lines = text
    .replace(BEARER, `$1${MASK}`)
    .replace(BASIC, `$1${MASK}`)
    .replace(COOKIE_LINE, `$1${MASK}`)
    .replace(AUTH_LINE, (_, head, scheme) => `${head}${scheme ? `${scheme} ` : ''}${MASK}`);
  const fields = hidePairs(lines, JSON_HEAD, JSON_VALUE, (name, value, slash) => {
    const bare = value.replace(/^\\?"|\\?"$/g, '');
    return NOT_A_VALUE.test(bare) || keepsCode(name, bare) ? null : `${slash}"${MASK}${slash}"`;
  });
  const pairs = hidePairs(fields, PAIR_HEAD, PAIR_VALUE, (name, value) => (keepsCode(name, value) ? null : MASK));
  return hidePairs(pairs, LINE_HEAD, LINE_VALUE, (name, value) => (NOT_A_VALUE.test(value) || NEVER_ECHO.test(value) || keepsCode(name, value) ? null : MASK));
}

export function scrubEvidence(record) {
  const shapes = echoes(secretsIn(record));
  const text = (s) => scrubTokens(hideNamed(hideEchoes(s, shapes)));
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
