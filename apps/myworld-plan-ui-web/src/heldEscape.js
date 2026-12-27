/**
 * @작성자 : zemnnni
 * @파일명 : heldEscape
 * @작성일 : 2026-12-27
 * @설명 : 꾹 누른 Escape(repeat)를 닫기로 받지 않는 규칙. 올리기 창, 그날 사진 창, 일정 창이 떠 있는 동안에만 쓴다(useHeldEscape.js).
 *        그 창이 떠 있을 때 누르기 시작한 Escape는 창이 닫힌 뒤에도 뗄 때까지 막는다. 한 번 누름에 아래 창까지 닫히지 않게 한다.
 *        창의 Escape(useModalEscape)보다 먼저 받아야 하므로 앱이 뜰 때 한 번만 건다.
 */
export function createHeldEscape(win) {
  let open = 0;
  let pressedInside = false;
  win.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape') return;
    if (!e.repeat) { pressedInside = open > 0; return; }
    if (!pressedInside && open === 0) return;
    e.preventDefault();
    e.stopImmediatePropagation();
  }, true);
  return {
    /* 돌려받은 함수는 창이 사라질 때 부른다 */
    open() {
      open += 1;
      return () => { open -= 1; };
    },
  };
}
