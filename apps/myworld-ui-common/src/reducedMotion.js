import { matchesMediaQuery, subscribeMediaQuery } from './mediaQuery.js';

export const REDUCED_MOTION_QUERY = '(prefers-reduced-motion: reduce)';

/**
 * @파일명 : reducedMotion
 * @설명 : 사용자가 움직임 줄이기를 켰는지. matchMedia가 없으면(서버 렌더, 테스트) false.
 */
export function prefersReducedMotion(matchMedia = globalThis.matchMedia) {
  return matchesMediaQuery(REDUCED_MOTION_QUERY, matchMedia);
}

/**
 * @설명 : 진행 막대 표시 방식. 움직임 줄이기면 'static'(움직이지 않는 막대), 아니면 'animated'.
 */
export function progressMotion(reduced) {
  return reduced ? 'static' : 'animated';
}

/**
 * @설명 : 설정 변화를 구독한다. 해제 함수를 돌려준다.
 */
export function watchReducedMotion(onChange, matchMedia = globalThis.matchMedia) {
  return subscribeMediaQuery(REDUCED_MOTION_QUERY, onChange, matchMedia);
}
