/*
 * 증거 기록에서 로그인 값(토큰, 쿠키, 비밀번호)을 가린다. scripts/e2e-smoke.mjs 가 smoke-*.json 을 저장하기 직전에 한 번 부른다.
 *
 * 이름이 로그인 값인 칸의 글자와, 이름과 상관없이 토큰 모양인 글자를 가린다. 가린 칸의 값이 다른 글에 섞여 있으면 거기서도 가린다.
 * 단계, 주소, 상태, 오류 코드, 나머지 응답은 그대로 두어 실패 원인을 볼 수 있다. 빈 값과 null 도 그대로 둔다(값이 오지 않은 것을 알 수 있다).
 */
import { scrubTokens } from './e2e-screens.mjs';

export const MASK = '<가림>';
const SECRET_NAME = String.raw`[\w-]*(?:token|password|passwd|secret|cookie|authorization)`;
const SECRET_KEY = new RegExp(`^${SECRET_NAME}$`, 'i');
/* JSON 으로 읽지 못한 원문에 든 "accessToken":"…" */
const SECRET_FIELD = new RegExp(String.raw`("${SECRET_NAME}"\s*:\s*)"(?:[^"\\]|\\.)+"?`, 'gi');
/* 이보다 짧은 값은 다른 글에서 찾아 가리지 않는다. 상관없는 글자까지 지워진다 */
const MIN_ECHO = 6;

const hidden = (key, value) => SECRET_KEY.test(key) && ['string', 'number'].includes(typeof value) && value !== '';

function secretsIn(value, found = new Set()) {
  if (value && typeof value === 'object') {
    for (const [key, v] of Object.entries(value)) {
      if (hidden(key, v)) found.add(String(v));
      else secretsIn(v, found);
    }
  }
  return found;
}

export function scrubEvidence(record) {
  const secrets = [...secretsIn(record)].filter((s) => s.length >= MIN_ECHO && s !== MASK).sort((a, b) => b.length - a.length);
  const text = (s) => scrubTokens(secrets.reduce((t, secret) => t.replaceAll(secret, MASK), s).replace(SECRET_FIELD, `$1"${MASK}"`));
  const walk = (value) => {
    if (typeof value === 'string') return text(value);
    if (Array.isArray(value)) return value.map(walk);
    if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value).map(([key, v]) => [text(key), hidden(key, v) ? MASK : walk(v)]));
    return value;
  };
  return walk(record);
}
