/**
 * @작성자 : zemnnni
 * @파일명 : periodBars
 * @작성일 : 2026-12-28
 * @설명 : Pink 기간을 이어진 막대로 그리기 위한 묶기와 칸 계산. 월간(일정 캘린더, Pink 캘린더)과 주간이 함께 쓴다.
 *        DOM 없이 값만 보고 정하므로 node:test로 확인한다.
 */
import { dayKeyOf } from './weekLayout.js';

/* "YYYY-MM-DD" → "M/D" - 막대에 기간을 한 줄로 압축해서 보여주기 위함 */
const shortDate = (dateStr) => { const [, m, d] = dateStr.split('-'); return `${parseInt(m, 10)}/${parseInt(d, 10)}`; };

/* ── 공유 생리 기간을 시작일~종료일에 걸친 막대 하나로 이어 붙이기 위한 좌표 계산.
   달력 그리드가 항상 6주×7일 고정이라는 점을 이용해, 각 기간을 주(week) 경계에서 잘라
   세그먼트로 나누고(주가 바뀌면 막대도 끊어서 다음 줄에 이어 그림), 같은 줄에서 겹치는
   막대는 레인(월 칸은 최대 2단)을 나눠 배정한다. 위치는 CSS Grid의 grid-row/grid-column에
   그대로 얹으므로 셀 높이가 콘텐츠에 따라 들쭉날쭉해도 항상 정확히 정렬된다.

   주의: 막대가 명시적 grid-row/grid-column을 갖는 순간, CSS Grid는 그 칸들을 먼저
   점유된 것으로 취급하고 나서야 나머지(day cell)를 자동 배치한다 - DOM 순서상 day cell이
   먼저 나와도 예외 없음. day cell에 explicit grid 좌표를 안 주면 막대가 걸친 칸의 day cell이
   자기 자리를 뺏기고 뒤로 밀려버린다(실제로 겪은 버그). 그래서 CalendarGrid/PeriodCalendarGrid
   양쪽 다 각 .calendar-cell에도 반드시 동일한 방식의 gridRow/gridColumn을 명시해야 한다 ── */
/* 본인 생리 기록도 공유받은 상대와 동일하게 시작일~종료일이 이어진 막대로 보이도록,
   하루 단위로 내려오는 periodDays(PERIOD 타입) 중 연속된 날짜(predicted 여부도 같아야 함)를
   하나의 구간으로 묶는다 - computeSharedPeriodBars가 기대하는 {startDate, endDate, predicted} 형태 */
export function groupOwnPeriodRanges(periodDays) {
  const sorted = periodDays
    .filter((p) => p.type === 'PERIOD')
    .map((p) => ({ date: p.date, predicted: !!p.predicted }))
    .sort((a, b) => a.date.localeCompare(b.date));

  const ranges = [];
  for (const d of sorted) {
    const last = ranges[ranges.length - 1];
    let expectedNext = null;
    if (last) {
      const [y, m, day] = last.endDate.split('-').map(Number);
      expectedNext = dayKeyOf(new Date(y, m - 1, day + 1));
    }
    if (last && last.predicted === d.predicted && expectedNext === d.date) {
      last.endDate = d.date;
    } else {
      ranges.push({ startDate: d.date, endDate: d.date, predicted: d.predicted });
    }
  }
  return ranges;
}

