import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createBackdropPress, handleModalEscape, holdFocusOnDialog, inertSiblings, needsFocusAfterBusy, initialFocusIndex, returnFocusTarget, trapTabIndex } from './modalFocus.js';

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
  e.stopImmediatePropagation = () => { e.stopped = true; };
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

test('겹친 창: 맨 위 창이 Escape를 먼저 받아 닫아도 아래 창 리스너는 부르지 않는다(등록 순서에 기대지 않음)', () => {
  const listeners = [];
  const layers = ['day', 'photo'];
  const closed = [];
  const isTop = (name) => layers[layers.length - 1] === name;
  for (const name of ['photo', 'day']) {
    listeners.push((e) => {
      if (!isTop(name)) return;
      handleModalEscape(e, () => { closed.push(name); layers.pop(); });
    });
  }
  const e = fakeKey('Escape');
  for (const listener of listeners) {
    if (e.stopped) break;
    listener(e);
  }
  assert.deepEqual(closed, ['photo']);
  assert.deepEqual(layers, ['day']);
});

/* 바탕(backdrop)과 카드(card) 중 어디서 누르고 뗐는지로 mousedown·mouseup·click을 흉내 낸다. click은 공통 조상에서 일어난다 */
function press(handlers, downOn, upOn, close) {
  const backdrop = { name: 'backdrop' };
  const card = { name: 'card' };
  const at = { backdrop, card };
  const down = { target: at[downOn], currentTarget: backdrop, prevented: false };
  down.preventDefault = () => { down.prevented = true; };
  handlers.onMouseDown(down);
  handlers.onMouseUp({ target: at[upOn], currentTarget: backdrop });
  const clickTarget = downOn === upOn ? at[downOn] : backdrop;
  return { closed: handlers.onClick({ target: clickTarget, currentTarget: backdrop }, close), prevented: down.prevented };
}

test('바탕에서 누르고 바탕에서 떼면 닫고, 누름의 기본 동작(포커스가 body로 빠짐)을 막는다', () => {
  let closed = 0;
  const result = press(createBackdropPress(), 'backdrop', 'backdrop', () => { closed += 1; });
  assert.deepEqual(result, { closed: true, prevented: true });
  assert.equal(closed, 1);
});

test('바탕에서 누르고 카드에서 떼면(click은 바탕에서 일어남) 닫지 않는다', () => {
  let closed = 0;
  const result = press(createBackdropPress(), 'backdrop', 'card', () => { closed += 1; });
  assert.equal(result.closed, false);
  assert.equal(closed, 0);
});

test('카드에서 누르고 바탕에서 떼면 닫지 않고, 카드 안 누름은 막지 않는다', () => {
  let closed = 0;
  const result = press(createBackdropPress(), 'card', 'backdrop', () => { closed += 1; });
  assert.deepEqual(result, { closed: false, prevented: false });
  assert.equal(closed, 0);
});

test('카드 안에서 누르고 떼면 닫지 않는다', () => {
  let closed = 0;
  const result = press(createBackdropPress(), 'card', 'card', () => { closed += 1; });
  assert.deepEqual(result, { closed: false, prevented: false });
  assert.equal(closed, 0);
});

test('끌기로 닫히지 않은 뒤의 상태가 다음 누름에 남지 않는다', () => {
  const handlers = createBackdropPress();
  let closed = 0;
  press(handlers, 'backdrop', 'card', () => { closed += 1; });
  press(handlers, 'card', 'backdrop', () => { closed += 1; });
  assert.equal(closed, 0);
  press(handlers, 'backdrop', 'backdrop', () => { closed += 1; });
  assert.equal(closed, 1);
});

test('누름 없이 온 click(바탕에서 떼기만 함)은 닫지 않는다', () => {
  const handlers = createBackdropPress();
  const backdrop = {};
  handlers.onMouseUp({ target: backdrop, currentTarget: backdrop });
  assert.equal(handlers.onClick({ target: backdrop, currentTarget: backdrop }, () => {}), false);
});

test('처리 중(close 없음)이면 바탕에서 누르고 떼도 닫지 않고 포커스만 지킨다', () => {
  const result = press(createBackdropPress(), 'backdrop', 'backdrop', null);
  assert.deepEqual(result, { closed: false, prevented: true });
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

test('메뉴 항목에서 연 창을 닫으면 메뉴 묶음의 첫 버튼(더보기)으로, 메뉴 없이 연 창은 연 버튼으로 돌아간다', () => {
  const more = {};
  const menuRoot = { isConnected: true, querySelector: () => more };
  assert.equal(returnFocusTarget([{ isConnected: false }, menuRoot]), more);
  const opener = { isConnected: true };
  assert.equal(returnFocusTarget([opener, null]), opener);
});
