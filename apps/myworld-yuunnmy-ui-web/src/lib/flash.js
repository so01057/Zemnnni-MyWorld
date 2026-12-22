/**
 * @파일명 : flash
 * @설명 : 화면을 옮긴 뒤 한 번만 보일 알림(T-40cz). 리뷰·초안을 지우고 목록·다른 버전으로 갈 때 쓴다.
 *        화면은 주소마다 새로 그려지므로 상태 대신 모듈에 둔다. 새로 고치면 사라진다.
 *        받는 화면은 상태 초기값으로 peekFlash를 읽고(StrictMode가 초기화를 두 번 불러도 같은 값), 그린 뒤 clearFlash로 비운다.
 */
let pending = null;

/* { text, warning }을 남긴다 */
export function setFlash(text, warning = '') {
  pending = text ? { text, warning: warning || '' } : null;
}

/* 남은 알림. 없으면 null. 비우지 않는다 */
export const peekFlash = () => pending;

/* 읽은 알림을 비운다 */
export function clearFlash() {
  pending = null;
}
