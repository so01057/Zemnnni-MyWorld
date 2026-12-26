/**
 * @파일명 : authFlow
 * @설명 : 로그인 화면이 서버 응답을 문구로 바꾸는 규칙과 가입 뒤 자동 로그인 흐름(T-58f).
 *        - 화면이 쓰는 문구는 한 가지 말투("~어요/~주세요")다. 서버 예외 원문은 보이지 않는다.
 *        - 서버 문구(detail)는 화면이 아는 코드일 때만 그대로 보인다. 모르는 코드이거나 코드가 없으면 화면의 기본 문구다.
 */

export const MSG = {
  network: '서버에 연결할 수 없어요. 네트워크를 확인하고 잠시 뒤 다시 시도해 주세요.',
  cookieBlocked: '이 브라우저가 쿠키를 막고 있어 로그인할 수 없어요. 쿠키를 허용한 뒤 다시 로그인해 주세요.',
  request: '요청하지 못했어요. 다시 시도해 주세요.',
  loginRequired: '아이디와 비밀번호를 입력해 주세요.',
  loginWrong: '아이디 또는 비밀번호가 맞지 않아요.',
  loginFailed: '로그인하지 못했어요. 잠시 뒤 다시 시도해 주세요.',
  loginRejected: '로그인하지 못했어요. 입력한 내용을 확인하고 다시 시도해 주세요.',
  accountUnavailable: '쓸 수 없는 계정이에요. 관리자에게 문의해 주세요.',
  registerRequired: '모든 항목을 입력해 주세요.',
  registerFailed: '가입하지 못했어요. 입력한 내용을 확인하고 다시 시도해 주세요.',
  registerUnavailable: '가입하지 못했어요. 잠시 뒤 다시 시도해 주세요.',
  loginIdTaken: '이미 쓰는 아이디예요. 다른 아이디를 넣어 주세요.',
  loginIdCharacters: '아이디에는 영문 소문자, 숫자, _ . - 만 쓸 수 있어요.',
  loginIdTooShort: '아이디는 4자 이상이어야 해요.',
  loginIdTooLong: '아이디는 30자까지 쓸 수 있어요.',
  nicknameRequired: '닉네임을 입력해 주세요.',
  linkFailed: '계정을 잇지 못했어요. 다시 시도해 주세요.',
  /* 서버의 AUTH018과 같은 글이다. 서버 문구와 함께 바꾼다 */
  pendingExpired: '인증 세션이 만료됐어요. 다시 시도해 주세요.',
  signedUp: '가입됐어요. 로그인해 주세요.',
  tooLong: '입력한 값이 너무 길어요. 줄여서 다시 시도해 주세요.',
  badCharacter: '쓸 수 없는 문자가 들어 있어요. 지우고 다시 입력해 주세요.',
  busy: '지금은 처리할 수 없어요. 잠시 뒤 다시 시도해 주세요.',
};

/* 길이(AUTH046)와 문자(AUTH047)는 서버 문구가 어느 칸인지 알려 주므로 그대로 보이고, 없을 때만 화면 문구를 쓴다.
   잠시 뒤 다시 시도(AUTH048, 503)는 화면 문구를 쓴다 */
const VALUE_CODE = { AUTH046: MSG.tooLong, AUTH047: MSG.badCharacter };
const BUSY_CODE = 'AUTH048';
/* 정지·탈퇴한 계정. 로그인은 비밀번호가 맞을 때만 AUTH002(401)를 준다 */
const ACCOUNT_CODES = ['AUTH002', 'AUTH013'];
const LOGIN_ID_TAKEN_CODE = 'AUTH010';
const NICKNAME_REQUIRED_CODE = 'AUTH016';
/* 새 아이디가 짧다. 아이디에만 쓰는 코드다 */
const LOGIN_ID_SHORT_CODE = 'AUTH049';
/* 소셜 확인·잇기·가입에서 auth가 주는 코드(OAuthPendingService). 이 코드의 서버 문구만 그대로 보인다:
   009 회원 없음, 013 쓸 수 없는 계정, 014 가입 먼저, 015 토큰 없음, 016 닉네임 없음, 017·045 이미 가입된 소셜 계정,
   018 대기 정보 만료, 044 이미 가입된 이메일 */
const SOCIAL_CODES = ['AUTH009', 'AUTH013', 'AUTH014', 'AUTH015', 'AUTH016', 'AUTH017', 'AUTH018', 'AUTH044', 'AUTH045'];
/* 409·410이 아니어도 다시 누를 까닭이 없는 확인 거절: 계정이 없어졌거나(404) 쓸 수 없게 됐다(403) */
const CONFIRM_ENDED_CODES = ['AUTH009', 'AUTH013'];

const textOf = (value) => (typeof value === 'string' ? value.trim() : '');

/* 값 검사와 잠시 뒤 다시 시도 코드의 문구. 다른 코드면 '' */
export function codeMessage(json) {
  const code = json?.code;
  if (code === BUSY_CODE) return MSG.busy;
  if (typeof code === 'string' && Object.hasOwn(VALUE_CODE, code)) return textOf(json.detail) || VALUE_CODE[code];
  return '';
}

