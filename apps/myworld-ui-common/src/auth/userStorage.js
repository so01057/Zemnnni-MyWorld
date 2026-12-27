/**
 * @작성자 : zemnnni
 * @파일명 : userStorage
 * @작성일 : 2026-12-27
 * @설명 : 브라우저에 남기는 값 가운데 사용자에게 딸린 것의 키를 만든다. 한 브라우저를 여러 사람이 써도 값이 섞이지 않는다(T-107).
 */
import { getUserId } from './jwt.js';

/* `<key>:<사용자 id>`. 토큰에서 사용자를 읽지 못하면 null이고, 그때는 저장하지도 읽지도 않는다 */
export function userStorageKey(key, accessToken) {
  const userId = getUserId(accessToken);
  return userId ? `${key}:${userId}` : null;
}
