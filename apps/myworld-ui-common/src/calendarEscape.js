/*
 * 달력 팝업의 Escape 닫기 판단.
 * react-datepicker는 포커스가 portal 안에 있을 때만 Escape를 받고, 닫은 뒤 customInput(조각을 감싼 div)에
 * focus()를 불러 포커스가 사라진다. DatePicker가 열려 있는 동안 document에서 Escape를 먼저 받아 닫고,
 * 어떻게 닫히든 달력을 연 자리로 포커스를 돌린다.
 */
export function isCalendarEscape(event, open) {
  return Boolean(open) && event?.key === 'Escape' && !event.isComposing;
}

/* 누르고 있는 Enter·Space. 달력을 연 키가 이어져 곧바로 날짜를 고르는 것을 막는다 */
export function isHeldPick(event) {
  return Boolean(event?.repeat) && (event.key === 'Enter' || event.key === ' ');
}

/*
 * 달력이 그려질 때마다 포커스를 Tab으로 닿는 날짜(고른 날, 없으면 오늘, 화살표로 옮겼으면 그날)에 맞춘다. 열었을 때 그날을 고를 수 없으면 첫 버튼.
 * react-datepicker에 맡길 수 없다: 열 때는 body에 포커스가 있을 때만 옮기는데 포털이 그때 아직 문서에 붙지 않았고, 화살표로 옮길 때는
 * 날짜 칸에 containerRef를 넘기지 않아(7.6) 앞 날짜에 남는다. 달 넘김 버튼이나 시간 목록에 있는 포커스는 그대로 둔다.
 */
export function followCalendarDay(calendar, justOpened, active = document.activeElement) {
  const lost = !active || active === document.body;
  const behind = calendar.contains(active) && active.matches('.react-datepicker__day:not([tabindex="0"])');
  if (!justOpened && !lost && !behind) return;
  /* 달을 넘기는 중간 그림에는 옮겨 갈 날짜가 아직 없다. 그때는 그대로 두고 다음 그림에서 맞춘다 */
  const target = calendar.querySelector('.react-datepicker__day[tabindex="0"]') ?? (justOpened ? calendar.querySelector('button:not(:disabled)') : null);
  target?.focus({ preventScroll: true });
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
