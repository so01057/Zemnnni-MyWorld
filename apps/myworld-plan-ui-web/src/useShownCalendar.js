/**
 * @작성자 : zemnnni
 * @파일명 : useShownCalendar
 * @작성일 : 2026-12-26
 * @설명 : 앨범 탭에서 보일 캘린더. 고른 것은 AlbumTab이 들고 사진과 기프티콘이 함께 쓴다. 정하는 규칙은 album.js shownCalendarId에 있다.
 *        창을 가진 쪽이 holding을 넘겨 같은 그리기에서 바로 정한다. 창이 떠 있는 동안 캘린더 목록이 다시 읽혀도 대상이 바뀌지 않는다.
 *
 * 받는 것:
 *   calendarPick  { shown, remembered, visibleIds, onShow(id), onPick(id) }
 *   holding       창이 떠 있거나 고르는 중인지
 * 결과: { calendarId, calendar, lost, pick }. calendar와 lost는 useKnownCalendar의 결과
 */
import { useEffect } from 'react';
import { shownCalendarId } from './album.js';
import { useKnownCalendar } from './useKnownCalendar.js';

export function useShownCalendar({ shown, remembered, visibleIds, onShow, onPick }, calendars, holding) {
  const calendarId = shownCalendarId(shown, holding, calendars, remembered, visibleIds);
  useEffect(() => { onShow(calendarId); }, [calendarId, onShow]);
  return { ...useKnownCalendar(calendars, calendarId), calendarId, pick: onPick };
}
