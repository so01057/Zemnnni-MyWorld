/**
 * @작성자 : zemnnni
 * @파일명 : WeekView
 * @작성일 : 2026-12-26
 * @설명 : 일정 캘린더의 주간 보기. 넓은 화면은 요일 머리·종일 줄·0~24시 시간표, 좁은 화면은 그 주 7일을 위에서 아래로 나열한 목록이다.
 *        날짜·시간 계산은 weekLayout.js, 어떤 일정이 막대인지와 시각 글자는 월간과 같은 eventTime.js를 쓴다.
 *
 * Props:
 *   days          — 일요일부터 토요일까지의 Date 7개
 *   events        — 보이는 캘린더의 일정(색이 정해진 것). 여러 날 일정도 한 번씩만 들어 있다
 *   eventsByDay, holidaysByDay — "YYYY-MM-DD"별 일정(정렬됨)과 공휴일
 *   compact, loading
 *   onEventClick(ev, dayKey)       — 고치기 창
 *   onCreate(date, times?)         — 새 일정 창. times는 { startDt, endDt, allDayYn }
 *   onOpenDay(date)                — 좁은 화면에서 그날 창
 */
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { eventTimeLabel, formatEventTime } from './eventTime.js';
import { dayHeading } from './daySheet.js';
import {
  BAR_LANES, HOUR_PX, allDayTimes, dayKeyOf, hiddenBarCounts, initialScrollMinutes, layoutBars, layoutDay, nowMinutes, slotTimes,
} from './weekLayout.js';

const WEEKDAY_LABELS = ['일', '월', '화', '수', '목', '금', '토'];
const HOURS = Array.from({ length: 24 }, (_, i) => i);
const BAR_ROW_PX = 26;

const timeRange = (ev) => `${formatEventTime(ev.startDt)} ~ ${formatEventTime(ev.endDt)}`;
const assigneeNames = (ev) => (ev.assignees ?? []).map((a) => a.nickname).join(', ');
const describe = (...parts) => parts.filter(Boolean).join(', ');

/* 분이 바뀔 때마다 지금 시각을 새로 준다 */
function useNow() {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const timer = setTimeout(() => setNow(new Date()), 60000 - (Date.now() % 60000) + 50);
    return () => clearTimeout(timer);
  }, [now]);
  return now;
}

/* 날짜 글자색은 월간 칸과 같은 규칙: 오늘, 공휴일, 일·토 순서로 먼저 맞는 것 하나 */
function dateClass(date, isToday, holidays) {
  if (isToday) return ' today';
  if (holidays.some((h) => h.isHoliday === 'Y')) return ' holiday';
  return date.getDay() === 0 ? ' sun' : date.getDay() === 6 ? ' sat' : '';
}

