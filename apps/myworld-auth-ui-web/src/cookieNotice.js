/**
 * @파일명 : cookieNotice
 * @설명 : 쿠키·사이트 저장소를 막은 브라우저에서 로그인 화면이 할 일(T-58e).
 *        - 쿠키를 전부 막은 브라우저는 window.sessionStorage를 읽는 것만으로 SecurityError를 던진다. 저장소는 여기서만
 *          꺼내고, 못 쓰면 값이 없는 것으로 본다(소셜 로그인 뒤 돌아갈 주소를 기억하지 못할 뿐 로그인은 이어진다).
 *        - 쿠키가 막혀 있으면 로그인해도 refresh 쿠키가 저장되지 않아 앱이 들어가지 못한다. 로그인 요청을 보내지 않고
 *          쿠키 안내를 보인다. 글은 ui-common LoginRequired의 안내와 같은 뜻이다.
 *        - 사용자에게 보이는 오류 글은 화면이 직접 쓴 한글 문구(LoginError)뿐이다. 브라우저 예외의 영어 원문은 보이지 않는다.
 */
import { MSG } from './authFlow.js';

export const COOKIE_BLOCKED = MSG.cookieBlocked;

/* fetch 자체가 실패하면(서버 다운, 네트워크 끊김) 브라우저의 영어 문구 "Failed to fetch"가 그대로 보였다 */
export const NETWORK_ERROR = MSG.network;

export const OAUTH_REDIRECT_KEY = 'oauth_redirect_uri';

/* 화면이 사용자에게 그대로 보이려고 던지는 오류. message는 한글 문구다 */
export class LoginError extends Error {
  constructor(message) {
    super(message);
    this.name = 'LoginError';
  }
}

/* 브라우저가 이 사이트의 쿠키를 막았는지.
   Chromium은 쿠키를 전부 막아도 navigator.cookieEnabled가 true다(2026-12-24 Playwright Chromium으로 확인). 대신
   sessionStorage 게터가 SecurityError를 던지고, 그 예외는 그 사이트의 쿠키를 막았을 때만 난다(#310 검증).
   그래서 둘 중 하나면 막힌 것으로 본다. 저장소가 그냥 없거나(null, DOM storage를 끈 웹뷰) 다른 예외면 쿠키는
   될 수 있으므로 막지 않은 것으로 본다 */
export function cookiesBlocked(win = globalThis.window, nav = globalThis.navigator) {
  try {
    if (nav?.cookieEnabled === false) return true;
  } catch { /* 알 수 없으면 저장소로 판단한다 */ }
  try {
    void win?.sessionStorage;
    return false;
  } catch (err) {
    return err?.name === 'SecurityError';
  }
}

function sessionStorageOrNull(win = globalThis.window) {
  try {
    return win?.sessionStorage ?? null;
  } catch {
    return null;
  }
}

/* 소셜 로그인으로 떠나기 전에 남긴, 돌아갈 주소. 없거나 저장소를 못 쓰면 null */
export function readOauthRedirect(win = globalThis.window) {
  try {
    return sessionStorageOrNull(win)?.getItem(OAUTH_REDIRECT_KEY) ?? null;
  } catch {
    return null;
  }
}

export function saveOauthRedirect(uri, win = globalThis.window) {
  try {
    sessionStorageOrNull(win)?.setItem(OAUTH_REDIRECT_KEY, uri);
  } catch { /* 저장소를 못 쓰면 소셜 로그인 뒤 기본 주소로 돌아간다 */ }
}

export function clearOauthRedirect(win = globalThis.window) {
  try {
    sessionStorageOrNull(win)?.removeItem(OAUTH_REDIRECT_KEY);
  } catch { /* 지울 것이 없다 */ }
}

/* 저장소·쿠키 접근을 막았을 때 브라우저가 던지는 예외 */
function isStorageDenied(err) {
  return err?.name === 'SecurityError' || err?.name === 'QuotaExceededError';
}

/* 잡힌 오류를 사용자에게 보일 한글 문구로 바꾼다.
   - LoginError: 화면이 쓴 문구 그대로
   - 저장소·쿠키 접근 거부: 쿠키 안내("서버에 연결할 수 없어요"와 가린다)
   - fetch 실패(TypeError): 네트워크 안내. 화면이 다른 글을 정해 주면(network) 그 글
   - 그 밖(JSON 해석 실패 등): fallback. err.message(영어 원문)는 쓰지 않는다 */
export function messageOf(err, fallback, network = NETWORK_ERROR) {
  if (err instanceof LoginError) return err.message || fallback;
  if (isStorageDenied(err)) return COOKIE_BLOCKED;
  if (err instanceof TypeError) return network;
  return fallback;
}
