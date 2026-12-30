import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createAnnounceGate, createNewTally } from './arrivals.js';
import { addedItems, appendLive, capAround, isBeyond, mergeNewest } from './timeline.js';

const id = (n) => `01FAKE${String(n).padStart(3, '0')}`;
const noti = (n, extra = {}) => ({ id: id(n), service: 'plan', readYn: 'N', ...extra });
const rooms = (...list) => ({ rooms: list.map(([service, n]) => ({ service, unreadCount: 0, last: { id: id(n) } })) });

test('announce: 화면을 열기 전에 온 알림이 다시 오면 말하지 않는다', () => {
  const gate = createAnnounceGate();
  gate.mark(rooms(['plan', 5], ['invest', 4]));
  assert.equal(gate.admit(noti(3, { readYn: 'Y' })), false);
  assert.equal(gate.admit(noti(4)), false);
  assert.equal(gate.admit(noti(5)), false);
  assert.equal(gate.admit(noti(2, { service: 'invest' })), false);
});

test('announce: 끊긴 사이에 온 알림은 다시 읽은 목록에 있어도 한 번 말한다', () => {
  const gate = createAnnounceGate();
  gate.mark(rooms(['plan', 5]));
  gate.mark(rooms(['plan', 7]));
  assert.equal(gate.admit(noti(6)), true);
  assert.equal(gate.admit(noti(7)), true);
  assert.equal(gate.admit(noti(7)), false);
});

test('announce: 기준에 없는 방의 첫 알림은 말한다. 첫 목록 전에 온 알림도 말한다', () => {
  const early = createAnnounceGate();
  assert.equal(early.admit(noti(1)), true);
  const gate = createAnnounceGate();
  gate.mark(rooms(['plan', 5]));
  assert.equal(gate.admit(noti(2, { service: 'blog' })), true);
});

test('announce: seen이 비워진 뒤에도 기준은 남는다', () => {
  const gate = createAnnounceGate(2);
  gate.mark(rooms(['plan', 5]));
  [6, 7, 8].forEach((n) => assert.equal(gate.admit(noti(n)), true));
  assert.equal(gate.admit(noti(5)), false);
});

test('announce: 로그아웃하거나 계정이 바뀌면 둘 다 비운다', () => {
  const gate = createAnnounceGate();
  gate.mark(rooms(['plan', 5]));
  gate.admit(noti(6));
  gate.reset();
  gate.mark(rooms(['plan', 2]));
  assert.equal(gate.admit(noti(6)), true);
  assert.equal(gate.admit(noti(3)), true);
  assert.equal(gate.admit(noti(2)), false);
});

/* 위를 읽다가 새 쪽을 내린 목록: 1~4 가운데 3, 4를 내렸다 */
const droppedRoom = (tally) => {
  const full = { timeline: [1, 2, 3, 4].map((n) => noti(n)), hasNext: false, nextBefore: null };
  const room = capAround(full, id(1), 2);
  tally.drop(full.timeline, room.timeline);
  return room;
};
const arrive = (room, tally, item) => {
  assert.equal(appendLive(room, item), room);
  return isBeyond(room, item) ? tally.count([item]) : 0;
};

test('new below: 같은 알림이 두 번 오면 1, 정말 새 알림은 센다', () => {
  const tally = createNewTally();
  const room = droppedRoom(tally);
  assert.equal(arrive(room, tally, noti(9)), 1);
  assert.equal(arrive(room, tally, noti(9)), 0);
  assert.equal(arrive(room, tally, noti(8)), 1);
  assert.equal(arrive(room, tally, noti(10, { readYn: 'Y' })), 0);
});

test('new below: 화면에서 내려간 알림이 다시 오면 0', () => {
  const tally = createNewTally();
  const room = droppedRoom(tally);
  assert.equal(arrive(room, tally, noti(3)), 0);
  assert.equal(arrive(room, tally, noti(4)), 0);
});

test('new below: 새 쪽을 합칠 때 이미 셌거나 내려간 알림은 세지 않고 늦게 온 알림은 센다', () => {
  const tally = createNewTally();
  const room = droppedRoom(tally);
  arrive(room, tally, noti(9));
  const next = mergeNewest(room, { items: [9, 6, 4, 3, 2].map((n) => noti(n)), hasNext: true }, true);
  assert.equal(tally.count(addedItems(room.timeline, next.timeline)), 1);
});

test('new below: 맨 아래에서 새 쪽을 다시 읽으면 0부터 센다', () => {
  const tally = createNewTally();
  const room = droppedRoom(tally);
  arrive(room, tally, noti(9));
  tally.clear();
  assert.equal(tally.count([noti(9)]), 1);
});
