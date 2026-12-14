/**
 * @작성자 : zemnnni
 * @파일명 : eventDisplay
 * @작성일 : 2026-12-14
 * @설명 : 월간 캘린더·칸반의 일정 표시 규칙(시간 일정과 막대 일정 구분, 시각 표시, 좁은 화면 판정)
 */
import { useEffect, useState } from 'react';

/* 이 폭 이하에서는 월 칸에 점만 그리고 칸반을 한 열씩 보인다 - index.css의 모바일 미디어 쿼리와 같은 값 */
const COMPACT_QUERY = '(max-width: 720px)';

/* 종일 일정과 여러 날에 걸친 일정만 막대로 그린다. 나머지(하루 안의 시간 일정)는 점 + 시각 + 제목 */
export const isBarEvent = (ev) => ev.allDayYn === 'Y' || String(ev.startDt).slice(0, 10) !== String(ev.endDt).slice(0, 10);

/* 서버 LocalDateTime 문자열("2026-12-14T10:30:00") → "오전 10시 30분".
   일정 응답에 표시용 시각 필드가 없어서(API는 이 작업에서 바꾸지 않음) 기존 startDt만으로 만든다 */
export function formatEventTime(dt) {
  const [h, m] = String(dt).slice(11, 16).split(':').map(Number);
  if (Number.isNaN(h)) return '';
  const hour12 = h % 12 === 0 ? 12 : h % 12;
  return `${h < 12 ? '오전' : '오후'} ${hour12}시${m ? ` ${m}분` : ''}`;
}

/* 고른 날 목록의 오른쪽 시각 칸(dayKey는 "YYYY-MM-DD").
   종일 일정은 "종일", 하루 안의 시간 일정은 시작 시각.
   여러 날에 걸친 시간 일정은 그날 기준으로: 첫날 "시작 시각 ~", 마지막 날 "~ 끝 시각", 중간 날 "종일" */
export function eventTimeLabel(ev, dayKey) {
  if (ev.allDayYn === 'Y') return '종일';
  const startKey = String(ev.startDt).slice(0, 10);
  const endKey = String(ev.endDt).slice(0, 10);
  if (startKey === endKey) return formatEventTime(ev.startDt);
  if (dayKey === startKey) return `${formatEventTime(ev.startDt)} ~`;
  if (dayKey === endKey) return `~ ${formatEventTime(ev.endDt)}`;
  return '종일';
}

/* 막대 일정이 먼저, 그다음 시간 일정을 시작 시각 순으로 */
export function compareDayEvents(a, b) {
  const barA = isBarEvent(a), barB = isBarEvent(b);
  if (barA !== barB) return barA ? -1 : 1;
  return String(a.startDt).localeCompare(String(b.startDt));
}

export function useCompactLayout() {
  const [compact, setCompact] = useState(() => window.matchMedia(COMPACT_QUERY).matches);
  useEffect(() => {
    const mql = window.matchMedia(COMPACT_QUERY);
    const onChange = (e) => setCompact(e.matches);
    mql.addEventListener('change', onChange);
    return () => mql.removeEventListener('change', onChange);
  }, []);
  return compact;
}
