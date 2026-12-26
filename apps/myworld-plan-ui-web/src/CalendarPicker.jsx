/**
 * @작성자 : zemnnni
 * @파일명 : CalendarPicker
 * @작성일 : 2026-12-26
 * @설명 : 앨범 탭의 캘린더 고르기. 사진과 기프티콘이 함께 쓴다. 캘린더가 하나면 이름만 보인다.
 *        창이 떠 있는 동안에는 보던 캘린더가 목록에서 없어졌을 수 있다(useShownCalendar).
 */
export default function CalendarPicker({ calendars, calendarId, label, onPick }) {
  if (calendars.length <= 1) return <p className="album-calendar-name">{calendars[0]?.calendarName}</p>;
  return (
    <select className="form-select album-calendar" aria-label={label} value={calendarId} onChange={(e) => onPick(e.target.value)}>
      {calendars.map((c) => <option key={c.id} value={c.id}>{c.calendarName}</option>)}
    </select>
  );
}
