/**
 * @작성자 : zemnnni
 * @파일명 : eventDraft
 * @작성일 : 2026-12-28
 * @설명 : 일정 창에 적은 것이 있는지. 창을 열었을 때의 값과 지금 값을 견준다.
 *        서버 값(초까지)과 날짜 칸이 만드는 값(분까지)은 모양이 달라, 화면에 보이는 만큼만 본다.
 */
const DATE_LENGTH = 'YYYY-MM-DD'.length;
const MINUTE_LENGTH = 'YYYY-MM-DDTHH:mm'.length;

function draftOf(form) {
  const allDay = form.allDayYn === 'Y';
  const shown = (value) => (value ?? '').slice(0, allDay ? DATE_LENGTH : MINUTE_LENGTH);
  return JSON.stringify([
    form.calendarId,
    form.title ?? '',
    form.memo ?? '',
    form.color ?? '',
    allDay,
    shown(form.startDt),
    shown(form.endDt),
    [...(form.assigneeUserIds ?? [])].sort(),
    /* 요일·종료일 같은 반복의 세부 값은 반복을 고른 동안에만 보이고 저장된다. "반복 안 함"으로 되돌리면 남아 있어도 적은 것이 아니다 */
    form.recurrenceType ?? '',
  ]);
}

export const isDraftChanged = (initial, form) => draftOf(initial) !== draftOf(form);
