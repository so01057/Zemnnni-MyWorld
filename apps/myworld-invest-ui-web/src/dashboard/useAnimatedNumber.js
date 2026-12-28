/**
 * @작성자 : zemnnni
 * @파일명 : useAnimatedNumber
 * @작성일 : 2026-12-28
 * @설명 : 숫자가 바뀌면 옛 값에서 새 값으로 세어 올린다. 값이 없으면(null) null을 돌려주고,
 *        움직임 줄이기를 켠 사람에게는 바로 새 값을 보인다. animate가 false면(실시간 시세로 초당 여러 번 바뀔 때) 누구에게나 그렇다.
 */
import { useEffect, useRef, useState } from 'react';
import { prefersReducedMotion } from '@myworld/ui-common';

export function useAnimatedNumber(target, { animate = true, duration = 650 } = {}) {
  const [value, setValue] = useState(target);
  const current = useRef(target);

  useEffect(() => {
    const start = current.current;
    const show = (next) => { current.current = next; setValue(next); };
    if (!animate || target === null || start === null || prefersReducedMotion() || Math.abs(start - target) < 0.001) {
      show(target);
      return undefined;
    }
    let raf = 0;
    const began = performance.now();
    const tick = (now) => {
      const p = Math.min((now - began) / duration, 1);
      show(p < 1 ? start + (target - start) * (1 - (1 - p) ** 3) : target);
      if (p < 1) raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [target, animate, duration]);

  return target === null || !animate ? target : value ?? target;
}
