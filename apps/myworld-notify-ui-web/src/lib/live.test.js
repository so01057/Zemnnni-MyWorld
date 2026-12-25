import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applyNotification, applyUnread, batchAnnouncement, olderAnnouncement, parseStreamEvent } from './live.js';

const FAKE = (n, extra = {}) => ({ id: `01FAKE${n}`, service: 'plan', title: `지어낸 알림 ${n}`, body: '', path: '', level: 'info', occurredAt: '2026-12-23T01:00:00Z', ...extra });
const event = (name, body) => ({ event: name, id: '', data: typeof body === 'string' ? body : JSON.stringify(body) });

test('parseStreamEvent: notification은 안 읽은 알림으로 만든다', () => {
  const message = parseStreamEvent(event('notification', FAKE(1, { path: '/x', level: 'important' })));
  assert.equal(message.type, 'notification');
  assert.deepEqual(message.item, { ...FAKE(1, { path: '/x', level: 'important' }), readYn: 'N', readAt: null });
});

test('parseStreamEvent: 빠진 글자 칸은 빈 문자열, 모양이 틀리면 버린다', () => {
  const lean = parseStreamEvent(event('notification', { id: '01FAKE1', service: 'plan' })).item;
  assert.deepEqual([lean.title, lean.body, lean.path, lean.level], ['', '', '', 'info']);
  assert.equal(parseStreamEvent(event('notification', { service: 'plan' })), null);
  assert.equal(parseStreamEvent(event('notification', '{깨진')), null);
  assert.equal(parseStreamEvent(event('notification', 'null')), null);
});

test('parseStreamEvent: unread, reset, 모르는 이벤트', () => {
  assert.deepEqual(parseStreamEvent(event('unread', { unreadCount: 3, rooms: [{ service: 'plan', unreadCount: 3 }, { service: '', unreadCount: 1 }] })),
    { type: 'unread', unread: { unreadCount: 3, rooms: [{ service: 'plan', unreadCount: 3 }] } });
  assert.equal(parseStreamEvent(event('unread', { unreadCount: -1, rooms: [] })), null);
  assert.equal(parseStreamEvent(event('unread', { unreadCount: 1 })), null);
  assert.deepEqual(parseStreamEvent(event('reset', '{}')), { type: 'reset' });
  assert.equal(parseStreamEvent(event('chat', {})), null);
});

const ROOMS = {
  unreadCount: 2,
  rooms: [
    { service: 'invest', unreadCount: 2, last: { id: '01FAKE5', title: '투자 알림', occurredAt: '2026-12-22T01:00:00Z' } },
    { service: 'plan', unreadCount: 0, last: { id: '01FAKE3', title: '옛 일정 알림', occurredAt: '2026-12-21T01:00:00Z' } },
  ],
};

test('applyNotification: 그 방의 마지막 알림을 바꾸고 맨 위로 올린다. 안 읽은 수는 그대로다', () => {
  const next = applyNotification(ROOMS, FAKE(7));
  assert.deepEqual(next.rooms.map((r) => r.service), ['plan', 'invest']);
  assert.deepEqual(next.rooms[0], { service: 'plan', unreadCount: 0, last: { id: '01FAKE7', title: '지어낸 알림 7', occurredAt: '2026-12-23T01:00:00Z' } });
  assert.equal(next.unreadCount, 2);
});

test('applyNotification: 없는 방은 만든다', () => {
  const next = applyNotification(ROOMS, FAKE(9, { service: 'blog' }));
  assert.deepEqual(next.rooms.map((r) => [r.service, r.unreadCount]), [['blog', 0], ['invest', 2], ['plan', 0]]);
});

test('applyNotification: 같은 알림이 두 번 오거나 더 옛 알림이 오면 그대로다', () => {
  const once = applyNotification(ROOMS, FAKE(7));
  assert.equal(applyNotification(once, FAKE(7)), once);
  assert.equal(applyNotification(once, FAKE(4)), once);
  assert.equal(applyNotification(null, FAKE(7)), null);
});

test('applyUnread: 전체와 방별 안 읽은 수를 바꾼다', () => {
  const { data, stale } = applyUnread(ROOMS, { unreadCount: 4, rooms: [{ service: 'invest', unreadCount: 3 }, { service: 'plan', unreadCount: 1 }] });
  assert.equal(stale, false);
  assert.equal(data.unreadCount, 4);
  assert.deepEqual(data.rooms.map((r) => [r.service, r.unreadCount]), [['invest', 3], ['plan', 1]]);
  assert.equal(data.rooms[0].last, ROOMS.rooms[0].last);
});

test('applyUnread: 이벤트에 없는 방은 빼고, 목록에 없는 방이 있으면 stale이다', () => {
  const gone = applyUnread(ROOMS, { unreadCount: 2, rooms: [{ service: 'invest', unreadCount: 2 }] });
  assert.deepEqual([gone.data.rooms.map((r) => r.service), gone.stale], [['invest'], false]);
  const unknown = applyUnread(ROOMS, { unreadCount: 3, rooms: [{ service: 'blog', unreadCount: 1 }, { service: 'invest', unreadCount: 2 }, { service: 'plan', unreadCount: 0 }] });
  assert.equal(unknown.stale, true);
  assert.deepEqual(applyUnread(null, { unreadCount: 1, rooms: [] }), { data: null, stale: false });
});

test('applyNotification 다음 applyUnread: 새 방의 알림이 와도 다시 읽지 않는다', () => {
  const withRoom = applyNotification(ROOMS, FAKE(9, { service: 'blog' }));
  const { data, stale } = applyUnread(withRoom, { unreadCount: 3, rooms: [{ service: 'blog', unreadCount: 1 }, { service: 'invest', unreadCount: 2 }, { service: 'plan', unreadCount: 0 }] });
  assert.equal(stale, false);
  assert.deepEqual(data.rooms.map((r) => [r.service, r.unreadCount]), [['blog', 1], ['invest', 2], ['plan', 0]]);
});

test('batchAnnouncement: 하나면 방 이름과 제목', () => {
  assert.equal(batchAnnouncement([FAKE(1)]), '일정 새 알림: 지어낸 알림 1');
  assert.equal(batchAnnouncement([]), '');
});

test('batchAnnouncement: 여럿이면 제목을 읽지 않고 개수만 한 문장으로', () => {
  const text = batchAnnouncement([FAKE(1), FAKE(2), FAKE(3, { service: 'invest' }), FAKE(4, { service: 'mystery' })]);
  assert.equal(text, '새 알림 4개가 왔어요. 일정 2개, 투자 1개, mystery 1개');
  assert.ok(!text.includes('지어낸 알림'));
});

test('batchAnnouncement: 같은 id는 한 번만 센다', () => {
  assert.equal(batchAnnouncement([FAKE(1), FAKE(1)]), '일정 새 알림: 지어낸 알림 1');
});

test('olderAnnouncement', () => {
  assert.equal(olderAnnouncement(30, true), '이전 알림 30개를 불러왔어요.');
  assert.equal(olderAnnouncement(4, false), '이전 알림 4개를 불러왔어요. 가장 오래된 알림까지 봤어요.');
  assert.equal(olderAnnouncement(0, false), '더 불러온 알림이 없어요. 가장 오래된 알림까지 봤어요.');
});
