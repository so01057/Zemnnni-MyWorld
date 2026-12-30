/*
 * 증거 기록에서 로그인 값(토큰, 쿠키, 비밀번호, 키, 한 번 쓰는 코드)을 가린다. scripts/e2e-smoke.mjs 가 smoke-*.json 을 저장하기 직전에 한 번 부른다.
 *
 * 이름이 로그인 값인 칸은 글자·숫자뿐 아니라 그 아래의 배열·객체까지 가리고, 이름과 상관없이 토큰 모양인 글자도 가린다.
 * 가린 칸의 값이 다른 글에 섞여 있으면(주소에 맞게 바꿔 적은 모양 포함) 거기서도 가린다.
 * 단계, 주소, 상태, 오류 코드, 코드 표의 code, 나머지 응답은 그대로 두어 실패 원인을 볼 수 있다. 빈 값과 null, 참·거짓도 그대로 둔다(값이 오지 않은 것을 알 수 있다).
 */
import { replaceTokens } from './token-shapes.mjs';
import { replaceApiKeys } from './token-shapes.mjs';

export const MASK = '<가림>';
/*
 * 가리는 동안에는 글자마다 이 글자로 바꿔 자리를 그대로 두고, 끝에서 이어진 것을 MASK 하나로 적는다.
 * 자리가 그대로라 규칙 묶음(hideStrict, hideNamed, hideWide, hideUserinfo, hidePlaced)을 원래 글에 따로 대고 어느 쪽이든 가린 글자를 모두 가릴 수 있다.
 * 묶음끼리 서로의 결과를 보지 않으므로, 규칙을 hideWide 에 더해도 앞의 묶음이 가리던 것은 그대로 가려진다.
 */
const FILL = '\uE000';
/* 원래 글에 든 FILL 은 가린 자리로 잘못 읽히므로, 다른 글자로 바꾼 글에도 규칙을 댄다 */
const withoutFill = (s) => s.replaceAll(FILL, '\uFFFD');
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
/* secretName 에 더해 로그인 값으로 보는 이름. _ 와 - 를 빼고 소문자로 바꿔 견준다. 비밀이 아닌 값이 흔한 이름은 일부러 넣지 않았다 */
const WIDE_NAME = /^(?:session|pin|ticket|bearer|salt|p256dh)$|(?:pincode|devicecode|usercode|signature|nonce|verifier|passphrase|passcode|jwt|dsn|webhookurl|databaseurl)$|csrf|xsrf|비밀번호|인증번호|인증코드/;
const wideName = (name) => secretName(name) || WIDE_NAME.test(name.replace(/[_-]/g, '').toLowerCase());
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
 * 토큰 모양은 token-shapes.mjs 에 있다.
 */
const STRICT_KEY = /^[\w-]*(?:token|password|passwd|secret|cookie|authorization)$/i;
const STRICT_FIELD = /("[\w-]*(?:token|password|passwd|secret|cookie|authorization)"\s*:\s*")((?:[^"\\]|\\.)+)/gi;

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
/* 이름과 값을 나눠 적은 머리글: { name: 이름, value: 값 } 의 값 칸과, [[이름, 값], …] */
const NAME_KEY = /^(?:name|key|header)$/i;
const VALUE_KEY = /^values?$/i;
const namedValue = (key, row) => VALUE_KEY.test(key) && Object.entries(row).some(([k, v]) => NAME_KEY.test(k) && typeof v === 'string' && wideName(v));
const headerPairs = (value) => Array.isArray(value) && value.length > 0 && value.every((pair) => Array.isArray(pair) && pair.length === 2 && typeof pair[0] === 'string');
/* 개인 API 키 만들기의 답: keyPrefix 와 나란한 key 칸 */
const createdKey = (key, row) => key === 'key' && Object.hasOwn(row, 'keyPrefix');
/* row 는 key 칸이 든 객체다. wide 가 아니면 hideNamed 가 보는 이름만 본다 */
function hidden(key, value, row, wide = true) {
  if (wide ? wideName(key) || namedValue(key, row) || createdKey(key, row) : secretName(key)) return leaf(value) || container(value);
  return CODE_KEY.test(key) && leaf(value) && !keepsCode(key, value) && !codeItem(row);
}

