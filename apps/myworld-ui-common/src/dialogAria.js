/**
 * @작성자 : zemnnni
 * @파일명 : dialogAria
 * @작성일 : 2026-12-22
 * @설명 : Dialog의 role="dialog" 요소에 붙일 aria 속성을 만든다. describedBy가 비면 aria-describedby를 붙이지 않는다.
 */
export function dialogAriaProps(titleId, describedBy) {
  const props = { 'aria-labelledby': titleId };
  if (describedBy) props['aria-describedby'] = describedBy;
  return props;
}
