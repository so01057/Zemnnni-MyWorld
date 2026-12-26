/**
 * @작성자 : zemnnni
 * @파일명 : useKnownCalendar
 * @작성일 : 2026-12-26
 * @설명 : 고른 캘린더를 목록에서 찾고, 없어졌으면 마지막으로 보인 것을 기억해 이름을 알릴 수 있게 한다. 앨범과 그날 사진 창이 함께 쓴다.
 *
 * 결과: { calendar, lost }. calendar는 고른 적이 없으면 null, lost는 고른 캘린더가 목록에서 없어졌는지
 */
import { useRef } from 'react';
import { isGone } from './album.js';

export function useKnownCalendar(calendars, id) {
  const known = useRef(null);
  known.current = calendars.find((c) => c.id === id) ?? (known.current?.id === id ? known.current : null);
  return { calendar: known.current, lost: isGone(calendars, id) };
}
