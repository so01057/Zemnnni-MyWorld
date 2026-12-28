/**
 * @작성자 : zemnnni
 * @파일명 : weekLayout
 * @작성일 : 2026-12-26
 * @설명 : 주간 보기의 날짜·시간 계산. 주의 날짜, 기간 글자, 앞뒤로 넘기기, 종일 줄 막대 자리, 시간표 블록 자리, 누른 자리의 시각.
 *        DOM 없이 값만 보고 정하므로 node:test로 확인한다. 어떤 일정이 막대인지는 월간과 같은 isBarEvent를 따른다.
 */
import { isBarEvent } from './eventTime.js';

const DAY_MINUTES = 24 * 60;
export const HOUR_PX = 60;
export const SLOT_MINUTES = 15;
/* 짧은 일정도 누를 수 있게 이 시간만큼의 높이(24px)로 그린다. 겹침도 그린 높이로 따진다 */
export const MIN_BLOCK_MINUTES = 24;
/* 종일 줄은 이만큼만 보이고 넘으면 "+n"으로 접는다 */
export const BAR_LANES = 4;

const pad = (n) => String(n).padStart(2, '0');
export const dayKeyOf = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
export const dayToDate = (day) => { const [y, m, d] = day.split('-').map(Number); return new Date(y, m - 1, d); };
const addDays = (d, n) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);

/* 그날이 든 주의 일요일부터 토요일까지 */
export function weekDays(date) {
  return Array.from({ length: 7 }, (_, i) => addDays(date, i - date.getDay()));
}

/* 주간 기간 글자. 달·해가 바뀔 때만 뒤쪽에 달·해를 다시 적는다 */
export function weekTitle(days) {
  const a = days[0], b = days[days.length - 1];
  const start = `${a.getFullYear()}년 ${a.getMonth() + 1}월 ${a.getDate()}일`;
  if (a.getFullYear() !== b.getFullYear()) return `${start} ~ ${b.getFullYear()}년 ${b.getMonth() + 1}월 ${b.getDate()}일`;
  if (a.getMonth() !== b.getMonth()) return `${start} ~ ${b.getMonth() + 1}월 ${b.getDate()}일`;
  return `${start} ~ ${b.getDate()}일`;
}

/* 휴대폰 이동 줄에 들어가는 짧은 기간 글자. 320px에서도 단추와 한 줄에 들어가게 같은 달이면 뒤쪽 달을 적지 않는다 */
export function weekTitleShort(days) {
  const a = days[0], b = days[days.length - 1];
  return `${a.getMonth() + 1}.${a.getDate()}~${a.getMonth() === b.getMonth() ? '' : `${b.getMonth() + 1}.`}${b.getDate()}`;
}

/*
 * 휴대폰 이동 줄의 글자를 넓은 자리부터 좁은 자리 순서로 준다. 자리에 맞는 하나만 index.css의 @container가 보인다.
 * 가장 좁으면 어느 달인지(주간은 달과 첫날)를 남긴다. 화면 읽기에는 이것 대신 title을 읽힌다.
 */
export const monthTitle = (year, month) => `${year}년 ${month + 1}월`;
export const monthForms = (year, month) => [['full', monthTitle(year, month)], ['short', `${year}.${month + 1}`], ['month', `${month + 1}월`]];
export const weekForms = (days) => [['range', weekTitleShort(days)], ['day', `${days[0].getMonth() + 1}.${days[0].getDate()}`]];

/*
 * 이전(-1)·다음(+1)으로 넘긴 기준 날짜. 주간은 7일, 월간은 한 달씩이다.
 * 월간에서 이번 달로 돌아오면 오늘을 기준으로 두어, 주간으로 바꿨을 때 이번 주가 보인다. 다른 달은 1일이다.
 */
export function stepCursor(view, cursor, direction, today) {
  if (view === 'week') return addDays(cursor, 7 * direction);
  const first = new Date(cursor.getFullYear(), cursor.getMonth() + direction, 1);
  const thisMonth = first.getFullYear() === today.getFullYear() && first.getMonth() === today.getMonth();
  return thisMonth ? addDays(today, 0) : first;
}

/*
 * 보고 있는 달에 받아 둘 날짜 범위. 월 격자(42칸)와, 그 달의 날짜가 든 주를 모두 덮는다.
 * 앞달 20일부터인 것은 28일짜리 2월 뒤의 3월 1일이 토요일이면 그 주가 2월 23일에 시작하기 때문이다
 */
export function loadRange(year, month) {
  return { from: dayKeyOf(new Date(year, month - 1, 20)), to: dayKeyOf(new Date(year, month + 2, 5)) };
}

/* "YYYY-MM-DDTHH:mm..." → 그날 0시부터의 분 */
const minutesOf = (dt) => {
  const [h, m] = String(dt).slice(11, 16).split(':').map(Number);
  return (h || 0) * 60 + (m || 0);
};

