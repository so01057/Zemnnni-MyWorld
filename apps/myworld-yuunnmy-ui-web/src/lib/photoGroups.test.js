import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  KIND_OPTIONS, analysisStatus, analysisStatusText, mergeAnalysis, ownerEdited, photoGroups, photoKindBody, photoUseBody, resolvePhoto, scoreStars,
} from './photoGroups.js';

const menus = [{ name: '지어낸 국수', price: null }, { name: '지어낸 만두', price: '5,000원' }];
const at = '2026-12-21T10:00:00+09:00';
const photo = (id, analysis, extra = {}) => ({ photoId: id, fileName: `${id}.jpg`, menu: null, kind: null, use: null, analysis, analysisAt: analysis ? at : null, ...extra });
const a = (kind, more = {}) => ({ kind, menu: null, confidence: 0.9, score: 4, note: '지어낸 설명', ...more });

test('resolvePhoto: 분석만 있으면 분석 값, 메뉴는 음식이고 확신 0.5 이상일 때만', () => {
  assert.deepEqual(resolvePhoto(photo('p1', a('food', { menu: '지어낸 국수' }))), { kind: 'food', kindBy: 'analysis', menu: '지어낸 국수', menuBy: 'analysis', score: 4 });
  assert.equal(resolvePhoto(photo('p1', a('food', { menu: '지어낸 국수', confidence: 0.4 }))).menu, null);
  assert.equal(resolvePhoto(photo('p1', a('interior', { menu: '지어낸 국수' }))).menu, null);
  assert.deepEqual(resolvePhoto(photo('p1', null)), { kind: null, kindBy: '', menu: null, menuBy: '', score: null });
});

test('resolvePhoto: 사람 값이 이긴다', () => {
  /* 사람이 정한 종류가 분석보다 먼저 */
  assert.deepEqual(resolvePhoto(photo('p1', a('food'), { kind: 'exterior' })), { kind: 'exterior', kindBy: 'owner', menu: null, menuBy: '', score: 4 });
  /* 메뉴를 지정하면 음식, 메뉴는 사람 것 */
  assert.deepEqual(resolvePhoto(photo('p1', a('interior', { menu: '지어낸 만두' }), { menu: '지어낸 국수' })),
    { kind: 'food', kindBy: 'owner', menu: '지어낸 국수', menuBy: 'owner', score: 4 });
  /* 메뉴 아님이면 분석이 음식이어도 기타, 메뉴 없음 */
  assert.deepEqual(resolvePhoto(photo('p1', a('food', { menu: '지어낸 국수' }), { menu: '__none__' })),
    { kind: 'other', kindBy: 'owner', menu: null, menuBy: 'owner', score: 4 });
  /* 분석이 없어도 사람 메뉴는 음식 */
  assert.equal(resolvePhoto(photo('p1', null, { menu: '지어낸 만두' })).kind, 'food');
  assert.equal(ownerEdited(resolvePhoto(photo('p1', a('food'), { kind: 'other' }))), true);
  assert.equal(ownerEdited(resolvePhoto(photo('p1', a('food')))), false);
});

test('photoGroups: 외관 → 내부 → 메뉴판 → 밑반찬 → 메뉴별 음식(시킨 순서) → 메뉴 모름 → 기타 → 분석 전', () => {
  const photos = [
    photo('p1', a('other')),
    photo('p2', a('food', { menu: '지어낸 만두' })),
    photo('p3', null),
    photo('p4', a('food', { menu: '지어낸 국수' })),
    photo('p5', a('menuboard')),
    photo('p6', a('food')),
    photo('p7', a('exterior')),
    photo('p8', a('interior')),
    photo('p9', a('food', { menu: '지어낸 국수' })),
    photo('p10', a('side')),
  ];
  const groups = photoGroups(photos, menus);
  assert.deepEqual(groups.map((g) => g.label), ['외관', '내부', '메뉴판', '밑반찬', '음식 · 지어낸 국수', '음식 · 지어낸 만두', '음식 · 메뉴 모름', '기타', '분석 전']);
  assert.deepEqual(groups[4].items.map((i) => i.index), [3, 8]);
});

