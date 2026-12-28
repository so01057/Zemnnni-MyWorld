import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  allDayTimes, dayKeyOf, hiddenBarCounts, initialScrollMinutes, layoutBars, layoutDay, loadRange, monthForms, monthTitle, slotTimes, stepCursor, weekDays, weekForms, weekTitle, weekTitleShort,
} from './weekLayout.js';

const DAY = '2026-12-23';
const week = weekDays(new Date(2026, 11, 23)); /* 12월 20일(일) ~ 26일(토) */
const ev = (id, startDt, endDt, allDayYn = 'N') => ({ id, title: id, startDt: `${startDt}:00`, endDt: `${endDt}:00`, allDayYn });
const at = (id, from, to) => ev(id, `${DAY}T${from}`, `${DAY}T${to}`);
const barsOf = (events) => layoutBars(week, events).bars.map((b) => [b.ev.id, b.colStart, b.colEnd, b.lane, b.contLeft, b.contRight]);
const blocksOf = (events) => layoutDay(events, DAY).map((b) => [b.ev.id, b.top, b.height, b.col, b.cols]);

test('한 주는 일요일부터 토요일까지이고 달·해를 넘는다', () => {
  assert.deepEqual([week[0], week[6]].map(dayKeyOf), ['2026-12-20', '2026-12-26']);
  const cross = weekDays(new Date(2027, 0, 1));
  assert.deepEqual([cross[0], cross[6]].map(dayKeyOf), ['2026-12-27', '2027-01-02']);
  assert.equal(weekTitle(week), '2026년 12월 20일 ~ 26일');
  assert.equal(weekTitle(weekDays(new Date(2026, 10, 30))), '2026년 11월 29일 ~ 12월 5일');
  assert.equal(weekTitle(cross), '2026년 12월 27일 ~ 2027년 1월 2일');
  assert.equal(weekTitleShort(cross), '12.27~1.2');
  assert.equal(weekTitleShort(week), '12.20~26');
});

test('이동 줄의 글자는 가장 좁아도 달이 남고, 주간은 달과 첫날이 남는다', () => {
  assert.equal(monthTitle(2026, 11), '2026년 12월');
  assert.deepEqual(monthForms(2026, 11), [['full', '2026년 12월'], ['short', '2026.12'], ['month', '12월']]);
  assert.deepEqual(weekForms(weekDays(new Date(2027, 0, 1))), [['range', '12.27~1.2'], ['day', '12.27']]);
});

test('이동 줄의 달·기간은 화면 읽기에 온전한 글자 한 덩어리로 읽히고, 보이는 짧은 글은 읽히지 않는다', () => {
  const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8');
  assert.match(app, /<span className="plan-sr-only">\{title\}<\/span>/);
  assert.match(app, /<span key=\{form\} className=\{`plan-label-\$\{form\}`\} aria-hidden="true">\{text\}<\/span>/);
  assert.doesNotMatch(app, /\{year\}년 \{month \+ 1\}월/, '값마다 글자를 나누면 조각조각 읽힌다');
});

test('이전·다음은 주간이면 7일, 월간이면 한 달이고 이번 달로 돌아오면 오늘이다', () => {
  const today = new Date(2026, 11, 26, 15, 30);
  const go = (view, from, dir) => dayKeyOf(stepCursor(view, from, dir, today));
  assert.equal(go('week', new Date(2026, 11, 26), 1), '2027-01-02');
  assert.equal(go('week', new Date(2027, 0, 2), -1), '2026-12-26');
  assert.equal(go('month', new Date(2027, 0, 31), 1), '2027-02-01', '31일에서 넘겨도 달을 건너뛰지 않는다');
  assert.equal(go('month', new Date(2027, 0, 1), -1), '2026-12-26');
});

test('받아 두는 범위는 그 달의 날짜가 든 주를 모두 덮는다', () => {
  for (let year = 2024; year <= 2032; year++) {
    for (let month = 0; month < 12; month++) {
      const { from, to } = loadRange(year, month);
      assert.ok(from <= dayKeyOf(weekDays(new Date(year, month, 1))[0]), `${year}-${month + 1} 첫 주`);
      assert.ok(to >= dayKeyOf(weekDays(new Date(year, month + 1, 0))[6]), `${year}-${month + 1} 마지막 주`);
    }
  }
});

