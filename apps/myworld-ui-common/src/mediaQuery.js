/**
 * @파일명 : mediaQuery
 * @설명 : 미디어 쿼리 값 읽기와 변화 구독. matchMedia가 없으면(서버 렌더, 테스트) false를 돌려주고 구독하지 않는다.
 */
export function matchesMediaQuery(query, matchMedia = globalThis.matchMedia) {
  if (typeof matchMedia !== 'function') return false;
  return Boolean(matchMedia(query)?.matches);
}

/**
 * @설명 : query의 일치 여부가 바뀔 때마다 onChange(boolean)를 부른다. 해제 함수를 돌려준다.
 */
export function subscribeMediaQuery(query, onChange, matchMedia = globalThis.matchMedia) {
  if (typeof matchMedia !== 'function') return () => {};
  const mql = matchMedia(query);
  if (!mql?.addEventListener) return () => {};
  const handler = (event) => onChange(Boolean(event.matches));
  mql.addEventListener('change', handler);
  return () => mql.removeEventListener('change', handler);
}
