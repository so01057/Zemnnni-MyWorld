import { createNewTally } from './arrivals.js';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  EMPTY_ROOM, ROOM_HARD_LIMIT, ROOM_LIMIT, appendLive, capAround, addedItems, capNewest, dayKey, dayLabel, groupByDay, isBeyond, lastLabel, mergeNewest, prependOlder, readUpTo, timeLabel,
  toTimeline, unreadIds,
} from './timeline.js';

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

test('readUpTo: 아직 보내지 않은 안 읽은 알림이 남아 있을 때만 다시 보낸다', () => {
  const list = [n('01', { readYn: 'N' }), n('02', { readYn: 'N' })];
  assert.equal(readUpTo(list, unreadIds(list)), null);
  assert.equal(readUpTo(list, new Set(['01'])), '02');
  assert.equal(readUpTo([...list, n('03', { readYn: 'N' })], unreadIds(list)), '03');
});

test('readUpTo: 늦게 온 알림(발생 시각이 이르거나 같은 초라 id가 보낸 위치보다 작다)도 가장 새 id로 다시 보낸다', () => {
  const seenList = [n('02', { readYn: 'N' }), n('05', { readYn: 'N' })];
  const sent = unreadIds(seenList);
  const late = toTimeline([...seenList, n('01', { readYn: 'N' })]);
  assert.equal(readUpTo(late, sent), '05');
  const sameSecond = toTimeline([...seenList, n('04', { readYn: 'N' })]);
  assert.equal(readUpTo(sameSecond, sent), '05');
  assert.equal(readUpTo(sameSecond, unreadIds(sameSecond)), null);
});

test('unreadIds: 안 읽은 알림의 id만', () => {
  assert.deepEqual([...unreadIds([n('01', { readYn: 'N' }), n('02'), n('03', { readYn: 'N' })])], ['01', '03']);
  assert.equal(unreadIds([]).size, 0);
});

test('capNewest: 상한을 넘으면 오래된 것부터 내리고 커서를 남은 것의 가장 오래된 id로 둔다', () => {
  const list = Array.from({ length: 6 }, (_, i) => n(`0${i + 1}`));
  const capped = capNewest(room(list), 4);
  assert.deepEqual(ids(capped.timeline), ['03', '04', '05', '06']);
  assert.equal(capped.hasNext, true);
  assert.equal(capped.nextBefore, '03');
});

test('capNewest: 상한 안이면 받은 room 그대로, 기본 상한은 500', () => {
  const same = room([n('01'), n('02')], { hasNext: true, nextBefore: '01' });
  assert.equal(capNewest(same, 2), same);
  assert.equal(ROOM_LIMIT, 500);
  const many = room(Array.from({ length: ROOM_LIMIT + 100 }, (_, i) => n(String(i).padStart(4, '0'))));
  const capped = capNewest(many);
  assert.equal(capped.timeline.length, ROOM_LIMIT);
  assert.equal(capped.timeline[0].id, '0100');
  assert.equal(capped.nextBefore, '0100');
});

test('capNewest 뒤 prependOlder: 내린 알림을 위로 올려 다시 받는다', () => {
  const capped = capNewest(room([n('01'), n('02'), n('03'), n('04')]), 2);
  const again = prependOlder(capped, { items: [n('02'), n('01')], hasNext: false });
  assert.deepEqual(ids(again.timeline), ['01', '02', '03', '04']);
  assert.equal(again.hasNext, false);
});

const seq = (count) => Array.from({ length: count }, (_, i) => n(String(i + 1).padStart(4, '0')));

test('capAround: 상한 안이면 받은 room 그대로, 기본 상한은 2000', () => {
  const same = room(seq(4), { hasNext: true, nextBefore: '0001' });
  assert.equal(capAround(same, '0002', 4), same);
  assert.equal(ROOM_HARD_LIMIT, 2000);
  assert.ok(ROOM_HARD_LIMIT > ROOM_LIMIT);
  const capped = capAround(room(seq(ROOM_HARD_LIMIT + 50)), '2000');
  assert.equal(capped.timeline.length, ROOM_HARD_LIMIT);
});

test('capAround: 아래쪽을 보고 있으면 오래된 것을 내리고 커서를 남은 것의 가장 오래된 id로 둔다', () => {
  const capped = capAround(room(seq(10)), '0008', 7);
  assert.deepEqual(ids(capped.timeline), ['0004', '0005', '0006', '0007', '0008', '0009', '0010']);
  assert.deepEqual([capped.hasNext, capped.nextBefore, capped.hasNewer], [true, '0004', undefined]);
  const again = prependOlder(capped, { items: [n('0003'), n('0002'), n('0001')], hasNext: false });
  assert.deepEqual(ids(again.timeline), ids(seq(10)));
});

