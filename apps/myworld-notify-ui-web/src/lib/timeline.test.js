import { test } from 'node:test';
import assert from 'node:assert/strict';
import { EMPTY_ROOM, appendLive, countAdded, dayKey, dayLabel, groupByDay, lastLabel, mergeNewest, prependOlder, readUpTo, timeLabel, toTimeline } from './timeline.js';

const TZ = 'Asia/Seoul';
const n = (id, extra = {}) => ({ id, readYn: 'Y', occurredAt: '2026-12-23T01:00:00Z', ...extra });
const ids = (list) => list.map((x) => x.id);

test('toTimeline: 새것부터 온 쪽을 오래된 것부터로', () => {
  assert.deepEqual(ids(toTimeline([n('03'), n('02'), n('01')])), ['01', '02', '03']);
  assert.deepEqual(toTimeline(undefined), []);
});

const room = (list, extra = {}) => ({ timeline: list, hasNext: false, nextBefore: null, ...extra });

test('prependOlder: 옛 쪽을 앞에 붙이고 겹친 id는 하나만, 커서는 그 쪽의 것', () => {
  const merged = prependOlder(room([n('03'), n('04')], { hasNext: true, nextBefore: '03' }),
    { items: [n('03', { title: '새로 받은 것' }), n('02'), n('01')], hasNext: true, nextBefore: '01' });
  assert.deepEqual(ids(merged.timeline), ['01', '02', '03', '04']);
  assert.equal(merged.timeline[2].title, '새로 받은 것');
  assert.deepEqual([merged.hasNext, merged.nextBefore], [true, '01']);
  const last = prependOlder(merged, { items: [n('00')], hasNext: false, nextBefore: '00' });
  assert.deepEqual([ids(last.timeline)[0], last.hasNext, last.nextBefore], ['00', false, null]);
});

test('mergeNewest: 처음 읽은 쪽이 그대로 목록이 된다', () => {
  const first = mergeNewest(EMPTY_ROOM, { items: [n('03'), n('02')], hasNext: true, nextBefore: '02' });
  assert.deepEqual([ids(first.timeline), first.hasNext, first.nextBefore], [['02', '03'], true, '02']);
});

test('mergeNewest: 새 알림을 아래에 더하고 더 읽어 둔 옛 알림과 커서는 남긴다', () => {
  const known = room([n('01'), n('02'), n('03'), n('04')], { hasNext: true, nextBefore: '01' });
  const merged = mergeNewest(known, { items: [n('05'), n('04'), n('03')], hasNext: true, nextBefore: '03' });
  assert.deepEqual([ids(merged.timeline), merged.hasNext, merged.nextBefore], [['01', '02', '03', '04', '05'], true, '01']);
});

test('mergeNewest: 새 쪽이 덮는 구간에서 사라진 알림은 지운다', () => {
  const merged = mergeNewest(room([n('01'), n('02'), n('03'), n('04')]), { items: [n('04'), n('02')], hasNext: true, nextBefore: '02' });
  assert.deepEqual(ids(merged.timeline), ['01', '02', '04']);
});

test('mergeNewest: 읽어 둔 목록과 이어지지 않으면 새 쪽부터 다시 시작한다', () => {
  const merged = mergeNewest(room([n('01'), n('02')]), { items: [n('09'), n('08')], hasNext: true, nextBefore: '08' });
  assert.deepEqual([ids(merged.timeline), merged.hasNext, merged.nextBefore], [['08', '09'], true, '08']);
});

test('mergeNewest: 다음 쪽이 없으면 서버 것이 전부다', () => {
  const merged = mergeNewest(room([n('01'), n('02')], { hasNext: true, nextBefore: '01' }), { items: [n('02')], hasNext: false });
  assert.deepEqual([ids(merged.timeline), merged.hasNext, merged.nextBefore], [['02'], false, null]);
  assert.deepEqual(mergeNewest(room([n('01')]), { items: [], hasNext: false }).timeline, []);
});

test('readUpTo: 안 읽은 알림이 있을 때만 가장 새 id', () => {
  assert.equal(readUpTo([n('01', { readYn: 'N' }), n('02')]), '02');
  assert.equal(readUpTo([n('01'), n('02')]), null);
  assert.equal(readUpTo([]), null);
});