export function computeSharedPeriodBars(days, entries, maxLanes = 2) {
  const gridStartKey = dayKeyOf(days[0]);
  const gridEndKey = dayKeyOf(days[days.length - 1]);
  const indexOf = new Map(days.map((d, i) => [dayKeyOf(d), i]));

  const segments = [];
  for (const entry of entries) {
    const start = entry.startDate < gridStartKey ? gridStartKey : entry.startDate;
    const end = entry.endDate > gridEndKey ? gridEndKey : entry.endDate;
    if (start > end) continue;
    const startIdx = indexOf.get(start);
    const endIdx = indexOf.get(end);
    if (startIdx == null || endIdx == null) continue;

    let cursor = startIdx;
    while (cursor <= endIdx) {
      const rowIndex = Math.floor(cursor / 7);
      const rowLastIdx = rowIndex * 7 + 6;
      const segEndIdx = Math.min(endIdx, rowLastIdx);
      /* 기간이 주(週) 경계를 넘어가면 막대가 여러 세그먼트로 끊기는데, 세그먼트마다 "8/1~8/5"
         같은 전체 구간 라벨을 반복해서 넣으면 마치 같은 기록이 여러 번 찍힌 것처럼 보인다 -
         라벨은 실제 시작일이 포함된 첫 세그먼트에만 달고 나머지는 이어지는 막대만 표시 */
      segments.push({ rowIndex, colStart: cursor % 7, colEnd: segEndIdx % 7, entry, isFirstSegment: cursor === startIdx });
      cursor = segEndIdx + 1;
    }
  }

  const byRow = {};
  for (const seg of segments) (byRow[seg.rowIndex] ??= []).push(seg);

  const bars = [];
  for (const rowSegs of Object.values(byRow)) {
    rowSegs.sort((a, b) => a.colStart - b.colStart);
    const laneEnds = []; /* laneEnds[lane] = 그 레인에 마지막으로 놓인 막대의 colEnd */
    for (const seg of rowSegs) {
      let lane = laneEnds.findIndex((end) => end < seg.colStart);
      if (lane === -1) lane = Math.min(laneEnds.length, maxLanes - 1); /* 월 칸은 최대 2레인 - 3개 이상 겹치면 드물게 살짝 겹쳐 보임 */
      laneEnds[lane] = seg.colEnd;
      bars.push({ ...seg, lane });
    }
  }
  return bars;
}

/*
 * 일정 캘린더에 그릴 Pink 값을 날짜별로 묶는다. 월간과 주간이 모두 이것만 받아 그린다.
 * show는 "Pink 주기 표시" 설정이다. 켜진 것을 알 때(true)만 담고, 꺼졌거나 아직 모르면(null) 비워 둔다.
 */
export function shownPeriods(show, items, dayOf) {
  const map = {};
  if (show !== true) return map;
  for (const p of items) (map[dayOf(p)] ??= []).push(p);
  return map;
}

/* 막대가 차지하는 행별 최대 레인 수 - 날짜 칸의 예약 트랙 높이를 "실제로 막대가 있는 주"에만
   내주기 위해 사용 (막대가 없는 주까지 매번 빈 자리를 예약해 달력이 통째로 밀려 보이는 것 방지) */
export function maxLanesByRow(bars) {
  const m = {};
  for (const bar of bars) m[bar.rowIndex] = Math.max(m[bar.rowIndex] ?? 0, bar.lane + 1);
  return m;
}

export function periodRangeLabel({ startDate, endDate }) {
  return startDate === endDate ? shortDate(startDate) : `${shortDate(startDate)}~${shortDate(endDate)}`;
}

/*
 * 주간에 보일 Pink 기간. own은 내 하루 단위 기록, shared는 공유받은 상대의 기간이고, 둘 다 월간의 일정 캘린더가 받는 값 그대로다.
 * bars는 한 줄(겹치면 줄을 더 쓴다)의 막대로 이름(name, 내 것은 빈 글자)과 주 밖으로 이어지는지를 갖고,
 * byDay는 "YYYY-MM-DD"별로 그날 걸친 { name, predicted }다. 내 것이 먼저다.
 */
export function weekPeriods(days, own, shared) {
  const entries = [...groupOwnPeriodRanges(own).map((r) => ({ ...r, userId: 'own', nickname: '' })), ...shared];
  const first = dayKeyOf(days[0]), last = dayKeyOf(days[days.length - 1]);
  const bars = computeSharedPeriodBars(days, entries, Infinity).map(({ entry, colStart, colEnd, lane }) => ({
    key: `${entry.userId}-${entry.startDate}-${entry.predicted}`,
    name: entry.nickname, predicted: entry.predicted, range: periodRangeLabel(entry),
    colStart, colEnd, lane, contLeft: entry.startDate < first, contRight: entry.endDate > last,
  }));
  const byDay = {};
  for (const day of days.map(dayKeyOf)) {
    const found = entries.filter((e) => e.startDate <= day && day <= e.endDate);
    if (found.length > 0) byDay[day] = found.map((e) => ({ name: e.nickname, predicted: e.predicted }));
  }
  return { bars, lanes: Math.max(0, ...bars.map((b) => b.lane + 1)), byDay };
}

/* 화면 읽기에 읽힐 그날의 Pink 표시: "Pink 기간", "지어낸 상대 Pink 예정" */
export const periodSpoken = ({ name, predicted }) => `${name ? `${name} ` : ''}Pink ${predicted ? '예정' : '기간'}`;