test('capAround: 위쪽을 보고 있으면 새것을 내리고 hasNewer를 켠다. 옛 쪽 커서는 그대로다', () => {
  const capped = capAround(room(seq(10), { hasNext: true, nextBefore: '0001' }), '0002', 7);
  assert.deepEqual(ids(capped.timeline), ['0001', '0002', '0003', '0004', '0005', '0006', '0007']);
  assert.deepEqual([capped.hasNext, capped.nextBefore, capped.hasNewer], [true, '0001', true]);
});

test('capAround: 보는 알림은 내리지 않는다. 보는 자리를 모르면 오래된 것을 내린다', () => {
  for (const anchor of ['0001', '0003', '0005', '0006', '0008', '0010']) {
    const capped = capAround(room(seq(10)), anchor, 6);
    assert.equal(capped.timeline.length, 6);
    assert.ok(ids(capped.timeline).includes(anchor), anchor);
  }
  assert.deepEqual(ids(capAround(room(seq(5)), null, 3).timeline), ['0003', '0004', '0005']);
  assert.deepEqual(ids(capAround(room(seq(5)), '9999', 3).timeline), ['0003', '0004', '0005']);
  /* 지워져 목록에 없는 id면 그 자리의 다음 알림을 본다 */
  const gone = capAround(room([n('0001'), n('0003'), n('0004'), n('0005'), n('0006')]), '0002', 4);
  assert.deepEqual(ids(gone.timeline), ['0001', '0003', '0004', '0005']);
});

test('hasNewer: 끝보다 새 알림은 더하지 않고(isBeyond), 사이에 들어갈 늦게 온 알림은 더한다', () => {
  const cut = capAround(room(seq(10)), '0002', 7);
  assert.equal(isBeyond(cut, n('0011')), true);
  assert.equal(appendLive(cut, n('0011')), cut);
  assert.equal(isBeyond(cut, n('00055')), false);
  const late = appendLive(cut, n('00055'));
  assert.deepEqual([late.timeline.length, late.hasNewer], [8, true]);
  assert.equal(capNewest(cut, 3).hasNewer, true);
  assert.equal(isBeyond(room(seq(3)), n('0009')), false);
  assert.equal(appendLive(room(seq(3)), n('0009')).timeline.length, 4);
});

test('hasNewer: 위로 더 읽어도 남고, 새 쪽과 이어지면 풀린다', () => {
  const cut = capAround(room(seq(10).slice(2), { hasNext: true, nextBefore: '0003' }), '0004', 6);
  assert.deepEqual([ids(cut.timeline).at(-1), cut.hasNewer], ['0008', true]);
  const older = prependOlder(cut, { items: [n('0002'), n('0001')], hasNext: false });
  assert.deepEqual([older.timeline.length, older.hasNewer, older.hasNext], [8, true, false]);
  const joined = mergeNewest(cut, { items: [n('0011'), n('0010'), n('0009'), n('0008')], hasNext: true, nextBefore: '0008' }, true);
  assert.deepEqual([ids(joined.timeline).at(-1), joined.timeline.length, joined.hasNewer, joined.nextBefore], ['0011', 9, undefined, '0003']);
});

test('hasNewer: 새 쪽과 이어지지 않으면 위를 읽는 중에는 그대로 두고, 맨 아래에서는 새 쪽부터 다시 시작한다', () => {
  const cut = capAround(room(seq(10)), '0002', 7);
  const page = { items: [n('0020'), n('0019')], hasNext: true, nextBefore: '0019' };
  assert.equal(mergeNewest(cut, page, true), cut);
  const restarted = mergeNewest(cut, page);
  assert.deepEqual([ids(restarted.timeline), restarted.hasNext, restarted.nextBefore, restarted.hasNewer], [['0019', '0020'], true, '0019', undefined]);
  /* 내린 적 없는 목록은 위를 읽는 중이어도 지금처럼 새 쪽부터 다시 시작한다 */
  assert.deepEqual(ids(mergeNewest(room(seq(3)), page, true).timeline), ['0019', '0020']);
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

const u = (id) => n(id, { readYn: 'N' });

const countNew = (before, after) => createNewTally().count(addedItems(before, after));

test('addedItems: 보던 목록에 없던 안 읽은 알림을 센다', () => {
  assert.equal(countNew([n('02'), n('03')], [n('02'), n('03'), u('04'), u('05')]), 2);
  assert.equal(countNew([n('02'), n('03')], [n('02'), n('03')]), 0);
  assert.equal(countNew([], [u('01')]), 0);
});

test('addedItems: 늦게 온 알림과 같은 초 알림은 id가 작아도 세고, 이미 읽은 것은 세지 않는다', () => {
  assert.equal(countNew([n('02'), n('05')], [u('01'), n('02'), u('04'), n('05')]), 2);
  assert.equal(countNew([n('02'), n('05')], [n('01'), n('02'), n('05'), n('06')]), 0);
});
