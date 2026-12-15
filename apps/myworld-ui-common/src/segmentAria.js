import { datePickerLabels } from './datePickerLabels.js';

/* 조각 input마다 스크린 리더가 읽을 이름의 기본값(ko). DatePicker는 로케일에 맞는 이름을 names로 넘긴다.
   placeholder(YYYY·MM…)는 이름이 되지 않는다 */
export const SEGMENT_NAMES = datePickerLabels('ko').segments;

/*
 * 날짜 조각 input 하나에 붙일 이름·id·aria 속성.
 * aria-label은 모든 조각에 이름(names, 기본 SEGMENT_NAMES)으로 붙는다.
 * id는 <label htmlFor>가 첫 조각(연도)에 포커스를 주도록 연도 조각에만, aria-invalid와 aria-describedby는
 * 어느 조각에 포커스가 있어도 오류가 읽히도록 모든 조각에 붙인다. 값이 없는 속성은 넣지 않는다.
 */
export function segmentAria(key, { id, ariaInvalid, ariaDescribedBy, names = SEGMENT_NAMES } = {}) {
  const attrs = { 'aria-label': names[key] };
  if (key === 'y' && id) attrs.id = id;
  if (ariaInvalid !== undefined && ariaInvalid !== null && ariaInvalid !== false) attrs['aria-invalid'] = String(ariaInvalid);
  if (ariaDescribedBy) attrs['aria-describedby'] = ariaDescribedBy;
  return attrs;
}

/*
 * 조각을 감싸는 div에 붙일 속성. 칸 제목(aria-labelledby 또는 aria-label)을 받으면 이름 붙은 group이 된다.
 * 둘 다 없으면 이름 없는 group을 만들지 않도록 아무것도 붙이지 않는다.
 * aria-invalid·aria-describedby는 여기 붙이지 않는다(group의 aria-invalid는 ARIA 1.2에서 지원이 약하다).
 */
export function groupAria({ ariaLabelledBy, ariaLabel } = {}) {
  if (!ariaLabelledBy && !ariaLabel) return {};
  const attrs = { role: 'group' };
  if (ariaLabelledBy) attrs['aria-labelledby'] = ariaLabelledBy;
  if (ariaLabel) attrs['aria-label'] = ariaLabel;
  return attrs;
}
