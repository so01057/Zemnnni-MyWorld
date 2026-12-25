/**
 * @파일명 : authFlow
 * @설명 : 로그인 화면이 서버 응답을 문구로 바꾸는 규칙과 가입 뒤 자동 로그인 흐름(T-58f).
 *        - 화면이 쓰는 문구는 한 가지 말투("~어요/~주세요")다. 서버 예외 원문은 보이지 않는다.
 *        - 서버 문구(detail)는 서버가 사용자에게 보이려고 정한 글(messages.properties)일 때만 그대로 보인다.
 */

export const MSG = {
  network: '서버에 연결할 수 없어요. 네트워크를 확인하고 잠시 뒤 다시 시도해 주세요.',
  cookieBlocked: '이 브라우저가 쿠키를 막고 있어 로그인할 수 없어요. 쿠키를 허용한 뒤 다시 로그인해 주세요.',
  request: '요청하지 못했어요. 다시 시도해 주세요.',
  loginRequired: '아이디와 비밀번호를 입력해 주세요.',
  loginWrong: '아이디 또는 비밀번호가 맞지 않아요.',
  loginFailed: '로그인하지 못했어요. 잠시 뒤 다시 시도해 주세요.',
  registerRequired: '모든 항목을 입력해 주세요.',
  registerFailed: '가입하지 못했어요. 입력한 내용을 확인하고 다시 시도해 주세요.',
  nicknameRequired: '닉네임을 입력해 주세요.',
  linkFailed: '계정을 잇지 못했어요. 다시 시도해 주세요.',
  /* 서버의 AUTH018과 같은 글이다. 서버 문구와 함께 바꾼다 */
  pendingExpired: '인증 세션이 만료되었습니다. 다시 시도해 주세요.',
  signedUp: '가입됐어요. 로그인해 주세요.',
  tooLong: '입력한 값이 너무 길어요. 줄여서 다시 시도해 주세요.',
  badCharacter: '쓸 수 없는 문자가 들어 있어요. 지우고 다시 입력해 주세요.',
  busy: '지금은 처리할 수 없어요. 잠시 뒤 다시 시도해 주세요.',
};

/* 길이(AUTH046)와 문자(AUTH047)는 서버 문구가 어느 칸인지 알려 주므로 그대로 보이고, 없을 때만 화면 문구를 쓴다.
   잠시 뒤 다시 시도(AUTH048, 503)는 화면 문구를 쓴다 */
const VALUE_CODE = { AUTH046: MSG.tooLong, AUTH047: MSG.badCharacter };
const BUSY_CODE = 'AUTH048';

const textOf = (value) => (typeof value === 'string' ? value.trim() : '');

/* 값 검사와 잠시 뒤 다시 시도 코드의 문구. 다른 코드면 '' */
export function codeMessage(json) {
  const code = json?.code;
  if (code === BUSY_CODE) return MSG.busy;
  if (typeof code === 'string' && Object.hasOwn(VALUE_CODE, code)) return textOf(json.detail) || VALUE_CODE[code];
  return '';
}

/* 실패 응답의 문구. 아는 코드, 서버 문구(detail), fallback 순서다 */
export function failureMessage(json, fallback) {
  return codeMessage(json) || textOf(json?.detail) || fallback;
}

/* 본문이 JSON이 아니어도(프록시의 오류 화면 등) 예외를 던지지 않는다 */
export async function readJson(res) {
  try {
    return await res.json();
  } catch {
    return null;
  }
}

/* 아이디·비밀번호 로그인의 실패 문구. 401은 아이디가 있는지 알려 주지 않는 한 가지 글이다 */
export function loginFailureMessage(status, json) {
  if (status === 401) return MSG.loginWrong;
  return codeMessage(json) || MSG.loginFailed;
}

/* 가입 실패 문구. 값 검사 코드만 가려 알리고, 그 밖은 한 가지 글이다(이미 쓰는 아이디인지 알려 주지 않는다) */
export function registerFailureMessage(json) {
  return codeMessage(json) || MSG.registerFailed;
}

const JSON_POST = { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' } };

/* 가입한 뒤 같은 값으로 로그인한다. 돌려주는 값:
   - { status: 'in' }: 가입도 로그인도 됐다
   - { status: 'registered' }: 가입은 됐고 자동 로그인만 안 됐다(응답이 ok가 아니거나 연결 실패). 가입을 다시 보내지 않는다
   - { status: 'failed', message }: 가입이 안 됐다
   가입 요청 자체가 연결되지 않으면 fetch의 예외를 그대로 던진다(부르는 쪽이 네트워크 안내로 바꾼다) */
export async function signUpThenLogin({ authUrl, loginId, password, nickname, fetchImpl = fetch }) {
  const registered = await fetchImpl(`${authUrl}/api/v1/users`, { ...JSON_POST, body: JSON.stringify({ loginId, password, nickname }) });
  if (!registered.ok) return { status: 'failed', message: registerFailureMessage(await readJson(registered)) };
  try {
    const loggedIn = await fetchImpl(`${authUrl}/api/v1/auth/login`, { ...JSON_POST, body: JSON.stringify({ loginId, password }) });
    return { status: loggedIn.ok ? 'in' : 'registered' };
  } catch {
    return { status: 'registered' };
  }
}