function WeekTimetable({ days, events, holidaysByDay, loading, onEventClick, onCreate }) {
  const now = useNow();
  const todayKey = dayKeyOf(now);
  const scrollRef = useRef(null);
  const [expanded, setExpanded] = useState(false);
  const { bars, lanes } = useMemo(() => layoutBars(days, events), [days, events]);
  const hidden = useMemo(() => hiddenBarCounts(bars, days.length), [bars, days]);
  const blocksByDay = useMemo(() => days.map((d) => layoutDay(events, dayKeyOf(d))), [days, events]);

  /* 처음 열 때 한 번만 맞춘다. 주를 넘길 때는 보던 시간대를 그대로 둔다 */
  const openedAt = useRef({ days, now });
  useLayoutEffect(() => {
    scrollRef.current.scrollTop = initialScrollMinutes(openedAt.current.days, openedAt.current.now);
  }, []);

  const foldable = lanes > BAR_LANES;
  const shownLanes = foldable && !expanded ? BAR_LANES : lanes;
  const rows = shownLanes + (foldable ? 1 : 0);

  const createAt = (e, date) => {
    const top = e.currentTarget.getBoundingClientRect().top;
    onCreate(date, slotTimes(dayKeyOf(date), ((e.clientY - top) / HOUR_PX) * 60));
  };

  return (
    <div className="week-view" data-tour="calendar-grid" aria-busy={loading}>
      {loading && <ProgressBar label="일정 불러오는 중" />}
      <div className="week-scroll" ref={scrollRef}>
        <div className="week-head">
          <div className="week-row">
            <span className="week-axis" />
            {days.map((d) => {
              const key = dayKeyOf(d);
              const holidays = holidaysByDay[key] ?? [];
              const names = holidays.map((h) => h.dateName).join(', ');
              const isToday = key === todayKey;
              const dow = d.getDay();
              return (
                <button
                  key={key}
                  type="button"
                  className="week-head-day"
                  data-day={key}
                  aria-current={isToday ? 'date' : undefined}
                  aria-label={describe(dayHeading(d), names, '새 일정 만들기')}
                  title={names || undefined}
                  onClick={() => onCreate(d)}
                >
                  <span className={`calendar-weekday${dow === 0 ? ' sun' : dow === 6 ? ' sat' : ''}`}>{WEEKDAY_LABELS[dow]}</span>
                  <span className={`calendar-cell-date${dateClass(d, isToday, holidays)}`}>{d.getDate()}</span>
                  {names && <span className="week-head-holiday">{names}</span>}
                </button>
              );
            })}
          </div>
          <div className="week-row week-allday">
            <span className="week-axis">종일</span>
            <div className="week-allday-cells" style={{ gridTemplateRows: `repeat(${rows}, ${BAR_ROW_PX}px) minmax(12px, 1fr)` }}>
              {days.map((d, i) => (
                <div key={dayKeyOf(d)} className="week-allday-cell" style={{ gridColumn: i + 1 }} data-allday={dayKeyOf(d)} onClick={() => onCreate(d, allDayTimes(dayKeyOf(d)))} />
              ))}
              {bars.filter((b) => b.lane < shownLanes).map((b) => {
                const key = dayKeyOf(days[b.colStart]);
                const when = b.ev.allDayYn === 'Y' ? '종일' : `${eventTimeLabel(b.ev, String(b.ev.startDt).slice(0, 10))} ${formatEventTime(b.ev.endDt)}`;
                const label = describe(b.ev.title, when, assigneeNames(b.ev));
                return (
                  <button
                    key={b.ev.id}
                    type="button"
                    className={`event-pill week-bar${b.contLeft ? ' cont-left' : ''}${b.contRight ? ' cont-right' : ''}`}
                    style={{ background: b.ev.color, gridRow: b.lane + 1, gridColumn: `${b.colStart + 1} / ${b.colEnd + 2}` }}
                    data-event-id={b.ev.id}
                    aria-label={label}
                    title={label}
                    onClick={() => onEventClick(b.ev, key)}
                  >
                    {b.ev.title}
                  </button>
                );
              })}
              {foldable && !expanded && hidden.map((n, i) => n > 0 && (
                <button
                  key={dayKeyOf(days[i])}
                  type="button"
                  className="week-more"
                  style={{ gridRow: rows, gridColumn: i + 1 }}
                  aria-expanded={false}
                  aria-label={`${dayHeading(days[i])} 종일 일정 ${n}개 더 보기`}
                  onClick={() => setExpanded(true)}
                >
                  +{n}
                </button>
              ))}
              {foldable && expanded && (
                <button type="button" className="week-more" style={{ gridRow: rows, gridColumn: '1 / -1' }} aria-expanded onClick={() => setExpanded(false)}>접기</button>
              )}
            </div>
          </div>
        </div>

        <div className="week-row week-body" style={{ height: 24 * HOUR_PX }}>
          <div className="week-axis" aria-hidden="true">
            {HOURS.slice(1).map((h) => (
              <span key={h} className="week-hour" style={{ top: h * HOUR_PX }}>{h < 12 ? '오전' : '오후'} {h % 12 || 12}시</span>
            ))}
          </div>
          {days.map((d, i) => {
            const key = dayKeyOf(d);
            return (
              <div key={key} className={`week-day${key === todayKey ? ' today' : ''}`} onClick={(e) => createAt(e, d)}>
                {HOURS.map((h) => <div key={h} className="week-slot" data-hour={h} style={{ height: HOUR_PX }} />)}
                {blocksByDay[i].map(({ ev, top, height, col, cols }) => (
                  <button
                    key={ev.id}
                    type="button"
                    className={`week-block${height < 45 ? ' short' : ''}`}
                    style={{ top: `${top}px`, height: `${height - 2}px`, left: `${(col / cols) * 100}%`, width: `calc(${100 / cols}% - 2px)`, '--event-color': ev.color }}
                    data-event-id={ev.id}
                    aria-label={describe(ev.title, dayHeading(d), timeRange(ev), assigneeNames(ev))}
                    title={describe(ev.title, timeRange(ev), assigneeNames(ev))}
                    onClick={(e) => { e.stopPropagation(); onEventClick(ev, key); }}
                  >
                    <span className="week-block-title">{ev.title}</span>
                    <span className="week-block-time">{timeRange(ev)}</span>
                  </button>
                ))}
                {key === todayKey && <span className="week-now" style={{ top: `${nowMinutes(now)}px` }} aria-hidden="true" />}
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

function WeekList({ days, eventsByDay, holidaysByDay, loading, onEventClick, onOpenDay }) {
  const now = useNow();
  const todayKey = dayKeyOf(now);
  return (
    <div className="week-list" aria-busy={loading}>
      {loading && <ProgressBar label="일정 불러오는 중" />}
      {days.map((d) => {
        const key = dayKeyOf(d);
        const dayEvents = eventsByDay[key] ?? [];
        const holidays = holidaysByDay[key] ?? [];
        const isToday = key === todayKey;
        const year = d.getFullYear() === now.getFullYear() ? '' : `${d.getFullYear()}년 `;
        return (
          <section key={key} className="week-list-section">
            <h2 className="week-list-heading">
              <button type="button" className={`week-list-day${dateClass(d, isToday, holidays)}`} data-day={key} aria-current={isToday ? 'date' : undefined} onClick={() => onOpenDay(d)}>
                <span>{year}{dayHeading(d)}</span>
                {isToday && <span className="week-list-today">오늘</span>}
                {holidays.length > 0 && <span className="week-list-holiday">{holidays.map((h) => h.dateName).join(', ')}</span>}
              </button>
            </h2>
            {dayEvents.length === 0 && !loading && <p className="week-list-empty">일정 없음</p>}
            {dayEvents.length > 0 && (
              <ul className="week-list-events">
                {dayEvents.map((ev) => (
                  <li key={ev.id}>
                    <button type="button" className="week-list-event" data-event-id={ev.id} onClick={() => onEventClick(ev, key)}>
                      <span className="day-event-dot" style={{ background: ev.color }} />
                      <span className="week-list-time">{eventTimeLabel(ev, key)}</span>
                      <span className="week-list-title">{ev.title}</span>
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </section>
        );
      })}
    </div>
  );
}

export default function WeekView({ compact, ...props }) {
  return compact ? <WeekList {...props} /> : <WeekTimetable {...props} />;
}
