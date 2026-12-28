/**
 * @작성자 : zemnnni
 * @파일명 : outsidePress
 * @작성일 : 2026-12-28
 * @설명 : 열린 패널의 바깥을 누른 첫 번은 패널만 닫는다. 누름(mousedown)에서 닫고, 같은 누름의 click은 아래 요소(시간표 칸, 다른 단추)에
 *        닿지 않게 막는다. 두 함수 모두 document의 capture 단계에 건다. 휴대폰 탭도 mousedown·click이 차례로 와서 같은 길을 탄다.
 *        온보딩 투어와 저장 실패 안내(toast)는 패널을 연 채 그 위에 뜨는 것이라 누름을 막지 않는다.
 */
const PASS_THROUGH = '.myworld-onboarding-overlay, .mw-toast';

export function createOutsidePress({ isOpen, root, close }) {
  let swallowClick = false;
  return {
    onMouseDown(e) {
      swallowClick = false;
      if (!isOpen() || root()?.contains(e.target)) return;
      if (!e.target.closest?.(PASS_THROUGH)) {
        /* 기본 동작을 막아야 close가 옮긴 포커스가 누른 자리로 다시 가지 않는다 */
        e.preventDefault();
        e.stopPropagation();
        swallowClick = e.button === 0;
      }
      close();
    },
    onClick(e) {
      /* detail 0은 키보드나 코드가 낸 click이다. 끌어서 click 없이 끝난 누름 뒤에 와도 막지 않는다 */
      if (!swallowClick || e.detail === 0) return;
      swallowClick = false;
      e.preventDefault();
      e.stopPropagation();
    },
  };
}
