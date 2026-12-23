import { test } from 'node:test';
import assert from 'node:assert/strict';
import { documentTitle, parseRoute, roomLabel, roomPath, unreadAnnouncement } from './rooms.js';

test('roomLabel: 계약의 service는 한글 이름, 모르는 값은 그대로', () => {
  assert.deepEqual(['plan', 'invest', 'portfolio', 'blog', 'yuunnmy', 'system'].map(roomLabel), ['일정', '투자', '포트폴리오', '블로그', '노트', '시스템']);
  assert.equal(roomLabel('chat'), 'chat');
  assert.equal(roomLabel('constructor'), 'constructor');
  assert.equal(roomLabel(undefined), '');
});

test('parseRoute: / 와 /rooms/<service>', () => {
  assert.deepEqual(parseRoute('/'), { name: 'list' });
  assert.deepEqual(parseRoute('/rooms/plan'), { name: 'room', service: 'plan' });
  assert.deepEqual(parseRoute('/rooms/plan/'), { name: 'room', service: 'plan' });
  assert.deepEqual(parseRoute(roomPath('yuunnmy')), { name: 'room', service: 'yuunnmy' });
});

test('parseRoute: 모양이 다른 주소는 방 목록', () => {
  for (const p of ['/rooms', '/rooms/', '/rooms/Plan', '/rooms/a/b', '/rooms/%2e%2e', '/rooms/' + 'a'.repeat(21), '/x', '', undefined]) {
    assert.deepEqual(parseRoute(p), { name: 'list' }, String(p));
  }
});

test('documentTitle: 안 읽은 수가 있을 때만 앞에 붙인다', () => {
  assert.equal(documentTitle(3), '(3) 알림');
  assert.equal(documentTitle(0), '알림');
  assert.equal(documentTitle(undefined), '알림');
  assert.equal(documentTitle(-1), '알림');
});

test('unreadAnnouncement: 늘었을 때만 알린다', () => {
  assert.equal(unreadAnnouncement(1, 3), '새 알림이 왔어요. 안 읽은 알림 3개');
  assert.equal(unreadAnnouncement(3, 3), '');
  assert.equal(unreadAnnouncement(3, 1), '');
  assert.equal(unreadAnnouncement(null, 3), '');
});
