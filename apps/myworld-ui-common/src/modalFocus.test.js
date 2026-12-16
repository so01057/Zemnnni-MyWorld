import { test } from 'node:test';
import assert from 'node:assert/strict';
import { handleBackdropMouseDown, handleModalEscape, holdFocusOnDialog, inertSiblings, needsFocusAfterBusy, initialFocusIndex, returnFocusTarget, trapTabIndex } from './modalFocus.js';

const button = { tagName: 'BUTTON' };
const text = { tagName: 'INPUT', type: 'text' };
const password = { tagName: 'INPUT', type: 'password' };
const checkbox = { tagName: 'INPUT', type: 'checkbox' };

test('처음 포커스는 첫 입력칸으로 간다', () => {
  assert.equal(initialFocusIndex([button, checkbox, password, text]), 2);
  assert.equal(initialFocusIndex([text, button]), 0);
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

function fakeEl(attrs = {}) {
  const map = new Map(Object.entries(attrs));
  return {
    map,
    hasAttribute: (k) => map.has(k),
    getAttribute: (k) => (map.has(k) ? map.get(k) : null),
    setAttribute: (k, v) => map.set(k, v),
    removeAttribute: (k) => map.delete(k),
  };
}

test('대화상자를 뺀 형제에 inert와 aria-hidden을 붙이고 되돌린다', () => {
  const root = fakeEl({ id: 'root' });
  const portal = fakeEl();
  const restore = inertSiblings([root, portal], portal);
  assert.equal(root.getAttribute('inert'), '');
  assert.equal(root.getAttribute('aria-hidden'), 'true');
  assert.equal(portal.hasAttribute('inert'), false);
  restore();
  assert.deepEqual([...root.map.entries()], [['id', 'root']]);
});

test('원래 inert였던 요소는 건드리지 않고, 원래 aria-hidden 값은 되돌린다', () => {
  const already = fakeEl({ inert: '', 'aria-hidden': 'false' });
  const hiddenFalse = fakeEl({ 'aria-hidden': 'false' });
  const restore = inertSiblings([already, hiddenFalse], null);
  assert.equal(already.getAttribute('aria-hidden'), 'false');
  assert.equal(hiddenFalse.getAttribute('aria-hidden'), 'true');
  restore();
  assert.equal(already.hasAttribute('inert'), true);
  assert.equal(hiddenFalse.hasAttribute('inert'), false);
  assert.equal(hiddenFalse.getAttribute('aria-hidden'), 'false');
});

test('닫을 때 연 요소가 남아 있으면 그 요소로 돌아간다', () => {
  const opener = { isConnected: true };
  assert.equal(returnFocusTarget([opener, { isConnected: true }]), opener);
});

test('연 요소가 사라졌으면 남아 있는 가장 가까운 조상의 첫 포커스 대상으로 간다', () => {
  const moreButton = { name: '더보기' };
  const wrap = { isConnected: true, querySelector: () => moreButton };
  const dropdown = { isConnected: false, querySelector: () => null };
  assert.equal(returnFocusTarget([{ isConnected: false }, dropdown, wrap]), moreButton);
});

test('돌아갈 곳이 없으면 null', () => {
  assert.equal(returnFocusTarget([]), null);
  assert.equal(returnFocusTarget([{ isConnected: false }]), null);
  assert.equal(returnFocusTarget([null, { isConnected: true, querySelector: () => null }]), null);
});

function fakeKey(key, isComposing = false) {
  const e = { key, isComposing, stopped: false };
  e.stopPropagation = () => { e.stopped = true; };
  return e;
}

test('모달 Escape는 전파를 멈추고 맨 위 한 겹(모달)만 닫는다', () => {
  let closed = 0;
  let menuClosed = 0;
  const e = fakeKey('Escape');
  assert.equal(handleModalEscape(e, () => { closed += 1; }), true);
  if (!e.stopped) menuClosed += 1;
  assert.equal(closed, 1);
  assert.equal(menuClosed, 0);
});

test('한글 조합 중 Escape와 다른 키는 무시하고 전파도 막지 않는다', () => {
  let closed = 0;
  const composing = fakeKey('Escape', true);
  const tab = fakeKey('Tab');
  assert.equal(handleModalEscape(composing, () => { closed += 1; }), false);
  assert.equal(handleModalEscape(tab, () => { closed += 1; }), false);
  assert.equal(closed, 0);
  assert.equal(composing.stopped, false);
  assert.equal(tab.stopped, false);
});

test('처리 중(close 없음)이면 닫지 않지만 뒤 화면으로 Escape를 넘기지 않는다', () => {
  const e = fakeKey('Escape');
  assert.equal(handleModalEscape(e, null), true);
  assert.equal(e.stopped, true);
});

function fakeMouseDown(onBackdrop) {
  const backdrop = {};
  const e = { currentTarget: backdrop, target: onBackdrop ? backdrop : {}, prevented: false };
  e.preventDefault = () => { e.prevented = true; };
  return e;
}

test('바탕을 누르면 기본 동작(포커스가 body로 빠짐)을 막고 닫는다', () => {
  let closed = 0;
  const e = fakeMouseDown(true);
  assert.equal(handleBackdropMouseDown(e, () => { closed += 1; }), true);
  assert.equal(e.prevented, true);
  assert.equal(closed, 1);
});

test('카드 안의 누름은 막지 않고 닫지도 않는다', () => {
  let closed = 0;
  const e = fakeMouseDown(false);
  assert.equal(handleBackdropMouseDown(e, () => { closed += 1; }), false);
  assert.equal(e.prevented, false);
  assert.equal(closed, 0);
});

test('처리 중(close 없음)이면 바탕을 눌러도 닫지 않고 포커스만 지킨다', () => {
  const e = fakeMouseDown(true);
  assert.equal(handleBackdropMouseDown(e, null), true);
  assert.equal(e.prevented, true);
});

/* 대화상자와 그 안의 요소만 흉내 낸다. contains는 자기 자신도 true(DOM과 같다) */
function busyDom() {
  const doc = { body: { tagName: 'BODY' } };
  const dialog = { tagName: 'DIV', focus() { doc.activeElement = dialog; } };
  const button = { tagName: 'BUTTON', focus() { doc.activeElement = button; } };
  dialog.contains = (el) => el === dialog || el === button;
  doc.activeElement = button;
  return { doc, dialog, button };
}

test('처리 시작 직전 버튼에 있던 포커스를 대화상자 자체로 옮긴다', () => {
  const { doc, dialog } = busyDom();
  assert.equal(holdFocusOnDialog(dialog, doc.activeElement), true);
  assert.equal(doc.activeElement, dialog);
  assert.ok(dialog.contains(doc.activeElement));
});

test('이미 대화상자 자체에 있거나 대화상자가 없으면 옮기지 않는다', () => {
  const { doc, dialog } = busyDom();
  doc.activeElement = dialog;
  assert.equal(holdFocusOnDialog(dialog, dialog), false);
  assert.equal(holdFocusOnDialog(null, doc.activeElement), false);
});

test('처리가 끝나면 맡겨 둔 대화상자 자체나 body에 빠진 포커스는 다음 자리로 보낸다', () => {
  const { doc, dialog } = busyDom();
  assert.equal(needsFocusAfterBusy(dialog, dialog, true), true);
  assert.equal(needsFocusAfterBusy(dialog, doc.body, false), true);
});

test('처음 열려 대화상자 자체에 있거나 사용자가 안의 다른 요소로 옮겼으면 그대로 둔다', () => {
  const { dialog, button } = busyDom();
  assert.equal(needsFocusAfterBusy(dialog, dialog, false), false);
  assert.equal(needsFocusAfterBusy(dialog, button, true), false);
  assert.equal(needsFocusAfterBusy(null, button, true), false);
});
