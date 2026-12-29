/**
 * @작성자 : zemnnni
 * @파일명 : closeGuard
 * @작성일 : 2026-12-30
 * @설명 : 창이 닫힌 직후의 둘째 누름을 막는다. 저장하기를 빠르게 두 번 누르거나 Enter·Space를 두 번 치면
 *        둘째가 창 뒤의 카드에 닿아 다른 항목이 열리거나 비활성이 된다.
 */
export const CLOSE_GUARD_MS = 300;

const PRESS_KEYS = new Set(['Enter', ' ']);

export function createCloseGuard(now = () => performance.now()) {
  let until = -Infinity;
  let held = false;
  let pressBlocked = false;

  const blocks = (e) => {
    const soon = now() < until;
    if (e.type === 'keydown') {
      if (!PRESS_KEYS.has(e.key)) return false;
      /* 창을 닫은 키를 떼지 않고 있으면 시간이 지나도 막는다 */
      if (!e.repeat) held = false;
      return soon || held;
    }
    if (e.type === 'mousedown') {
      pressBlocked = soon;
      return soon;
    }
    /* 막은 누름을 늦게 뗀 click도 막는다. detail이 0이면 마우스로 누른 것이 아니다 */
    return soon || (pressBlocked && e.detail > 0);
  };

  const onPress = (e) => {
    if (!blocks(e)) return;
    e.preventDefault();
    e.stopPropagation();
  };

  return {
    closed() {
      until = now() + CLOSE_GUARD_MS;
      held = true;
    },
    listen(target) {
      const types = ['mousedown', 'click', 'keydown'];
      types.forEach((type) => target.addEventListener(type, onPress, { capture: true }));
      return () => types.forEach((type) => target.removeEventListener(type, onPress, { capture: true }));
    },
  };
}
