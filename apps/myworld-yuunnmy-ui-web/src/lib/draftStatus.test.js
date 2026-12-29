import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  RECENT_DONE_MS, SEEN_KEY, anyDrafting, draftBadge, finishedNow, formatDoneAt, isNewDraft, loadSeen, markSeen, parseSeen, rememberSeen, saveSeen, seedSeen,
} from './draftStatus.js';
import { clearUserStorage } from '@myworld/ui-common/userStorage';

const at = new Date(2026, 11, 21, 9, 5).toISOString();

test('목록 배지: 만드는 중 / 실패 / 초안 완료 · 시각, 확정 뒤나 초안 없으면 없음', () => {
  assert.deepEqual(draftBadge({ draftingYn: 'Y', latestDraftVersion: 1, status: 'DRAFTED' }), { kind: 'drafting', label: '만드는 중' });
  assert.deepEqual(draftBadge({ draftingYn: 'N', draftError: '지어낸 오류', status: 'UPLOADED' }), { kind: 'failed', label: '실패' });
  assert.deepEqual(draftBadge({ draftingYn: 'N', latestDraftVersion: 2, status: 'DRAFTED', latestDraftAt: at }), { kind: 'done', label: '초안 완료 · 12월 21일 09:05' });
  assert.deepEqual(draftBadge({ draftingYn: 'N', latestDraftVersion: 2, status: 'DRAFTED', latestDraftAt: 'x' }), { kind: 'done', label: '초안 완료' });
  assert.equal(draftBadge({ draftingYn: 'N', latestDraftVersion: 2, status: 'CONFIRMED' }), null);
  assert.equal(draftBadge({ draftingYn: 'N', latestDraftVersion: null, status: 'UPLOADED' }), null);
  assert.equal(draftBadge({ draftingYn: 'N', latestDraftVersion: 2, latestDraftAt: null, status: 'DRAFTED', modifiedAt: at }), null);
  assert.equal(formatDoneAt(null), '');
  assert.equal(anyDrafting([{ draftingYn: 'N' }, { draftingYn: 'Y' }]), true);
  assert.equal(anyDrafting(null), false);
});

test('"새" 표시: 처음엔 지금 초안을 본 것으로, 그 뒤 새 버전은 열어 볼 때까지 새', () => {
  const items = [{ reviewId: 'r1', latestDraftVersion: 1, latestDraftAt: at }, { reviewId: 'r2', latestDraftVersion: null }];
  const seeded = seedSeen(parseSeen(null), items);
  assert.equal(seeded.init, true);
  assert.equal(isNewDraft(seeded, items[0]), false);
  assert.equal(seedSeen(seeded, [{ reviewId: 'r3', latestDraftVersion: 4 }]), seeded);
  const later = { reviewId: 'r2', latestDraftVersion: 1, latestDraftAt: at, draftingYn: 'N' };
  assert.equal(isNewDraft(seeded, later), true);
  assert.equal(isNewDraft(seeded, { ...later, draftingYn: 'Y' }), false);
  assert.equal(isNewDraft(seeded, { ...later, latestDraftAt: null }), false);
  const opened = markSeen(seeded, 'r2', 1);
  assert.equal(isNewDraft(opened, later), false);
  assert.equal(markSeen(opened, 'r2', 1), opened);
  assert.deepEqual(parseSeen('{깨짐'), { init: false, seen: {} });
});

test('저장소를 지운 뒤에도 방금 끝난 초안은 "새"로 남는다(#254 검증 NOTES)', () => {
  const now = new Date(2026, 11, 21, 10, 0).getTime();
  const recent = { reviewId: 'r1', latestDraftVersion: 2, status: 'DRAFTED', draftingYn: 'N', latestDraftAt: new Date(now - 60_000).toISOString() };
  const old = { reviewId: 'r2', latestDraftVersion: 1, status: 'DRAFTED', draftingYn: 'N', latestDraftAt: new Date(now - RECENT_DONE_MS - 1).toISOString() };
  const seeded = seedSeen(parseSeen(null), [recent, old], now);
  assert.equal(isNewDraft(seeded, recent), true);
  assert.equal(isNewDraft(seeded, old), false);
});