test('여러 날 일정은 한 막대로 놓고, 주 경계를 넘으면 잘라 이어짐을 표시한다', () => {
  assert.deepEqual(barsOf([
    ev('안쪽', '2026-12-21T00:00', '2026-12-23T23:59', 'Y'),
    ev('앞에서', '2026-12-18T00:00', '2026-12-20T23:59', 'Y'),
    ev('뒤로', '2026-12-25T00:00', '2026-12-28T23:59', 'Y'),
    ev('통째', '2026-12-01T00:00', '2027-01-31T23:59', 'Y'),
    ev('다른 주', '2026-12-27T00:00', '2026-12-27T23:59', 'Y'),
  ]), [
    ['통째', 0, 6, 0, true, true],
    ['앞에서', 0, 0, 1, true, false],
    ['안쪽', 1, 3, 1, false, false],
    ['뒤로', 5, 6, 1, false, true],
  ]);
});

test('자정을 넘는 시간 일정은 월간과 같이 막대이고 시간표에는 없다', () => {
  const night = ev('밤샘', `${DAY}T23:00`, '2026-12-24T01:00');
  assert.deepEqual(barsOf([night]), [['밤샘', 3, 4, 0, false, false]]);
  assert.deepEqual(blocksOf([night]), []);
});

test('종일(00:00~23:59)은 막대, 하루 안의 시간 일정은 막대가 아니다', () => {
  assert.deepEqual(barsOf([ev('종일', `${DAY}T00:00`, `${DAY}T23:59`, 'Y'), at('회의', '09:00', '10:00')]), [['종일', 3, 3, 0, false, false]]);
});

test('반복 회차는 저마다 다른 일정으로 놓인다', () => {
  const rule = (id, day) => ({ ...ev(id, `${day}T09:00`, `${day}T10:00`), recurrenceRuleId: 'r1' });
  const events = [rule('r1_a', '2026-12-21'), rule('r1_b', DAY)];
  assert.deepEqual(layoutDay(events, '2026-12-21').map((b) => b.ev.id), ['r1_a']);
  assert.deepEqual(layoutDay(events, DAY).map((b) => b.ev.id), ['r1_b']);
});

test('4줄을 넘은 막대는 날짜마다 몇 개가 가려졌는지 센다', () => {
  const events = Array.from({ length: 6 }, (_, i) => ev(`e${i}`, `${DAY}T00:00`, i === 5 ? '2026-12-24T23:59' : `${DAY}T23:59`, 'Y'));
  const { bars, lanes } = layoutBars(week, events);
  assert.equal(lanes, 6);
  assert.deepEqual(hiddenBarCounts(bars), [0, 0, 0, 2, 0, 0, 0], '긴 막대가 위라 24일에는 가려진 것이 없다');
});

test('겹치는 시간 일정은 칸을 나누고, 끝난 칸은 다시 쓰고, 맞닿은 일정은 나누지 않는다', () => {
  assert.deepEqual(blocksOf([
    at('다', '10:30', '11:30'), at('가', '09:00', '11:00'), at('나', '09:30', '10:30'), at('라', '11:30', '12:00'),
  ]), [
    ['가', 540, 120, 0, 2], ['나', 570, 60, 1, 2], ['다', 630, 60, 1, 2], ['라', 690, 30, 0, 1],
  ]);
});

test('아주 짧은 일정도 누를 높이가 있고, 그 높이로 겹치면 나란히 놓고, 자정 아래로 넘치지 않는다', () => {
  assert.deepEqual(blocksOf([at('점', '09:00', '09:00'), at('곧', '09:10', '09:40')]), [['점', 540, 24, 0, 2], ['곧', 550, 30, 1, 2]]);
  assert.deepEqual(blocksOf([at('끝', '23:50', '23:59')]), [['끝', 1416, 24, 0, 1]]);
});

test('누른 자리는 가장 가까운 15분부터 한 시간이고 하루를 넘지 않는다', () => {
  const times = (m) => { const t = slotTimes(DAY, m); return [t.startDt.slice(11), t.endDt.slice(11), t.allDayYn]; };
  assert.deepEqual(times(720), ['12:00', '13:00', 'N']);
  assert.deepEqual(times(607.4), ['10:00', '11:00', 'N']);
  assert.deepEqual(times(607.6), ['10:15', '11:15', 'N']);
  assert.deepEqual(times(-3), ['00:00', '01:00', 'N']);
  assert.deepEqual(times(23 * 60 + 30), ['23:30', '23:59', 'N']);
  assert.deepEqual(times(1440), ['23:45', '23:59', 'N']);
  assert.deepEqual(allDayTimes(DAY), { startDt: `${DAY}T00:00`, endDt: `${DAY}T23:59`, allDayYn: 'Y' });
});

test('처음 열면 이번 주는 지금 시각, 다른 주는 8시 근처다', () => {
  assert.equal(initialScrollMinutes(week, new Date(2026, 11, 26, 15, 30)), 870);
  assert.equal(initialScrollMinutes(week, new Date(2026, 11, 26, 0, 10)), 0);
  assert.equal(initialScrollMinutes(week, new Date(2027, 0, 9, 15, 30)), 460);
});
