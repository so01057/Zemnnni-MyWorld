/**
 * @작성자 : zemnnni
 * @파일명 : resultFocus
 * @작성일 : 2026-12-27
 * @설명 : 올리기 결과 안내가 가진 포커스를 빈 곳 누름에 잃지 않는 규칙. 화면은 useKeepResultFocus로 쓰고, 여기는 판단만 두어 node:test로 확인한다.
 *        그만두기를 빠르게 두 번 누르면 첫 누름에 창의 높이가 바뀌어 둘째가 빈 곳에 떨어지고, 브라우저는 포커스를 대화상자나 body로 옮긴다.
 */
const CONTROLS = 'button, input, select, textarea, summary, label, a[href], [tabindex]';

/* mousedown의 기본 동작(포커스 옮기기)을 막을지. 누른 곳이 조작할 것이면 막지 않는다. 대화상자 자체는 빈 곳이다 */
export function keepsResultFocus(target, active, result) {
  if (!result || active !== result || result.contains(target)) return false;
  const control = target.closest(CONTROLS);
  return !control || control.getAttribute('role') === 'dialog';
}
