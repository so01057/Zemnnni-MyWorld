import test from 'node:test';
import assert from 'node:assert/strict';
import { initialFocusIndex, returnFocusTarget, trapTabIndex } from './modalFocus.js';

const button = { tagName: 'BUTTON' };
const text = { tagName: 'INPUT', type: 'text' };
const checkbox = { tagName: 'INPUT', type: 'checkbox' };
const select = { tagName: 'SELECT' };

test('처음 포커스는 첫 입력칸으로 간다', () => {
  assert.equal(initialFocusIndex([button, checkbox, text, select]), 2);
  assert.equal(initialFocusIndex([button, select]), 1);
});

test('입력칸이 없으면 첫 버튼, 아무것도 없으면 -1', () => {
  assert.equal(initialFocusIndex([checkbox, button]), 0);
  assert.equal(initialFocusIndex([]), -1);
});

test('마지막에서 Tab은 처음으로, 처음에서 Shift+Tab은 마지막으로 돈다', () => {
  assert.equal(trapTabIndex(3, 2, false), 0);
  assert.equal(trapTabIndex(3, 0, true), 2);
});

test('가운데에서는 브라우저 기본 이동에 맡긴다', () => {
  assert.equal(trapTabIndex(3, 1, false), -1);
  assert.equal(trapTabIndex(3, 1, true), -1);
  assert.equal(trapTabIndex(3, 0, false), -1);
});

test('포커스가 목록 밖이면 방향에 맞는 끝으로 보낸다', () => {
  assert.equal(trapTabIndex(3, -1, false), 0);
  assert.equal(trapTabIndex(3, -1, true), 2);
  assert.equal(trapTabIndex(0, -1, false), -1);
});

test('닫을 때 연 요소가 남아 있으면 그리로, 사라졌으면 메뉴 트리거로, 둘 다 없으면 null', () => {
  const opener = { isConnected: true };
  const gone = { isConnected: false };
  const trigger = { isConnected: true };
  assert.equal(returnFocusTarget(opener, trigger), opener);
  assert.equal(returnFocusTarget(gone, trigger), trigger);
  assert.equal(returnFocusTarget(gone, null), null);
  assert.equal(returnFocusTarget(gone, gone), null);
  assert.equal(returnFocusTarget(null, undefined), null);
});