/* 소셜 확인·잇기·가입 실패의 문구. 아는 코드일 때만 서버 문구(detail)를 쓰고, 나머지는 fallback이다 */
export function failureMessage(json, fallback) {
  return codeMessage(json) || (SOCIAL_CODES.includes(json?.code) && textOf(json.detail)) || fallback;
}

/* 소셜 로그인 확인·잇기 확인(confirm)이 안 됐을 때 갈 화면과 문구. status가 없으면 연결되지 않은 것이다.
   - next 'login': 다시 눌러도 같은 거절이다(409, 410, 없어졌거나 쓸 수 없는 계정). 로그인 화면으로 돌아간다
   - next 'stay': 다시 누르면 될 수 있다(5xx, 네트워크 오류 등). 확인 화면에 남는다 */
export function confirmFailure(status, json, fallback) {
  if (!status) return { next: 'stay', message: MSG.network };
  const ended = status === 409 || status === 410 || CONFIRM_ENDED_CODES.includes(json?.code);
  return { next: ended ? 'login' : 'stay', message: failureMessage(json, fallback) };
}

/* 본문이 JSON이 아니어도(프록시의 오류 화면 등) 예외를 던지지 않는다 */
export async function readJson(res) {
  try {
    return await res.json();
  } catch {
    return null;
  }
}

/* 아이디·비밀번호 로그인의 실패 문구. 계정 상태 코드도 401로 오므로 먼저 본다. 그 밖의 401은 아이디가 있는지
   알려 주지 않는 한 가지 글이다. 잠시 뒤 다시 하라는 글은 5xx에만 쓴다 */
export function loginFailureMessage(status, json) {
  if (ACCOUNT_CODES.includes(json?.code)) return MSG.accountUnavailable;
  if (status === 401) return MSG.loginWrong;
  return codeMessage(json) || (status >= 500 ? MSG.loginFailed : MSG.loginRejected);
}

/* 가입 실패의 기본 문구. 입력을 확인하라는 글은 4xx에만 쓴다 */
const registerFallback = (status) => (status >= 500 ? MSG.registerUnavailable : MSG.registerFailed);

/* 아이디 가입의 실패: { field, message }. field는 글을 보일 칸('loginId', 'nickname')이고 ''면 폼의 오류 줄이다.
   이미 쓰는 아이디는 아이디 중복 확인 API가 이미 알려 주는 사실이라 가려 말한다. 길이·문자 코드(AUTH046, AUTH047)는
   아이디·비밀번호·닉네임이 함께 쓰므로 칸을 짐작하지 않고, 칸 이름이 든 서버 문구를 폼의 오류 줄에 보인다.
   짧다는 코드(AUTH049)는 아이디에만 쓰므로 아이디 칸에 보인다 */
export function registerFailure(status, json) {
  if (json?.code === LOGIN_ID_TAKEN_CODE) return { field: 'loginId', message: MSG.loginIdTaken };
  if (json?.code === LOGIN_ID_SHORT_CODE) return { field: 'loginId', message: MSG.loginIdTooShort };
  if (json?.code === NICKNAME_REQUIRED_CODE) return { field: 'nickname', message: textOf(json.detail) || MSG.nicknameRequired };
  return { field: '', message: codeMessage(json) || registerFallback(status) };
}

/* 소셜 가입의 실패: { field, message }. 글자 칸이 닉네임 하나라 값 검사 코드는 모두 닉네임 칸의 것이다 */
export function socialRegisterFailure(status, json) {
  const code = json?.code;
  if (code === NICKNAME_REQUIRED_CODE) return { field: 'nickname', message: textOf(json.detail) || MSG.nicknameRequired };
  const field = typeof code === 'string' && Object.hasOwn(VALUE_CODE, code) ? 'nickname' : '';
  return { field, message: failureMessage(json, registerFallback(status)) };
}

const JSON_POST = { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' } };

/* 가입한 뒤 같은 값으로 로그인한다. 돌려주는 값:
   - { status: 'in' }: 가입도 로그인도 됐다
   - { status: 'registered' }: 가입은 됐고 자동 로그인만 안 됐다(응답이 ok가 아니거나 연결 실패). 가입을 다시 보내지 않는다
   - { status: 'failed', field, message }: 가입이 안 됐다(registerFailure)
   가입 요청 자체가 연결되지 않으면 fetch의 예외를 그대로 던진다(부르는 쪽이 네트워크 안내로 바꾼다) */
export async function signUpThenLogin({ authUrl, loginId, password, nickname, fetchImpl = fetch }) {
  const registered = await fetchImpl(`${authUrl}/api/v1/users`, { ...JSON_POST, body: JSON.stringify({ loginId, password, nickname }) });
  if (!registered.ok) return { status: 'failed', ...registerFailure(registered.status, await readJson(registered)) };
  try {
    const loggedIn = await fetchImpl(`${authUrl}/api/v1/auth/login`, { ...JSON_POST, body: JSON.stringify({ loginId, password }) });
    return { status: loggedIn.ok ? 'in' : 'registered' };
  } catch {
    return { status: 'registered' };
  }
}
