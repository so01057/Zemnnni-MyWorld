import test from 'node:test';
import assert from 'node:assert/strict';
import { computeSharedPeriodBars, groupOwnPeriodRanges, periodRangeLabel, periodSpoken, shownPeriods, weekPeriods } from './periodBars.js';
import { readFileSync } from 'node:fs';
import { UNKNOWN_SETTINGS } from './planSettings.js';
import { dayKeyOf, weekDays } from './weekLayout.js';

const week = weekDays(new Date(2026, 11, 23)); /* 12월 20일(일) ~ 26일(토) */
const nextWeek = weekDays(new Date(2026, 11, 30));
const own = (from, to, predicted = false) => {
  const days = [];
  for (let d = new Date(2026, 11, from); d <= new Date(2026, 11, to); d = new Date(d.getFullYear(), d.getMonth(), d.getDate() + 1)) {
    days.push({ date: dayKeyOf(d), type: 'PERIOD', predicted });
  }
  return days;
};
const shared = (userId, startDate, endDate, predicted = false) => ({ userId, nickname: `지어낸 ${userId}`, startDate, endDate, predicted });
const shape = ({ bars }) => bars.map((b) => [b.name, b.predicted, b.colStart, b.colEnd, b.lane, b.contLeft, b.contRight]);

test('주 경계에 걸친 기간은 두 주에 나뉘고, 이어지는 쪽과 온전한 기간 글자가 남는다', () => {
  const days = own(25, 29);
  assert.deepEqual(shape(weekPeriods(week, days, [])), [['', false, 5, 6, 0, false, true]]);
  assert.deepEqual(shape(weekPeriods(nextWeek, days, [])), [['', false, 0, 2, 0, true, false]]);
  assert.equal(weekPeriods(nextWeek, days, []).bars[0].range, '12/25~12/29', '시작일이 안 보이는 주에도 언제부터인지 안다');
  assert.deepEqual(Object.keys(weekPeriods(nextWeek, days, []).byDay), ['2026-12-27', '2026-12-28', '2026-12-29']);
});

test('기록과 예정이 이어지면 한 줄에 막대 둘로 나뉜다', () => {
  const periods = weekPeriods(week, [...own(21, 22), ...own(23, 25, true)], []);
  assert.deepEqual(shape(periods), [['', false, 1, 2, 0, false, false], ['', true, 3, 5, 0, false, false]]);
  assert.equal(periods.lanes, 1);
  assert.deepEqual(['2026-12-22', '2026-12-23'].map((d) => periods.byDay[d].map(periodSpoken)), [['Pink 기간'], ['Pink 예정']]);
});

test('내 것과 상대 것이 겹치면 줄을 나누고, 셋이 겹쳐도 포개지 않는다', () => {
  const periods = weekPeriods(week, own(21, 24), [shared('가', '2026-12-23', '2026-12-26', true), shared('나', '2026-12-22', '2026-12-23')]);
  assert.deepEqual(shape(periods), [['', false, 1, 4, 0, false, false], ['지어낸 나', false, 2, 3, 1, false, false], ['지어낸 가', true, 3, 6, 2, false, false]]);
  assert.equal(periods.lanes, 3);
  assert.deepEqual(periods.byDay['2026-12-23'].map(periodSpoken), ['Pink 기간', '지어낸 가 Pink 예정', '지어낸 나 Pink 기간']);
});

test('표시를 끄거나 이 주에 없으면 줄이 없고, 가임기·배란일은 넣지 않는다', () => {
  const none = { bars: [], lanes: 0, byDay: {} };
  assert.deepEqual(weekPeriods(week, [], []), none);
  assert.deepEqual(weekPeriods(week, own(1, 5), [shared('가', '2026-12-28', '2026-12-30')]), none);
  assert.deepEqual(weekPeriods(week, [{ date: '2026-12-22', type: 'FERTILE', predicted: true }, { date: '2026-12-23', type: 'OVULATION', predicted: true }], []), none);
});

test('월간은 주마다 끊고 첫 조각에만 이름을 달며, 겹쳐도 두 줄까지다', () => {
  const grid = Array.from({ length: 42 }, (_, i) => new Date(2026, 10, 29 + i));
  const bars = computeSharedPeriodBars(grid, groupOwnPeriodRanges(own(25, 29)));
  assert.deepEqual(bars.map((b) => [b.rowIndex, b.colStart, b.colEnd, b.isFirstSegment]), [[3, 5, 6, true], [4, 0, 2, false]]);
  const three = computeSharedPeriodBars(grid, ['가', '나', '다'].map((id) => shared(id, '2026-12-22', '2026-12-23')));
  assert.deepEqual(three.map((b) => b.lane), [0, 1, 1]);
  assert.equal(periodRangeLabel({ startDate: '2026-12-05', endDate: '2026-12-05' }), '12/5');
});

test('"Pink 주기 표시"가 켜진 것을 알기 전에는 내 것도 상대 것도 담지 않는다', () => {
  const mine = own(21, 22), theirs = [shared('가', '2026-12-22', '2026-12-23', true)];
  const weekOf = (show) => weekPeriods(
    week, Object.values(shownPeriods(show, mine, (p) => p.date)).flat(), Object.values(shownPeriods(show, theirs, (p) => p.startDate)).flat(),
  );
  for (const show of [null, undefined, false]) assert.deepEqual(weekOf(show), { bars: [], lanes: 0, byDay: {} }, String(show));
  assert.deepEqual(weekOf(true).byDay['2026-12-22'].map(periodSpoken), ['Pink 기간', '지어낸 가 Pink 예정']);
  assert.deepEqual(Object.keys(shownPeriods(true, mine, (p) => p.date)), ['2026-12-21', '2026-12-22']);
});

/* 답이 늦거나 실패한 화면은 e2e-screens.mjs의 period-late-on, period-late-off, period-failed 장면이 본다 */
test('설정 답을 받기 전의 처음 값은 모름(null)이고, 월간과 주간이 같은 값을 받는다', () => {
  const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8');
  assert.equal(UNKNOWN_SETTINGS.showPeriod, null);
  assert.match(readFileSync(new URL('./usePlanSettings.js', import.meta.url), 'utf8'), /useState\(\{ \.\.\.UNKNOWN_SETTINGS,/);
  assert.equal(app.match(/periodByDay=\{periodByDay\} sharedPeriodByDay=\{sharedPeriodByDay\}/g)?.length, 2);
  assert.equal(app.match(/shownPeriods\(showPeriod, /g)?.length, 2);
});
