import { useEffect } from 'react';
import './scrollEdges.css';

/**
 * @파일명 : useScrollEdges
 * @설명 : 가로 스크롤 요소에 아직 더 볼 내용이 있는 쪽을 data 속성으로 붙인다.
 *         data-more-start(왼쪽에 가려진 내용), data-more-end(오른쪽에 가려진 내용).
 *         CSS가 이 속성으로 그림자나 흐림을 켜고 끈다. 속성만 바꾸므로 다시 그리거나
 *         자리를 밀지 않는다. 스크롤, 요소 크기 변화, 내용 변화 때 다시 잰다.
 *
 * @param ref 스크롤되는 요소(overflow-x: auto)의 ref
 */
export function useScrollEdges(ref) {
  useEffect(() => {
    const el = ref.current;
    if (!el) return undefined;
    let frame = 0;
    const measure = () => {
      frame = 0;
      const max = el.scrollWidth - el.clientWidth;
      const x = Math.abs(el.scrollLeft);
      el.toggleAttribute('data-more-start', x > 1);
      el.toggleAttribute('data-more-end', max - x > 1);
    };
    const schedule = () => {
      if (!frame) frame = requestAnimationFrame(measure);
    };
    measure();
    el.addEventListener('scroll', schedule, { passive: true });
    const resize = typeof ResizeObserver === 'function' ? new ResizeObserver(schedule) : null;
    resize?.observe(el);
    if (el.firstElementChild) resize?.observe(el.firstElementChild);
    const mutation = typeof MutationObserver === 'function' ? new MutationObserver(schedule) : null;
    mutation?.observe(el, { childList: true, subtree: true, characterData: true });
    return () => {
      if (frame) cancelAnimationFrame(frame);
      el.removeEventListener('scroll', schedule);
      resize?.disconnect();
      mutation?.disconnect();
    };
  }, [ref]);
}
