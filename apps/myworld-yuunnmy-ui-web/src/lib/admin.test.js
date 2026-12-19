import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  canApprove, collectRunText, conceptBody, conceptErrors, conceptForm, guideRunProgress, guideStatusLabel, movedConceptIds, sameConcept, splitConcepts,
} from './admin.js';

const form = { name: '지어낸 컨셉', description: '지어낸 설명', writerPrompt: '지어낸 작가 지시', editorPrompt: '' };

test('컨셉 폼 검사: 이름·설명·작가 프롬프트는 필수, 편집장 프롬프트는 비어도 된다', () => {
  assert.deepEqual(conceptErrors(form), {});
  assert.ok(conceptErrors({ ...form, name: ' ' }).name);
  assert.ok(conceptErrors({ ...form, name: 'a'.repeat(21) }).name);
  assert.ok(conceptErrors({ ...form, description: 'a'.repeat(101) }).description);
  assert.ok(conceptErrors({ ...form, writerPrompt: '' }).writerPrompt);
  assert.ok(conceptErrors({ ...form, editorPrompt: 'a'.repeat(4001) }).editorPrompt);
});

test('컨셉 본문은 앞뒤 공백을 떼고, 바뀐 게 없으면 같다', () => {
  assert.deepEqual(conceptBody({ ...form, name: ' 지어낸 컨셉 ' }), form);
  const c = { conceptId: 'c1', ...form };
  assert.equal(sameConcept(c, conceptForm(c)), true);
  assert.equal(sameConcept(c, { ...conceptForm(c), description: '바뀜' }), false);
});

test('쓰는 중은 순서대로, 보관은 따로', () => {
  const { active, archived } = splitConcepts([
    { conceptId: 'b', status: 'ACTIVE', sortOrder: 2 }, { conceptId: 'x', status: 'ARCHIVED', sortOrder: 1 }, { conceptId: 'a', status: 'ACTIVE', sortOrder: 1 },
  ]);
  assert.deepEqual(active.map((c) => c.conceptId), ['a', 'b']);
  assert.deepEqual(archived.map((c) => c.conceptId), ['x']);
  assert.deepEqual(movedConceptIds(active, 0, 1), ['b', 'a']);
  assert.equal(movedConceptIds(active, 0, -1), null);
  assert.deepEqual(splitConcepts(null), { active: [], archived: [] });
});

test('가이드 상태와 승인 버튼', () => {
  assert.equal(guideStatusLabel('APPROVED'), '쓰는 중');
  assert.equal(canApprove({ status: 'DRAFT' }), true);
  assert.equal(canApprove({ status: 'SUPERSEDED' }), true);
  assert.equal(canApprove({ status: 'APPROVED' }), false);
});

test('가이드 생성 진행', () => {
  assert.equal(guideRunProgress(null), null);
  assert.equal(guideRunProgress({ status: 'RUNNING', batchCount: 0, doneBatches: 0 }).text, '글을 고르는 중');
  const p = guideRunProgress({ status: 'RUNNING', batchCount: 4, doneBatches: 2 });
  assert.equal(p.text, '묶음 요약 2/4');
  assert.equal(p.percent, 40);
  assert.match(guideRunProgress({ status: 'RUNNING', batchCount: 4, doneBatches: 4 }).text, /합치는 중/);
  assert.match(guideRunProgress({ status: 'DONE', guideVersion: 3 }).text, /3번째/);
  assert.match(guideRunProgress({ status: 'FAILED', error: '지어낸 실패' }).text, /지어낸 실패/);
});

test('수집 결과 한 줄', () => {
  assert.equal(collectRunText(null), '아직 수집한 적이 없어요.');
  assert.match(collectRunText({ status: 'DONE', newCount: 3, skippedCount: 1, failedCount: 0 }), /^끝남 \(새 글 3/);
  assert.match(collectRunText({ status: 'FAILED', error: '지어낸 오류' }), /지어낸 오류/);
});
