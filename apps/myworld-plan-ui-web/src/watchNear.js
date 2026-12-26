/**
 * @작성자 : zemnnni
 * @파일명 : watchNear
 * @작성일 : 2026-12-26
 * @설명 : 칸이 화면 가까이 왔는지 본다. 앨범의 사진과 기프티콘이 함께 쓴다. 칸마다 관찰자를 만들지 않고 하나를 함께 쓴다.
 */
/* 화면 위아래로 이만큼 가까워지면 썸네일을 받는다 */
const NEAR_MARGIN = '600px 0px';

const nearCallbacks = new WeakMap();
let nearObserver = null;
export function watchNear(el, onChange) {
  nearObserver ??= new IntersectionObserver((entries) => {
    for (const entry of entries) nearCallbacks.get(entry.target)?.(entry.isIntersecting);
  }, { rootMargin: NEAR_MARGIN });
  nearCallbacks.set(el, onChange);
  nearObserver.observe(el);
  return () => { nearObserver.unobserve(el); nearCallbacks.delete(el); };
}
