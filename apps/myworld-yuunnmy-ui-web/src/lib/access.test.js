import { test } from 'node:test';
import assert from 'node:assert/strict';
import { accessView, formatTime, isGatewayBlocked, historyLabel, isStale, listKey, noteError, noteLength, pastResultText, requestedAt, startListLoad, visibleItems } from './access.js';

test('신청 상태로 보일 화면을 고른다', () => {
  assert.equal(accessView({ status: 'NONE', member: false, request: null }), 'apply');
  assert.equal(accessView({ status: 'PENDING', member: false }), 'pending');
  assert.equal(accessView({ status: 'REJECTED', member: false }), 'reapply');
  assert.equal(accessView({ status: 'REVOKED', member: false }), 'reapply');
  assert.equal(accessView({ status: 'APPROVED', member: false }), 'join');
  assert.equal(accessView({ status: 'APPROVED', member: true }), 'member');
  /* 이 PR 전에 가입한 정회원은 신청 행이 없다 */
  assert.equal(accessView({ status: 'NONE', member: true }), 'member');
  assert.equal(accessView(null), 'apply');
  assert.equal(accessView({ status: 'SOMETHING_NEW', member: false }), 'apply');
});

test('note는 앞뒤 공백을 뗀 1~100자 한 줄', () => {
  assert.match(noteError(''), /한 줄로 적어/);
  assert.match(noteError('   '), /한 줄로 적어/);
  assert.equal(noteError('  친구 소개로 왔어요  '), null);
  assert.equal(noteError('가'.repeat(100)), null);
  assert.match(noteError('가'.repeat(101)), /100자/);
  assert.match(noteError('첫 줄\n둘째 줄'), /한 줄로/);
  assert.match(noteError('탭\t있음'), /한 줄로/);
  assert.match(noteError('줄 구분자\u2028있음'), /한 줄로/);
  /* HTML은 막지 않는다. 화면은 텍스트로만 넣는다 */
  assert.equal(noteError('<b>굵게</b>'), null);
});

test('글자 수는 서버처럼 코드 포인트로 센다', () => {
  assert.equal(noteLength('😀'.repeat(100)), 100);
  assert.equal(noteError('😀'.repeat(100)), null);
  assert.equal(noteLength('  ab  '), 2);
  assert.equal(noteLength(undefined), 0);
});

test('서버 시각을 KST 벽시계 그대로 보인다', () => {
  assert.equal(formatTime('2026-12-17T09:05:33+09:00'), '2026-12-17 09:05');
  assert.equal(formatTime('2026-12-17T23:59:00.123456+09:00'), '2026-12-17 23:59');
  assert.equal(formatTime(null), '');
  assert.equal(formatTime('아님'), '');
  assert.equal(requestedAt({ createdAt: '2026-12-01T10:00:00+09:00', modifiedAt: '2026-12-02T11:00:00+09:00' }), '2026-12-02 11:00');
  assert.equal(requestedAt({ createdAt: '2026-12-01T10:00:00+09:00' }), '2026-12-01 10:00');
});

test('거절·취소 뒤 지난 결과 한 줄', () => {
  assert.equal(pastResultText({ status: 'REJECTED', request: { decidedAt: '2026-12-03T08:00:00+09:00' } }), '지난 신청이 거절됐어요(2026-12-03 08:00). 다시 신청할 수 있어요.');
  assert.equal(pastResultText({ status: 'REVOKED', request: { decidedAt: null } }), '사용 권한이 취소됐어요. 다시 신청할 수 있어요.');
  assert.equal(pastResultText({ status: 'PENDING' }), '');
});

test('그사이 상태가 바뀐 오류만 다시 읽기로 다룬다', () => {
  assert.equal(isStale({ code: 'ACCESS005' }), true);
  assert.equal(isStale({ code: 'ACCESS004' }), true);
  assert.equal(isStale({ code: 'ACCESS007' }), true);
  assert.equal(isStale({ code: 'COMMON403' }), false);
  assert.equal(isStale(undefined), false);
  assert.equal(historyLabel('REJECTED'), '거절');
});

test('관리자 목록은 구역이 바뀌면 비우고 같은 구역을 다시 읽을 때만 남긴다', () => {
  assert.equal(listKey('pending', 'APPROVED'), 'pending');
  assert.equal(listKey('members', 'REJECTED'), 'members');
  assert.equal(listKey('history', 'REJECTED'), 'history:REJECTED');

  const pending = { key: 'pending', items: [{ requestId: 'r1' }, { requestId: 'r2' }], error: null, loading: false };
  assert.deepEqual(startListLoad(pending, 'pending'), { key: 'pending', items: pending.items, error: null, loading: true });
  assert.deepEqual(startListLoad(pending, 'members'), { key: 'members', items: null, error: null, loading: true });
  const approved = { key: 'history:APPROVED', items: [{ requestId: 'r3' }], error: null, loading: false };
  assert.equal(startListLoad(approved, 'history:REJECTED').items, null);
  assert.equal(startListLoad(undefined, 'pending').items, null);

  assert.equal(visibleItems(pending, 'pending'), pending.items);
  assert.equal(visibleItems(pending, 'members'), null);
  assert.equal(visibleItems(approved, 'history:REVOKED'), null);
});

test('게이트웨이가 막은 사용자(403 COMMON403, 404)만 없는 페이지로 보낸다', () => {
  assert.equal(isGatewayBlocked({ status: 403, code: 'COMMON403' }), true);
  assert.equal(isGatewayBlocked({ status: 404, code: 'COMMON404' }), true);
  /* 게이트웨이 COMMON404 ProblemDetail만 막힘이다. 코드가 없거나 다른 404는 오류 + 다시 시도 */
  assert.equal(isGatewayBlocked({ status: 404, code: null }), false);
  assert.equal(isGatewayBlocked({ status: 404, code: 'REVIEW009' }), false);
  /* 서비스 쪽 403은 정회원이 아니라는 뜻이다. 신청 흐름·오류 화면으로 */
  assert.equal(isGatewayBlocked({ status: 403, code: 'ACCESS003' }), false);
  assert.equal(isGatewayBlocked({ status: 403, code: 'COMMON109' }), false);
  assert.equal(isGatewayBlocked({ status: 403, code: null }), false);
  assert.equal(isGatewayBlocked({ status: 500, code: 'COMMON500' }), false);
  assert.equal(isGatewayBlocked({ status: 0 }), false);
  assert.equal(isGatewayBlocked(undefined), false);
});
