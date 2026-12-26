/**
 * @파일명 : loginId
 * @설명 : 새로 만드는 아이디의 규칙(T-95b). auth의 InputText.newLoginId와 같은 규칙이고 함께 바꾼다:
 *        영문 소문자, 숫자, _ . - 로 4~30자, 대문자는 소문자로 바꿔 받는다.
 *        가입 화면에만 쓴다. 로그인은 예전 아이디도 받아야 하므로 검사하지도 바꾸지도 않는다.
 */
import { MSG } from './authFlow.js';

/* 아이디 칸 아래의 안내 줄. 오류·안내 문구(MSG)가 아니라 늘 보이는 도움말이다 */
export const LOGIN_ID_HINT = '영문 소문자, 숫자, _ . - 로 4~30자';

const MIN_LENGTH = 4;
const MAX_LENGTH = 30;
const ALLOWED = /^[a-z0-9_.-]+$/;

/* 영문 대문자만 바꾼다. 길이가 그대로라 커서 자리를 지킬 수 있고, 다른 문자 체계의 글자가 영문이 되지 않는다 */
export const lowerAscii = (value) => value.replace(/[A-Z]/g, (letter) => letter.toLowerCase());

/* 규칙에 어긋나면 고칠 것을 알리는 글, 맞으면 ''. 보는 순서는 서버와 같다(문자, 긴 것, 짧은 것) */
export function loginIdProblem(loginId) {
  if (!ALLOWED.test(loginId)) return MSG.loginIdCharacters;
  if (loginId.length > MAX_LENGTH) return MSG.loginIdTooLong;
  if (loginId.length < MIN_LENGTH) return MSG.loginIdTooShort;
  return '';
}

/* 입력 칸의 대문자를 그 자리에서 바꾸고 칸의 값을 돌려준다. 칸의 값을 먼저 바꿔 두면 React가 다시 쓰지 않아
   커서가 끝으로 가지 않는다. 조합 중인 글자는 건드리지 않는다(부르는 쪽이 composing을 준다) */
export function lowerInput(input, composing = false) {
  const { value, selectionStart, selectionEnd } = input;
  const lowered = lowerAscii(value);
  if (composing || lowered === value) return value;
  input.value = lowered;
  input.setSelectionRange(selectionStart, selectionEnd);
  return lowered;
}

/* 가입 화면에서 로그인 화면으로 돌아갈 때 아이디 칸에 둘 값. 가입 화면에서 고치지 않았으면 로그인 칸에 적었던
   그대로 둔다(대문자가 든 예전 아이디가 소문자가 되지 않게) */
export const carriedLoginId = (loginValue, registerValue) => (lowerAscii(loginValue) === registerValue ? loginValue : registerValue);