/* 이름만으로는 가리지 않지만 자리로 알아보는 칸: 웹 푸시 구독 모양의 객체 안. 쿼리의 자리는 hidePlaced 가 본다 */
const PUSH_NAME = /^(?:endpoint|auth|keys?)$/i;
function pushRow(row) {
  if (Array.isArray(row)) return false;
  const has = (rule, fits = () => true) => Object.entries(row).some(([k, v]) => rule.test(k) && fits(v));
  return has(/^p256dh$/i) || (has(/^endpoint$/i) && (has(/^auth$/i) || has(/^keys$/i, container)));
}
const placed = (key, row) => PUSH_NAME.test(key) && pushRow(row);

function placedIn(value, found = new Set()) {
  if (container(value)) {
    for (const [key, v] of Object.entries(value)) {
      if (placed(key, value)) leavesIn(v, found);
      else placedIn(v, found);
    }
  }
  return found;
}

function leavesIn(value, found) {
  if (leaf(value)) { if (echoed(value)) found.add(String(value)); }
  else if (container(value)) for (const v of Object.values(value)) leavesIn(v, found);
  return found;
}

function secretsIn(value, wide, found = new Set()) {
  if (wide && headerPairs(value)) {
    for (const [name, v] of value) {
      if (wideName(name)) leavesIn(v, found);
      else secretsIn(v, wide, found);
    }
  } else if (container(value)) {
    for (const [key, v] of Object.entries(value)) {
      if (hidden(key, v, value, wide)) leavesIn(v, found);
      else secretsIn(v, wide, found);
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

/* 이름과 상관없이 토큰 모양인 글자 */
const hideTokens = (text) => replaceTokens(text, fill, { overlap: true });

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

/*
 * hideWide 의 규칙. 이름은 한글도 보고, 이름과 값이 작은따옴표로 싸였거나 따옴표가 없어도, 구분 글자 앞뒤가 비어도 찾는다.
 * 따옴표가 없는 값은 빈칸, 쉼표, 세미콜론을 넘어 다음 칸(이름과 구분 글자)이나 줄 끝까지로 본다.
 */
const WIDE_HEAD = /(?<![\p{L}\w-])(?<name>[\p{L}\w-]+)(?:\\*["'])?(?<sep>\s*(?:[:=]+|%3D|%3A)\s*)/giu;
const QUOTED = /(?<open>\\?["'])(?<body>(?:(?!\k<open>)(?:\\[^\r\n]|[^\\\r\n]))*)/uy;
const GROUP = /\[[^\]]*\]?|\{[^{}]*\}?/uy;
/* 한 줄이 모두 값인 머리글. 값 안의 이름="…" 은 넘어가고, 그 밖의 큰따옴표에서 끝난다 */
const WHOLE_LINE = /(?:authorization|cookie)$/i;
const LINE_REST = /(?:=\\?"[^"\r\n]*"?|(?!\\[nr"'])[^\r\n"])+/uy;
const SCHEME = /(?:basic|bearer|digest|token|apikey|negotiate)[^\S\r\n]+/iuy;
/* 따옴표가 없는 값의 이어진 글자(이미 가린 MASK 포함). 따옴표와 괄호는 바로 뒤가 글자일 때만 값의 일부로 본다 */
const BARE = /(?:<가림>|[^\s,;&"'<>(){}[\]\\]|['(){}[\]](?=[\p{L}\w])|<(?![a-z/!])|\\(?![nr"']))+/iuy;
const BARE_ENCODED = /(?:(?!%26)[^\s,;&"'<>(){}[\]\\])+/iuy;
const GAP = /(?:[^\S\r\n]|[,;])+/uy;
/* 머리글과 로그의 값에서는 & 도 값의 일부일 수 있다 */
const GAP_AMP = /(?:[^\S\r\n]|[,;&])+/uy;
/* 빈칸 뒤에서 값이 끝난 것으로 보는 자리: 다음 칸의 이름, 새 묶음의 시작 */
const NEXT_FIELD = /[{[]|\\?["']?[\p{L}_][\p{L}\w-]*\\?["']?[^\S\r\n]*(?::|=(?![=\s,;&]|$))/uy;
const INNER_QUOTE = /"(?=[\p{L}\w])/uy;

const endOf = (rule, text, at) => {
  rule.lastIndex = at;
  return rule.test(text) ? rule.lastIndex : at;
};

function bareEnd(text, start, sep) {
  if (sep.includes('%')) return endOf(BARE_ENCODED, text, start);
  let end = endOf(BARE, text, start);
  if (NOT_A_VALUE.test(text.slice(start, end))) return start;
  for (;;) {
    const next = endOf(sep.includes('=') ? GAP : GAP_AMP, text, end);
    if (next === end || endOf(NEXT_FIELD, text, next) > next) return end;
    const more = endOf(BARE, text, endOf(INNER_QUOTE, text, next));
    if (more === next) return end;
    end = more;
  }
}

/* 이름 바로 뒤, start 에서 시작하는 값의 [처음, 끝] */
function wideValue(text, start, name, sep) {
  QUOTED.lastIndex = start;
  const quoted = QUOTED.exec(text);
  if (quoted) {
    const { open, body } = quoted.groups;
    const from = start + open.length;
    return [from, NOT_A_VALUE.test(body) ? from : from + body.length];
  }
  if (/[\r\n]/.test(sep)) return [start, start];
  if (WHOLE_LINE.test(name) && sep.includes(':')) {
    const from = endOf(SCHEME, text, start);
    return [from, endOf(LINE_REST, text, from)];
  }
  const group = endOf(GROUP, text, start);
  return [start, group > start ? group : bareEnd(text, start, sep)];
}

/* %26 의 26 과 줄바꿈을 적은 \n 의 n 은 뒤의 이름에 붙어 있어도 이름이 아니다 */
function bareName(text, at, name) {
  if (text[at - 1] === '%') return name.replace(/^[\da-f]{2}/i, '');
  return text[at - 1] === '\\' ? name.replace(/^[nrt]/, '') : name;
}

/* 이름이 secret(이름) 인 칸의 값을 가린다 */
function hideFields(text, secret) {
  let out = '';
  let done = 0;
  WIDE_HEAD.lastIndex = 0;
  for (let m = WIDE_HEAD.exec(text); m; m = WIDE_HEAD.exec(text)) {
    const { name, sep } = m.groups;
    WIDE_HEAD.lastIndex = m.index + name.length;
    if (!secret(name) && !secret(bareName(text, m.index, name))) continue;
    /* 주소의 쿼리에서 = 바로 뒤가 빈칸이면 빈 값이다 */
    if (/[?&]/.test(text[m.index - 1] ?? '') && /^=\s/.test(sep)) continue;
    const [from, to] = wideValue(text, m.index + m[0].length, name, sep);
    if (to === from) continue;
    out += text.slice(done, from) + fill(text.slice(from, to));
    done = to;
    WIDE_HEAD.lastIndex = to;
  }
  return out + text.slice(done);
}

const hideWide = (text) => hideFields(text, wideName);

/* 글 속의 구독: 구독에만 있는 이름이 있거나, 두 이름이 함께 있다 */
const PUSH_TEXT = [/p256dh/i, /(?<![\w-])endpoint\\*["']?\s*[:=]/i, /(?<![\w-])auth\\*["']?\s*[:=]/i];
const pushText = (text) => {
  const [only, ...pair] = PUSH_TEXT;
  return only.test(text) || pair.every((rule) => rule.test(text));
};
/* 주소의 쿼리에 든 값. 주소에 맞게 바꿔 적은 쿼리에서는 %26 에서 끝난다 */
const QUERY_VALUE = /([?&#](?:auth|key|service[_-]?key|endpoint)=)((?:[^\s&#"'<>\\]|\\(?![nrt"']))+)/gi;
const QUERY_VALUE_ENCODED = /(%(?:3F|26|23)(?:auth|key|service[_-]?key|endpoint)(?:=|%3D))((?:(?!%26)[^\s&#"'<>\\])+)/gi;
/* 서비스 이름, 설정 이름, 오류 코드처럼 낱말로 된 값은 남긴다 */
function plainValue(value) {
  if (!/%(?![\da-f]{2})/i.test(value) && URL.canParse(`http://localhost/?v=${value}`)) {
    const read = new URL(`http://localhost/?v=${value}`).searchParams.get('v');
    return ERROR_CODE.test(read) || wordy(read);
  }
  return false;
}
const filledUnlessPlain = (all, head, value) => (plainValue(value) ? all : filled(all, head, value));

/* 자리로 알아보는 값을 가린 글들 */
function hidePlaced(text) {
  const queries = [text.replace(QUERY_VALUE, filledUnlessPlain), text.replace(QUERY_VALUE_ENCODED, filledUnlessPlain)];
  if (pushText(text)) queries.push(hideFields(text, (name) => PUSH_NAME.test(name)));
  if (text.includes('keyPrefix')) queries.push(hideFields(text, (name) => name === 'key'));
  return queries;
}

/* X-Api-Key 헤더를 이름: 값 이 아닌 꼴로 적은 것: 따옴표 묶음 둘, 화살표, 탭 */
const API_KEY_ARG = /(?<![\w-])(x[-_]api[-_]key(?:\\*["'])?(?:\s*(?:,|->|=>)\s*\\*["']|[ \t]+\\*["']|\t))([^"'\\\r\n\t\uE000]+)/gi;

/* 주소의 이름:비밀번호@ 에서 비밀번호. 쌍점이 없으면 @ 앞을 모두 가린다 */
const USERINFO = /(?<=:\/\/)([^\s/?#"'<>:@]*:)?([^\s/?#"'<>]+)(?=@)/g;
const hideUserinfo = (text) => text.replace(USERINFO, (_, user = '', value) => user + fill(value));

/* 길이가 같은 글들에서 한 곳이라도 가려진 글자를 모두 가리고, 이어진 것을 MASK 하나로 적는다 */
function merged(texts) {
  const [first] = texts;
  const hiddenAt = (i) => texts.some((t) => t[i] === FILL);
  let out = '';
  let from = 0;
  while (from < first.length) {
    const hiddenRun = hiddenAt(from);
    let to = from + 1;
    while (to < first.length && hiddenAt(to) === hiddenRun) to++;
    out += hiddenRun ? MASK : first.slice(from, to);
    from = to;
  }
  return out;
}

export function scrubEvidence(record) {
  const shapes = echoes(secretsIn(record, false));
  const known = new Set(shapes);
  const wideShapes = echoes(secretsIn(record, true)).filter((s) => !known.has(s));
  const placedShapes = echoes(placedIn(record)).map(withoutFill);
  const strict = [...strictSecretsIn(record)].filter((s) => s.length >= MIN_ECHO && s !== MASK).sort((a, b) => b.length - a.length);
  const text = (raw) => {
    const s = withoutFill(raw);
    const narrow = [hideStrict(raw, strict), hideNamed(hideEchoes(raw, shapes))];
    if (s !== raw) narrow.push(hideStrict(s, strict.map(withoutFill)), hideNamed(hideEchoes(s, shapes.map(withoutFill))));
    return merged([...narrow, hideEchoes(s, wideShapes.map(withoutFill)), hideWide(s), hideUserinfo(s), hideEchoes(s, placedShapes), ...hidePlaced(s), replaceApiKeys(s, fill), s.replace(API_KEY_ARG, filled)]);
  };
  const mask = (value) => {
    if (leaf(value)) return MASK;
    if (Array.isArray(value)) return value.map(mask);
    if (container(value)) return Object.fromEntries(Object.entries(value).map(([key, v]) => [text(key), mask(v)]));
    return value;
  };
  const walk = (value) => {
    if (typeof value === 'string') return text(value);
    if (headerPairs(value)) return value.map(([name, v]) => [text(name), wideName(name) ? mask(v) : walk(v)]);
    if (Array.isArray(value)) return value.map(walk);
    if (container(value)) return Object.fromEntries(Object.entries(value).map(([key, v]) => [text(key), hidden(key, v, value) || placed(key, value) ? mask(v) : walk(v)]));
    return value;
  };
  return walk(record);
}