test('완료 시각은 latestDraftAt: PATCH로 modifiedAt이 바뀌어도 그대로, 다시 쓰면 새 시각·새 표시', () => {
  const done = { reviewId: 'r1', latestDraftVersion: 1, latestDraftAt: at, status: 'DRAFTED', draftingYn: 'N', modifiedAt: at };
  const edited = { ...done, modifiedAt: new Date(2026, 11, 21, 11, 30).toISOString() };
  assert.equal(draftBadge(edited).label, '초안 완료 · 12월 21일 09:05');
  const rewritten = { ...edited, latestDraftVersion: 2, latestDraftAt: new Date(2026, 11, 21, 12, 0).toISOString() };
  assert.equal(draftBadge(rewritten).label, '초안 완료 · 12월 21일 12:00');
  const seen = markSeen(seedSeen(parseSeen(null), [done], new Date(2026, 11, 22).getTime()), 'r1', 1);
  assert.equal(isNewDraft(seen, edited), false);
  assert.equal(isNewDraft(seen, rewritten), true);
});

test('본 초안 저장: 저장소에 남기고 다시 읽는다', () => {
  const store = new Map();
  const storage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: (k) => store.delete(k) };
  const key = `${SEEN_KEY}:user-a`;
  saveSeen({ init: true, seen: { r1: 1 } }, key, storage);
  rememberSeen('r1', 3, key, storage);
  assert.deepEqual(loadSeen(key, storage), { init: true, seen: { r1: 3 } });
  assert.ok(store.has(key));
  assert.ok(!store.has(SEEN_KEY));
  const broken = { getItem: () => { throw new Error('막힘'); }, setItem: () => { throw new Error('막힘'); } };
  saveSeen({ init: true, seen: { r9: 2 } }, key, broken);
  assert.deepEqual(loadSeen(key, broken), { init: true, seen: { r9: 2 } });
});

test('본 초안 기록은 사용자마다 따로다: 옛 값은 처음 연 사람에게 한 번만 옮긴다', () => {
  const store = new Map([[SEEN_KEY, JSON.stringify({ init: true, seen: { r1: 2 } })]]);
  const storage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: (k) => store.delete(k) };
  const [a, b] = [`${SEEN_KEY}:migrate-a`, `${SEEN_KEY}:migrate-b`];
  assert.deepEqual(loadSeen(a, storage), { init: true, seen: { r1: 2 } });
  assert.ok(!store.has(SEEN_KEY));
  assert.deepEqual(loadSeen(b, storage), { init: false, seen: {} });
  rememberSeen('r2', 1, b, storage);
  assert.deepEqual(loadSeen(a, storage), { init: true, seen: { r1: 2 } });
  assert.deepEqual(loadSeen(b, storage), { init: false, seen: { r2: 1 } });
});

test('사용자를 모르면 본 초안을 읽지도 저장하지도 않는다', () => {
  const touched = [];
  const storage = { getItem: (k) => touched.push(k), setItem: (k) => touched.push(k), removeItem: (k) => touched.push(k) };
  saveSeen({ init: true, seen: { r1: 1 } }, null, storage);
  assert.deepEqual(loadSeen(null, storage), { init: false, seen: {} });
  assert.deepEqual(touched, []);
});

test('끝난 가게: 지난번 만드는 중이던 리뷰가 실패 없이 끝났을 때만', () => {
  const before = [{ reviewId: 'r1', storeName: '지어낸 국수집', draftingYn: 'Y' }, { reviewId: 'r2', storeName: '지어낸 만두집', draftingYn: 'Y' }];
  const after = [{ reviewId: 'r1', storeName: '지어낸 국수집', draftingYn: 'N' }, { reviewId: 'r2', storeName: '지어낸 만두집', draftingYn: 'N', draftError: '지어낸 오류' }];
  assert.deepEqual(finishedNow(before, after), ['지어낸 국수집']);
  assert.deepEqual(finishedNow(null, after), []);
});

test('탈퇴해 지운 사용자의 "본 초안"은 늦게 온 목록이 있어도 다시 쓰지 않는다', () => {
  const data = new Map([[SEEN_KEY, '{}']]);
  const storage = {
    getItem: (key) => data.get(key) ?? null,
    setItem: (key, value) => { data.set(key, value); },
    removeItem: (key) => { data.delete(key); },
  };
  const key = `${SEEN_KEY}:user-gone`;
  clearUserStorage('user-gone', {});
  loadSeen(key, storage);
  saveSeen({ made: 1 }, key, storage);
  assert.deepEqual([...data.keys()], [SEEN_KEY]);
});