/*
 * 종일 줄의 막대. 여러 날 일정은 이 주에 걸친 만큼 한 막대이고, 주 밖으로 이어지면 contLeft·contRight가 참이다.
 * lane은 위에서부터의 줄 번호. 같은 칸에 걸친 막대끼리는 같은 줄에 놓지 않는다(먼저 시작한 것, 긴 것이 위).
 */
export function layoutBars(days, events) {
  const keys = days.map(dayKeyOf);
  const first = keys[0], last = keys[keys.length - 1];
  const bars = [];
  for (const ev of events) {
    if (!isBarEvent(ev)) continue;
    const start = String(ev.startDt).slice(0, 10);
    const end = String(ev.endDt).slice(0, 10);
    if (end < first || start > last || end < start) continue;
    bars.push({
      ev,
      colStart: start < first ? 0 : keys.indexOf(start),
      colEnd: end > last ? keys.length - 1 : keys.indexOf(end),
      contLeft: start < first,
      contRight: end > last,
    });
  }
  bars.sort((a, b) => a.colStart - b.colStart || b.colEnd - a.colEnd || String(a.ev.startDt).localeCompare(String(b.ev.startDt)));
  const laneEnds = [];
  for (const bar of bars) {
    const free = laneEnds.findIndex((end) => end < bar.colStart);
    bar.lane = free === -1 ? laneEnds.length : free;
    laneEnds[bar.lane] = bar.colEnd;
  }
  return { bars, lanes: laneEnds.length };
}

/* 접었을 때 날짜 칸마다 가려진 막대 수. "+n"에 쓴다 */
export function hiddenBarCounts(bars, columns = 7, visibleLanes = BAR_LANES) {
  return Array.from({ length: columns }, (_, col) => (
    bars.filter((b) => b.lane >= visibleLanes && b.colStart <= col && col <= b.colEnd).length
  ));
}

/*
 * 하루 시간표의 블록. top·height는 분(1분 = 1px)이고, 서로 겹쳐 이어지는 묶음마다 칸 수(cols)를 나눠 col번째 칸에 놓는다.
 * 앞 블록이 끝난 칸은 다시 쓴다. 끝과 시작이 같은 시각이면 겹치지 않는다.
 */
export function layoutDay(events, dayKey) {
  const blocks = events
    .filter((ev) => !isBarEvent(ev) && String(ev.startDt).slice(0, 10) === dayKey)
    .map((ev) => {
      const start = minutesOf(ev.startDt);
      const height = Math.max(MIN_BLOCK_MINUTES, minutesOf(ev.endDt) - start);
      return { ev, start, top: Math.min(start, DAY_MINUTES - height), height };
    })
    .sort((a, b) => a.start - b.start || b.height - a.height);

  let group = [];
  let groupEnd = -1;
  let colEnds = [];
  const close = () => { for (const b of group) b.cols = colEnds.length; };
  for (const b of blocks) {
    if (b.top >= groupEnd) {
      close();
      group = [];
      colEnds = [];
      groupEnd = -1;
    }
    const free = colEnds.findIndex((end) => end <= b.top);
    b.col = free === -1 ? colEnds.length : free;
    colEnds[b.col] = b.top + b.height;
    groupEnd = Math.max(groupEnd, b.top + b.height);
    group.push(b);
  }
  close();
  return blocks;
}

const clock = (minutes) => `${pad(Math.floor(minutes / 60))}:${pad(minutes % 60)}`;

/*
 * 시간표에서 누른 자리(0시부터의 분)로 만드는 새 일정의 시각. 가장 가까운 15분부터 한 시간이다.
 * 자정을 넘으면 여러 날 일정이 되어 누른 자리에 보이지 않으므로 끝을 23:59로 자른다.
 */
export function slotTimes(dayKey, minutes) {
  const rounded = Math.round(minutes / SLOT_MINUTES) * SLOT_MINUTES;
  const start = Math.min(Math.max(0, rounded), DAY_MINUTES - SLOT_MINUTES);
  const end = Math.min(start + 60, DAY_MINUTES - 1);
  return { startDt: `${dayKey}T${clock(start)}`, endDt: `${dayKey}T${clock(end)}`, allDayYn: 'N' };
}

/* 종일 줄의 빈 칸을 눌러 만드는 종일 일정(00:00~23:59로 저장) */
export const allDayTimes = (dayKey) => ({ startDt: `${dayKey}T00:00`, endDt: `${dayKey}T23:59`, allDayYn: 'Y' });

export const nowMinutes = (now) => now.getHours() * 60 + now.getMinutes();

/* 처음 열 때 시간표 맨 위에 올 분. 이번 주면 지금보다 한 시간 앞, 다른 주면 8시 조금 앞 */
export function initialScrollMinutes(days, now) {
  const today = dayKeyOf(now);
  const top = days.some((d) => dayKeyOf(d) === today) ? nowMinutes(now) - 60 : 8 * 60 - 20;
  return Math.max(0, top);
}