test('photoGroups: 사람이 고친 값으로 묶는다', () => {
  const photos = [photo('p1', a('food', { menu: '지어낸 국수' }), { menu: '__none__' }), photo('p2', a('interior'), { kind: 'exterior' })];
  assert.deepEqual(photoGroups(photos, menus).map((g) => [g.label, g.items.map((i) => i.photo.photoId)]), [['외관', ['p2']], ['기타', ['p1']]]);
});

test('analysisStatus: 분석 전·분석 중·완료·일부·실패', () => {
  const two = [photo('p1', a('food')), photo('p2', null)];
  assert.equal(analysisStatus([]).state, 'none');
  assert.equal(analysisStatus([photo('p1', null)]).state, 'none');
  assert.equal(analysisStatus(two).state, 'partial');
  assert.equal(analysisStatus(two, { started: true }).state, 'running');
  assert.equal(analysisStatus(two, { started: true, stalled: true }).state, 'partial');
  assert.equal(analysisStatus([photo('p1', null)], { started: true, stalled: true }).state, 'failed');
  assert.equal(analysisStatus([photo('p1', a('food'))], { started: true }).state, 'done');
  assert.match(analysisStatusText(analysisStatus(two, { started: true })), /분석 중 1\/2장/);
  assert.match(analysisStatusText(analysisStatus(two)), /1장은 분석하지 못했어요/);
});

test('mergeAnalysis: 분석 칸만 옮기고 사람이 고친 칸은 그대로', () => {
  const current = [photo('p1', null, { caption: '지금 캡션', menu: '지어낸 국수' }), photo('p2', null)];
  const fresh = [photo('p1', a('food'), { caption: '옛 캡션', menu: null }), photo('p3', a('food'))];
  const merged = mergeAnalysis(current, fresh);
  assert.equal(merged.length, 2);
  assert.equal(merged[0].caption, '지금 캡션');
  assert.equal(merged[0].menu, '지어낸 국수');
  assert.equal(merged[0].analysis.kind, 'food');
  assert.equal(merged[1].analysis, null);
});

test('scoreStars와 PATCH 본문', () => {
  assert.deepEqual(scoreStars(3), { stars: '★★★☆☆', label: '점수 3/5' });
  assert.equal(scoreStars(null), null);
  assert.equal(scoreStars(9).stars, '★★★★★');
  assert.deepEqual(photoKindBody('food'), { kind: 'food' });
  assert.deepEqual(photoKindBody(''), { kind: null });
  assert.deepEqual(photoUseBody('OUT'), { use: 'OUT' });
  assert.deepEqual(photoUseBody(''), { use: null });
});

test('메뉴가 없는 vlog: 묶음 이름과 상태 줄이 메뉴를 말하지 않는다', () => {
  const food = [{ photoId: 'p', analysis: { kind: 'food', score: 3 } }];
  assert.deepEqual(photoGroups(food, [], { showMenus: false }).map((g) => g.label), ['음식']);
  for (const state of ['none', 'done', 'partial']) assert.doesNotMatch(String(analysisStatusText({ state, done: 1, total: 2 }, { showMenus: false }) ?? ''), /메뉴/);
});

test('밑반찬: 종류 고르기에 있고, 음식으로 읽힌 사진을 바꾸면 메뉴 음식 묶음에서 옮겨 간다', () => {
  assert.deepEqual(KIND_OPTIONS.map((o) => o.label), ['AI가 판단', '외관', '내부', '메뉴판', '밑반찬', '음식', '기타']);
  assert.deepEqual(photoKindBody('side'), { kind: 'side' });
  const changed = photo('p1', a('food', { menu: '지어낸 국수' }), { kind: 'side' });
  assert.deepEqual(resolvePhoto(changed), { kind: 'side', kindBy: 'owner', menu: null, menuBy: '', score: 4 });
  assert.deepEqual(photoGroups([changed], menus).map((g) => g.label), ['밑반찬']);
});

test('모르는 종류는 분석 값이든 사람 값이든 "기타"로 묶는다', () => {
  const photos = [photo('p1', a('지어낸종류')), photo('p2', a('food'), { kind: 'constructor' }), photo('p3', a(''))];
  assert.deepEqual(photoGroups(photos, menus).map((g) => [g.label, g.items.map((i) => i.photo.photoId)]), [['기타', ['p1', 'p2']], ['분석 전', ['p3']]]);
  assert.equal(resolvePhoto(photos[0]).kindBy, 'analysis');
  assert.equal(resolvePhoto(photos[1]).kindBy, 'owner');
});
