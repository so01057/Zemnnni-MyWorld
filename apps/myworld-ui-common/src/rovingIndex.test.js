import { test } from 'node:test';
import assert from 'node:assert/strict';
import { focusLeft, rovingIndex } from './rovingIndex.js';

test('좌우 화살표로 한 칸씩 옮기고 끝에서 반대쪽으로 돈다', () => {
  assert.equal(rovingIndex('ArrowRight', 0, 3, 'horizontal'), 1);
  assert.equal(rovingIndex('ArrowRight', 2, 3, 'horizontal'), 0);
  assert.equal(rovingIndex('ArrowLeft', 0, 3, 'horizontal'), 2);
  assert.equal(rovingIndex('ArrowLeft', 2, 3, 'horizontal'), 1);
});

test('Home은 첫 칸, End는 마지막 칸', () => {
  assert.equal(rovingIndex('Home', 2, 4), 0);
  assert.equal(rovingIndex('End', 0, 4), 3);
});

test('방향에 맞지 않는 키와 그 밖의 키는 null', () => {
  assert.equal(rovingIndex('ArrowDown', 0, 3, 'horizontal'), null);
  assert.equal(rovingIndex('ArrowRight', 0, 3, 'vertical'), null);
  assert.equal(rovingIndex('Tab', 0, 3), null);
  assert.equal(rovingIndex('Enter', 0, 3), null);
});

test('both는 좌우와 위아래를 모두 받는다', () => {
  assert.equal(rovingIndex('ArrowDown', 0, 3, 'both'), 1);
  assert.equal(rovingIndex('ArrowUp', 0, 3, 'both'), 2);
  assert.equal(rovingIndex('ArrowRight', 1, 3, 'both'), 2);
});

test('고른 칸이 없으면(-1) 앞으로는 첫 칸, 뒤로는 마지막 칸', () => {
  assert.equal(rovingIndex('ArrowDown', -1, 5, 'vertical'), 0);
  assert.equal(rovingIndex('ArrowUp', -1, 5, 'vertical'), 4);
});

test('칸이 없으면 null', () => {
  assert.equal(rovingIndex('ArrowRight', 0, 0), null);
  assert.equal(rovingIndex('Home', 0, 0), null);
});

test('focusLeft는 다음 포커스가 묶음 밖일 때만 true', () => {
  const inside = {};
  const container = { contains: (node) => node === inside };
  assert.equal(focusLeft(container, inside), false);
  assert.equal(focusLeft(container, {}), true);
  assert.equal(focusLeft(container, null), false);
  assert.equal(focusLeft(null, {}), false);
});
