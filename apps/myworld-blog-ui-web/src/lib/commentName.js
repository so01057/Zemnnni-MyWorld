/**
 * @파일명 : commentName
 * @설명 : 댓글에 쓴 이름을 이 브라우저에 기억한다(T-58e).
 *        쿠키를 전부 막은 브라우저는 window.localStorage를 읽는 것만으로 SecurityError를 던진다. 댓글 칸이 첫 렌더에서
 *        그 예외를 맞으면 글 화면이 통째로 빈 화면이 된다. 못 쓰면 기억한 이름이 없는 것으로 보고 계속 그린다.
 */
export const NAME_KEY = 'blogCommentName';

function localStorageOrNull(win = globalThis.window) {
  try {
    return win?.localStorage ?? null;
  } catch {
    return null;
  }
}

export function loadCommentName(win = globalThis.window) {
  try {
    return localStorageOrNull(win)?.getItem(NAME_KEY) || '';
  } catch {
    return '';
  }
}

export function saveCommentName(name, win = globalThis.window) {
  try {
    localStorageOrNull(win)?.setItem(NAME_KEY, name);
  } catch { /* 저장소를 못 쓰면 다음에 이름을 다시 적는다 */ }
}
