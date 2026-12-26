/**
 * @작성자 : zemnnni
 * @파일명 : eventDisplay
 * @작성일 : 2026-12-14
 * @설명 : 캘린더의 일정 표시 규칙(eventTime.js)과 좁은 화면 판정을 화면 파일에 한 이름으로 내준다
 */
import { useMediaQuery } from '@myworld/ui-common';

export { compareDayEvents, eventTimeLabel, formatEventTime, isBarEvent } from './eventTime.js';

/* 이 폭 이하에서는 월 칸에 점만 그리고 주간은 목록으로 보인다 - index.css의 모바일 미디어 쿼리와 같은 값 */
const COMPACT_QUERY = '(max-width: 720px)';

/* 좁은 화면이면 true. App.jsx가 이 이름으로 부르므로 얇은 래퍼로 남긴다 */
export function useCompactLayout() {
  return useMediaQuery(COMPACT_QUERY);
}
