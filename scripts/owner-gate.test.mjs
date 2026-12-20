/*
 * owner-gate.mjs 판정 시험. 네트워크 없이 돈다.
 *   node --test scripts/owner-gate.test.mjs
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { securityOk, sensitive } from './owner-gate.mjs';

const HEAD = 'a'.repeat(40);
const NEW_HEAD = 'b'.repeat(40);
const writers = new Set(['owner-bot']);
const isWriter = (login) => writers.has(login);
const passComment = (sha, author = 'owner-bot') => ({ author, body: `보안 점검 통과\n\n점검한 커밋: ${sha}\n- 비밀값·실데이터: 없음` });
const labeledBy = (actor) => [{ event: 'labeled', label: 'security-ok', actor }];

function gate(files, input) {
  const hits = sensitive(files);
  if (!hits.length) return 'pass';
  return securityOk({ labels: [], labelEvents: [], comments: [], headSha: HEAD, isWriter, ...input }).ok ? 'pass' : 'owner';
}

test('일반 PR은 라벨 없이 통과', () => {
  assert.equal(gate(['apps/myworld-plan/src/App.jsx'], {}), 'pass');
});

test('sensitive PR에 라벨이 없으면 소유자 확인', () => {
  assert.equal(gate(['.github/workflows/verify.yml'], {}), 'owner');
});

test('sensitive PR에 write 권한자가 security-ok와 지금 head의 통과 코멘트를 남기면 통과', () => {
  const r = securityOk({ labels: ['security-ok', 'automerge'], labelEvents: labeledBy('owner-bot'), comments: [passComment(HEAD)], headSha: HEAD, isWriter });
  assert.equal(r.ok, true);
  assert.equal(gate(['k8s/a.yaml'], { labels: ['security-ok'], labelEvents: labeledBy('owner-bot'), comments: [passComment(HEAD)] }), 'pass');
});

test('security-ok를 권한 없는 사람이 붙였으면 무시', () => {
  const r = securityOk({ labels: ['security-ok'], labelEvents: labeledBy('outsider'), comments: [passComment(HEAD)], headSha: HEAD, isWriter });
  assert.equal(r.ok, false);
  assert.match(r.reason, /write 권한자가 아니다/);
});

test('마지막으로 붙인 사람을 본다: 권한자가 붙였다 뗀 뒤 외부 사람이 다시 붙이면 무시', () => {
  const events = [...labeledBy('owner-bot'), { event: 'unlabeled', label: 'security-ok', actor: 'owner-bot' }, ...labeledBy('outsider')];
  assert.equal(securityOk({ labels: ['security-ok'], labelEvents: events, comments: [passComment(HEAD)], headSha: HEAD, isWriter }).ok, false);
});

test('통과 코멘트를 권한 없는 사람이 남겼으면 무시', () => {
  const r = securityOk({ labels: ['security-ok'], labelEvents: labeledBy('owner-bot'), comments: [passComment(HEAD, 'outsider')], headSha: HEAD, isWriter });
  assert.equal(r.ok, false);
});

test('security-ok 뒤 새 push: synchronize 실행은 통과가 아니다', () => {
  const r = securityOk({ labels: ['security-ok'], labelEvents: labeledBy('owner-bot'), comments: [passComment(HEAD)], headSha: NEW_HEAD, isWriter, action: 'synchronize' });
  assert.equal(r.ok, false);
});

test('security-ok 뒤 새 push: 라벨이 남아도 통과 코멘트가 옛 커밋이면 통과가 아니다', () => {
  const r = securityOk({ labels: ['security-ok', 'automerge'], labelEvents: labeledBy('owner-bot'), comments: [passComment(HEAD)], headSha: NEW_HEAD, isWriter, action: 'labeled' });
  assert.equal(r.ok, false);
  assert.match(r.reason, /head/);
});

test('통과 코멘트만 있고 라벨이 없으면 통과가 아니다', () => {
  assert.equal(securityOk({ labels: [], labelEvents: [], comments: [passComment(HEAD)], headSha: HEAD, isWriter }).ok, false);
});
