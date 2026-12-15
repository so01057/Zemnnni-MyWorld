/*
 * 날짜 조각 input 하나에 붙일 id·aria 속성.
 * id는 <label htmlFor>가 첫 조각(연도)에 포커스를 주도록 연도 조각에만, aria-invalid와 aria-describedby는
 * 어느 조각에 포커스가 있어도 오류가 읽히도록 모든 조각에 붙인다. 값이 없는 속성은 넣지 않아 prop을 안 넘기면 DOM이 그대로다.
 */
export function segmentAria(key, { id, ariaInvalid, ariaDescribedBy } = {}) {
  const attrs = {};
  if (key === 'y' && id) attrs.id = id;
  if (ariaInvalid !== undefined && ariaInvalid !== null && ariaInvalid !== false) attrs['aria-invalid'] = String(ariaInvalid);
  if (ariaDescribedBy) attrs['aria-describedby'] = ariaDescribedBy;
  return attrs;
}
