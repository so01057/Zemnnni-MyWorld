import { test } from 'node:test';
import assert from 'node:assert/strict';
import { scrollLeftToShow } from './segmentScroll.js';

const box = { left: 100, right: 300 };

test('고른 칸이 다 보이면 그대로 둔다', () => {
  assert.equal(scrollLeftToShow(0, box, { left: 104, right: 200 }), 0);
  assert.equal(scrollLeftToShow(30, box, { left: 150, right: 296 }), 30);
});

test('오른쪽으로 가려진 칸은 다 보이는 만큼 넘긴다', () => {
  assert.equal(scrollLeftToShow(0, box, { left: 250, right: 380 }), 84);
});

test('왼쪽으로 가려진 칸은 다 보이는 만큼 되돌린다', () => {
  assert.equal(scrollLeftToShow(120, box, { left: 40, right: 130 }), 56);
});

test('묶음보다 넓은 칸은 앞쪽 끝을 보인다', () => {
  assert.equal(scrollLeftToShow(0, box, { left: 180, right: 500 }), 76);
});