test('readUpTo: 이미 보낸 위치 뒤에 안 읽은 알림이 있을 때만 다시 보낸다', () => {
  const list = [n('01', { readYn: 'N' }), n('02', { readYn: 'N' })];
  assert.equal(readUpTo(list, '02'), null);
  assert.equal(readUpTo(list, '01'), '02');
  assert.equal(readUpTo([...list, n('03', { readYn: 'N' })], '02'), '03');
});

test('dayKey·dayLabel·timeLabel: 사용자 시간대로', () => {
  assert.equal(dayKey('2026-12-22T15:30:00Z', TZ), '2026-12-23');
  assert.equal(dayKey('2026-12-22T15:30:00Z', 'UTC'), '2026-12-22');
  assert.equal(dayLabel('2026-12-22T15:30:00Z', TZ), '2026년 12월 23일 수요일');
  assert.equal(timeLabel('2026-12-22T15:30:00Z', TZ), '00:30');
  assert.equal(timeLabel('2026-12-23T06:04:00Z', TZ), '15:04');
});

test('읽지 못한 시각은 빈 글자', () => {
  assert.equal(dayKey('어제', TZ), '');
  assert.equal(dayLabel(undefined, TZ), '');
  assert.equal(timeLabel('', TZ), '');
  assert.equal(lastLabel(null, new Date(), TZ), '');
});

test('lastLabel: 오늘은 시각, 올해는 월일, 다른 해는 연월일', () => {
  const now = new Date('2026-12-23T03:00:00Z');
  assert.equal(lastLabel('2026-12-23T01:02:00Z', now, TZ), '10:02');
  assert.equal(lastLabel('2026-12-03T01:02:00Z', now, TZ), '12월 3일');
  assert.equal(lastLabel('2025-12-03T01:02:00Z', now, TZ), '2025년 12월 3일');
});

test('groupByDay: 날짜가 바뀌는 곳에서 묶음을 나눈다', () => {
  const groups = groupByDay([
    n('01', { occurredAt: '2026-12-22T01:00:00Z' }),
    n('02', { occurredAt: '2026-12-22T14:59:00Z' }),
    n('03', { occurredAt: '2026-12-22T15:00:00Z' }),
  ], TZ);
  assert.deepEqual(groups.map((g) => [g.key, g.label, ids(g.items)]), [
    ['2026-12-22', '2026년 12월 22일 화요일', ['01', '02']],
    ['2026-12-23', '2026년 12월 23일 수요일', ['03']],
  ]);
});

test('appendLive: 새 알림을 끝에 더한다', () => {
  const next = appendLive(room([n('01'), n('02')]), n('03', { readYn: 'N' }));
  assert.deepEqual(ids(next.timeline), ['01', '02', '03']);
});

test('appendLive: 같은 id가 두 번 와도 한 번만 보인다(받은 room 그대로)', () => {
  const before = room([n('01'), n('02')]);
  const once = appendLive(before, n('03'));
  assert.equal(appendLive(once, n('03')), once);
  assert.equal(appendLive(before, n('02')), before);
});

test('appendLive: 늦게 도착한 옛 알림은 id 순서 자리에, 아직 읽지 않은 옛 쪽의 것은 더하지 않는다', () => {
  assert.deepEqual(ids(appendLive(room([n('01'), n('03')]), n('02')).timeline), ['01', '02', '03']);
  const paged = room([n('05'), n('06')], { hasNext: true, nextBefore: '05' });
  assert.equal(appendLive(paged, n('02')), paged);
  assert.deepEqual(ids(appendLive(room([n('05')]), n('02')).timeline), ['02', '05']);
  const added = appendLive(paged, n('07'));
  assert.deepEqual([ids(added.timeline), added.hasNext, added.nextBefore], [['05', '06', '07'], true, '05']);
});

test('appendLive: 빈 방에도 더한다', () => {
  assert.deepEqual(ids(appendLive(EMPTY_ROOM, n('01')).timeline), ['01']);
});

test('countAdded: 보던 목록의 가장 새 알림보다 뒤에 생긴 것만 센다', () => {
  assert.equal(countAdded([n('02'), n('03')], [n('01'), n('02'), n('03'), n('04'), n('05')]), 2);
  assert.equal(countAdded([n('02'), n('03')], [n('02'), n('03')]), 0);
  assert.equal(countAdded([], [n('01')]), 0);
});
