import { test } from 'node:test';
import assert from 'node:assert/strict';
import { formatWon, photoPlanSummary, photoPlanView, shapeLabel, slotLabel, pickedUse } from './photoPlan.js';

const photos = [
  { photoId: 'p1', fileName: '01_out.jpg', analysis: { kind: 'exterior', score: 4 } },
  { photoId: 'p2', fileName: '02_board.jpg', analysis: { kind: 'menuboard', score: 4, menuRead: true, menuUnreadable: 2 } },
  { photoId: 'p3', fileName: '03_board.jpg', analysis: { kind: 'menuboard', score: 3, menuRead: true, menuUnreadable: 1 } },
  { photoId: 'p4', fileName: '04_food.jpg', use: 'OUT', analysis: { kind: 'food', score: 2 } },
];

const report = {
  plan: {
    slots: [
      { kind: '외관', shape: 'image', files: ['01_out.jpg'] },
      { kind: '메뉴판', shape: 'imageStrip', files: ['02_board.jpg', '03_board.jpg'] },
      { kind: '음식', menu: '모름', shape: 'imageGroup', files: ['05_gone.jpg'] },
    ],
    unused: [{ file: '04_food.jpg', kind: '음식', menu: '모름', score: 2, reason: '사람이 뺌' }],
    menuBoard: [{ name: '지어낸 국수', price: 9000 }, { name: '지어낸 시가 메뉴' }],
    menuBoardNote: '',
    fixes: ['[1번째 초안] 지어낸 바로잡기'],
  },
};

test('칸 이름·모양·원', () => {
  assert.equal(slotLabel({ kind: '음식', menu: '지어낸 국수' }), '음식 · 지어낸 국수');
  assert.equal(slotLabel({ kind: '음식', menu: '모름' }), '음식 · 메뉴 모름');
  assert.equal(slotLabel({ kind: '외관' }), '외관');
  assert.equal(slotLabel({ kind: '밑반찬' }), '밑반찬');
  assert.equal(shapeLabel({ shape: 'image', files: ['a'] }), '낱장');
  assert.equal(shapeLabel({ shape: 'imageGroup', files: ['a', 'b'] }), '콜라주 2장');
  assert.equal(shapeLabel({ shape: 'imageStrip', files: ['a', 'b', 'c', 'd'] }), '슬라이드 4장');
  assert.equal(formatWon(12000), '12,000원');
  assert.equal(formatWon(null), '');
});

test('photoPlanView: 칸별 사진, 메뉴판 목록과 못 읽은 메뉴, 안 넣은 사진', () => {
  const v = photoPlanView(report, photos);
  assert.equal(v.slots.length, 3);
  assert.equal(v.slots[0].files[0].photo.photoId, 'p1');
  assert.equal(v.slots[2].files[0].photo, null);
  assert.equal(v.slots[0].menuBoard, null);
  assert.deepEqual(v.slots[1].menuBoard, { lines: ['지어낸 국수 9,000원', '지어낸 시가 메뉴'], unreadable: 3, note: '' });
  assert.equal(v.unused[0].photo.photoId, 'p4');
  assert.equal(v.unused[0].menu, '');
  assert.equal(v.unused[0].stars.label, '점수 2/5');
  assert.deepEqual(v.fixes, ['[1번째 초안] 지어낸 바로잡기']);
  assert.equal(photoPlanSummary(v), '사진 배치 · 칸 3개 · 사진 4장 · 안 넣은 사진 1장');
});

test('photoPlanView: 계획이 없으면 이유만, 둘 다 없으면 null', () => {
  assert.equal(photoPlanView({}, photos), null);
  const v = photoPlanView({ planNote: '분석이 없는 사진(2장)이 있어 지어낸 이유' }, photos);
  assert.equal(v.slots.length, 0);
  assert.equal(photoPlanSummary(v), '사진 배치 · 계획 없음');
});

test('pickedUse', () => {
  assert.equal(pickedUse({ use: 'IN' }), 'IN');
  assert.equal(pickedUse({ use: null }), '');
});

test('vlog에는 메뉴판 사진 칸에 메뉴 줄이 없다', () => {
  assert.ok(photoPlanView(report, photos).slots[1].menuBoard);
  assert.ok(photoPlanView(report, photos, { vlog: true }).slots.every((slot) => slot.menuBoard === null));
});
