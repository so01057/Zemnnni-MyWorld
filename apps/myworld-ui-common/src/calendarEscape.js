/*
 * 달력 팝업의 Escape 닫기 판단.
 * react-datepicker는 포커스가 portal 안에 있을 때만 Escape를 받고, 닫은 뒤 customInput(조각을 감싼 div)에
 * focus()를 불러 포커스가 사라진다. DatePicker가 열려 있는 동안 document에서 Escape를 먼저 받아 닫고,
 * 달력을 연 자리로 포커스를 돌린다.
 */
export function isCalendarEscape(event, open) {
  return Boolean(open) && event?.key === 'Escape' && !event.isComposing;
}

/*
 * 달력을 닫은 뒤 포커스를 돌릴 곳. 달력을 열 때 포커스가 칸 안(연도 조각, 달력 버튼 등)에 있었으면 그 자리,
 * 아니면(Safari처럼 버튼을 눌러도 포커스가 안 가는 경우) 칸의 첫 조각(연도).
 */
export function calendarReturnFocus(opener, container) {
  if (!container) return null;
  if (opener && opener !== container && container.contains(opener)) return opener;
  return container.querySelector('input');
}
