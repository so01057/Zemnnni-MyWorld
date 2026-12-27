/**
 * @파일명 : commentName
 * @설명 : 댓글에 쓴 이름을 이 브라우저에 기억한다(T-58e).
 *        쿠키를 전부 막은 브라우저는 window.localStorage를 읽는 것만으로 SecurityError를 던진다. 댓글 칸이 첫 렌더에서
 *        그 예외를 맞으면 글 화면이 통째로 빈 화면이 된다. 못 쓰면 기억한 이름이 없는 것으로 보고 계속 그린다.
 *        로그인한 사람의 이름은 사용자마다 다른 키에, 로그인하지 않은 사람의 이름은 NAME_KEY에 둔다(T-107).
 */
export const NAME_KEY = 'blogCommentName';

function localStorageOrNull(win = globalThis.window) {
  try {
    return win?.localStorage ?? null;
  } catch {
    return null;
  }
}

/*
 * 이름을 둘 키. userKey는 NAME_KEY에 사용자 id를 붙인 것(userStorageKey)이다.
 * 누구인지 아직 모르면(로그인 확인 중, 확인 실패, 로그인했는데 사용자를 못 읽음) null이고, 읽지도 쓰지도 않는다
 */
export function commentNameKey({ checking, loginUnverified, isLoggedIn }, userKey) {
  if (checking || loginUnverified) return null;
  return isLoggedIn ? userKey : NAME_KEY;
}

export function loadCommentName(key, win = globalThis.window) {
  if (!key) return '';
  try {
    return localStorageOrNull(win)?.getItem(key) || '';
  } catch {
    return '';
  }
}

export function saveCommentName(name, key, win = globalThis.window) {
  if (!key) return;
  try {
    localStorageOrNull(win)?.setItem(key, name);
  } catch { /* 저장소를 못 쓰면 다음에 이름을 다시 적는다 */ }
}
