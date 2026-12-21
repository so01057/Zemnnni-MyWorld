import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  SEEN_KEY, anyDrafting, draftBadge, finishedNow, formatDoneAt, isNewDraft, loadSeen, markSeen, parseSeen, rememberSeen, saveSeen, seedSeen,
} from './draftStatus.js';

const at = new Date(2026, 11, 21, 9, 5).toISOString();

test('목록 배지: 만드는 중 / 실패 / 초안 완료 · 시각, 확정 뒤나 초안 없으면 없음', () => {
  assert.deepEqual(draftBadge({ draftingYn: 'Y', latestDraftVersion: 1, status: 'DRAFTED' }), { kind: 'drafting', label: '만드는 중' });
  assert.deepEqual(draftBadge({ draftingYn: 'N', draftError: '지어낸 오류', status: 'UPLOADED' }), { kind: 'failed', label: '실패' });
  assert.deepEqual(draftBadge({ draftingYn: 'N', latestDraftVersion: 2, status: 'DRAFTED', modifiedAt: at }), { kind: 'done', label: '초안 완료 · 12월 21일 09:05' });
  assert.deepEqual(draftBadge({ draftingYn: 'N', latestDraftVersion: 2, status: 'DRAFTED', modifiedAt: 'x' }), { kind: 'done', label: '초안 완료' });
  assert.equal(draftBadge({ draftingYn: 'N', latestDraftVersion: 2, status: 'CONFIRMED' }), null);
  assert.equal(draftBadge({ draftingYn: 'N', latestDraftVersion: null, status: 'UPLOADED' }), null);
  assert.equal(formatDoneAt(null), '');
  assert.equal(anyDrafting([{ draftingYn: 'N' }, { draftingYn: 'Y' }]), true);
  assert.equal(anyDrafting(null), false);
});

test('"새" 표시: 처음엔 지금 초안을 본 것으로, 그 뒤 새 버전은 열어 볼 때까지 새', () => {
  const items = [{ reviewId: 'r1', latestDraftVersion: 1 }, { reviewId: 'r2', latestDraftVersion: null }];
  const seeded = seedSeen(parseSeen(null), items);
  assert.equal(seeded.init, true);
  assert.equal(isNewDraft(seeded, items[0]), false);
  assert.equal(seedSeen(seeded, [{ reviewId: 'r3', latestDraftVersion: 4 }]), seeded);
  const later = { reviewId: 'r2', latestDraftVersion: 1, draftingYn: 'N' };
  assert.equal(isNewDraft(seeded, later), true);
  assert.equal(isNewDraft(seeded, { ...later, draftingYn: 'Y' }), false);
  const opened = markSeen(seeded, 'r2', 1);
  assert.equal(isNewDraft(opened, later), false);
  assert.equal(markSeen(opened, 'r2', 1), opened);
  assert.deepEqual(parseSeen('{깨짐'), { init: false, seen: {} });
});

test('본 초안 저장: 저장소에 남기고 다시 읽는다', () => {
  const store = new Map();
  const storage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v) };
  saveSeen({ init: true, seen: { r1: 1 } }, storage);
  rememberSeen('r1', 3, storage);
  assert.deepEqual(loadSeen(storage), { init: true, seen: { r1: 3 } });
  assert.ok(store.has(SEEN_KEY));
  const broken = { getItem: () => { throw new Error('막힘'); }, setItem: () => { throw new Error('막힘'); } };
  saveSeen({ init: true, seen: { r9: 2 } }, broken);
  assert.deepEqual(loadSeen(broken), { init: true, seen: { r9: 2 } });
});

test('끝난 가게: 지난번 만드는 중이던 리뷰가 실패 없이 끝났을 때만', () => {
  const before = [{ reviewId: 'r1', storeName: '지어낸 국수집', draftingYn: 'Y' }, { reviewId: 'r2', storeName: '지어낸 만두집', draftingYn: 'Y' }];
  const after = [{ reviewId: 'r1', storeName: '지어낸 국수집', draftingYn: 'N' }, { reviewId: 'r2', storeName: '지어낸 만두집', draftingYn: 'N', draftError: '지어낸 오류' }];
  assert.deepEqual(finishedNow(before, after), ['지어낸 국수집']);
  assert.deepEqual(finishedNow(null, after), []);
});
