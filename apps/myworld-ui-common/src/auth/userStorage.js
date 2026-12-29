/**
 * @작성자 : zemnnni
 * @파일명 : userStorage
 * @작성일 : 2026-12-27
 * @설명 : 브라우저에 남기는 값 가운데 사용자에게 딸린 것의 키를 만든다. 한 브라우저를 여러 사람이 써도 값이 섞이지 않는다(T-107).
 *        탈퇴하면 그 사용자의 값을 지운다(T-138). 늦게 온 답이 지운 값을 다시 쓰지 않게, 쓰는 곳은 isClearedUserKey를 본다.
 */
import { getUserId } from './jwt.js';

/* `<key>:<사용자 id>`. 토큰에서 사용자를 읽지 못하면 null이고, 그때는 저장하지도 읽지도 않는다 */
export function userStorageKey(key, accessToken) {
  const userId = getUserId(accessToken);
  return userId ? `${key}:${userId}` : null;
}

/* 이 페이지에서 값을 지운 사용자 */
const clearedUsers = new Set();

/* localStorage와 sessionStorage에서 `:<사용자 id>`로 끝나는 키만 지운다. 사용자를 모르면 아무것도 지우지 않는다.
   저장소를 못 써도 던지지 않는다(탈퇴 뒤의 흐름이 끊기면 안 된다) */
export function clearUserStorage(userId, win = globalThis.window) {
  if (!userId) return;
  clearedUsers.add(userId);
  for (const name of ['localStorage', 'sessionStorage']) {
    try {
      const storage = win?.[name];
      if (!storage) continue;
      /* 지우면 번호가 밀리므로 키를 먼저 모은다 */
      const keys = Array.from({ length: storage.length }, (_, i) => storage.key(i));
      keys.filter((key) => key?.endsWith(`:${userId}`)).forEach((key) => storage.removeItem(key));
    } catch { /* 쿠키를 막은 브라우저 등 */ }
  }
}

/* 값을 지운 사용자의 키인가. 그렇다면 다시 쓰지 않는다 */
export function isClearedUserKey(key) {
  return !!key && [...clearedUsers].some((userId) => key.endsWith(`:${userId}`));
}
