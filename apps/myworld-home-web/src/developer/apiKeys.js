/**
 * @작성자 : zemnnni
 * @파일명 : apiKeys
 * @작성일 : 2026-12-31
 * @설명 : 개발자 센터가 개인 API 키(docs/reference/open-api.md)를 다루는 규칙. 화면 없이 시험한다(apiKeys.test.js)
 */

export const DEVELOPER_PATH = '/developer';
export const API_KEYS_PATH = '/api/v1/users/me/api-keys';
export const NAME_MAX_LENGTH = 40;
/* 답이 이만큼 없으면 끊는다. 창이 잠긴 채 끝없이 남지 않게 한다 */
export const REQUEST_LIMIT_MS = 30000;
export const LOST_ANSWER_TEXT = '답을 받지 못했어요. 키가 만들어졌을 수도 있으니 아래 목록에 모르는 키가 있으면 끊고 새로 만들어 주세요.';

const RETRY_LATER = '잠시 뒤에 다시 해 주세요.';

/* 누르고 있는 Enter가 거듭 보내는 누름을 버린다. 첫 누름의 답이 온 뒤 새로 포커스를 받은 칸이나 단추를 다시 누르지 않게 한다 */
export const ignoreHeldEnter = (e) => { if (e.key === 'Enter' && e.repeat) e.preventDefault(); };

export const isDeveloperPath = (pathname) => pathname.replace(/\/+$/, '') === DEVELOPER_PATH;

/* 고를 것이 하나뿐이면 골라 두고, 둘 이상이면 비워 둔다 */
export const initialScopes = (scopes) => (scopes.length === 1 ? [scopes[0].scope] : []);

export const scopeText = (scopes, value) => scopes.find((s) => s.scope === value)?.description ?? value;

/* 보내기 전 검사. 고칠 칸과 문구, 없으면 null. 길이는 서버처럼 코드 포인트 수로 센다 */
export function checkForm({ name, chosen, password }) {
  const trimmed = name.trim();
  if (!trimmed) return { field: 'name', message: '이름을 적어 주세요.' };
  if ([...trimmed].length > NAME_MAX_LENGTH) return { field: 'name', message: `이름은 ${NAME_MAX_LENGTH}자까지 적을 수 있어요.` };
  if (chosen.length === 0) return { field: 'scopes', message: '할 수 있는 일을 하나 이상 골라 주세요.' };
  if (!password) return { field: 'password', message: '지금 비밀번호를 적어 주세요.' };
  return null;
}

/* Retry-After(초)를 "n분 뒤에 다시 해 주세요."로. 없거나 1분이 안 되면 "잠시 뒤에" */
export function retryText(seconds) {
  return seconds >= 60 ? `${Math.ceil(seconds / 60)}분 뒤에 다시 해 주세요.` : RETRY_LATER;
}

const FIELD_OF = { AUTH046: 'name', AUTH047: 'name', AUTH055: 'scopes' };

/*
 * 만들기 실패 → { lost: true } 또는 { field, message }.
 * lost는 키가 만들어졌는지 모르는 것이다: 답이 없거나(연결 끊김, 시간 초과) 서버가 5xx로 답했다. AUTH057만은 만들지 않았다는 답이다.
 */
export function createFailure(err) {
  const { status, code, detail, retryAfter } = err ?? {};
  if (!status || (status >= 500 && code !== 'AUTH057')) return { lost: true };
  if (status === 429 || code === 'AUTH057') return { field: null, message: `지금은 키를 만들 수 없어요. ${retryText(retryAfter)}` };
  if (code === 'AUTH058') return { field: 'password', message: '비밀번호가 맞지 않아요.' };
  return { field: FIELD_OF[code] ?? null, message: detail || `키를 만들지 못했어요. ${RETRY_LATER}` };
}

/* 끊기 실패 → 보일 문구. 이미 없는 키(AUTH054)는 끊긴 것이라 null */
export function revokeFailure(err) {
  if (err?.code === 'AUTH054') return null;
  return `키를 끊지 못했어요. ${retryText(err?.status === 429 ? err.retryAfter : null)}`;
}

export function sendExample(apiUrl, key) {
  return [
    `curl -X POST ${apiUrl}/api/v1/notify/send \\`,
    `  -H "X-Api-Key: ${key}" \\`,
    '  -H "Content-Type: application/json" \\',
    `  -d '{"title": "백업이 끝났어요", "body": "파일 12개"}'`,
  ].join('\n');
}
