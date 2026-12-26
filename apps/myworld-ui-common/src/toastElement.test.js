import { afterEach, beforeEach, mock, test } from 'node:test';
import assert from 'node:assert/strict';
import { trapTabIn } from './modalFocus.js';
import { createLayerStack } from './modalLayer.js';
import { TOAST_DURATION_MS, compactToastTop, dismissToast, hostToastIn, showToast } from './toastElement.js';

/* toastElement.js와 모달 도우미가 쓰는 만큼만 흉내 낸 DOM. 브라우저처럼 disabled이거나 inert이거나 화면에 없는 요소는 포커스를 받지 않고,
   포커스를 가진 요소를 지우면 포커스가 body로 간다 */
class FakeElement {
  constructor(tagName) {
    this.tagName = tagName.toUpperCase();
    this.className = '';
    this.children = [];
    this.parentElement = null;
    this.listeners = {};
    this.attributes = {};
    this.style = { setProperty: (name, value) => { this.style[name] = value; } };
  }

  get isConnected() { return this === document.body || Boolean(this.parentElement?.isConnected); }

  setAttribute(name, value) { this.attributes[name] = String(value); }

  getAttribute(name) { return this.attributes[name] ?? null; }

  hasAttribute(name) { return name in this.attributes; }

  removeAttribute(name) { delete this.attributes[name]; }

  getClientRects() { return [{}]; }

  getBoundingClientRect() { return { top: 0, bottom: 60 }; }

  isInert() { return this.hasAttribute('inert') || Boolean(this.parentElement?.isInert()); }

  addEventListener(type, fn) { (this.listeners[type] ??= []).push(fn); }

  emit(type) { (this.listeners[type] ?? []).forEach((fn) => fn({ type })); }

  bubble(type) { for (let el = this; el; el = el.parentElement) el.emit(type); }

  append(...children) {
    children.forEach((child) => { if (child.parentElement) child.remove(); child.parentElement = this; this.children.push(child); });
  }

  contains(el) { return el === this || this.children.some((child) => child.contains(el)); }

  remove() {
    const hadFocus = this.contains(document.activeElement);
    this.parentElement.children = this.parentElement.children.filter((child) => child !== this);
    this.parentElement = null;
    if (hadFocus) document.activeElement = document.body;
  }

  focus() {
    if (this.disabled || this.isInert() || !this.isConnected || document.activeElement === this) return;
    const before = document.activeElement;
    document.activeElement = this;
    before.bubble('focusout');
    this.bubble('focusin');
  }

  descendants() { return this.children.flatMap((child) => [child, ...child.descendants()]); }

  querySelectorAll(selector) {
    if (selector.startsWith('.')) return this.descendants().filter((el) => el.className === selector.slice(1));
    return this.descendants().filter((el) => el.tagName === 'BUTTON' && !el.disabled);
  }

  querySelector(selector) { return this.querySelectorAll(selector)[0] ?? null; }
}

function addButton(className = '') {
  const button = new FakeElement('button');
  button.className = className;
  document.body.append(button);
  return button;
}

const toast = () => document.querySelector('.mw-toast');
const closeButton = () => document.querySelector('.mw-toast-close');

beforeEach(() => {
  mock.timers.enable({ apis: ['setTimeout'] });
  const body = new FakeElement('body');
  globalThis.document = {
    body,
    activeElement: body,
    createElement: (tagName) => new FakeElement(tagName),
    querySelector: (selector) => body.querySelector(selector),
    querySelectorAll: (selector) => body.querySelectorAll(selector),
  };
});

afterEach(() => {
  dismissToast();
  mock.timers.reset();
  delete globalThis.document;
});

test('닫기를 누르면 안내를 띄울 때 포커스가 있던 요소로 포커스를 돌려준다', () => {
  addButton('first');
  const opener = addButton('opener');
  opener.focus();
  showToast('안내');
  closeButton().focus();
  closeButton().emit('click');
  assert.equal(toast(), null);
  assert.equal(document.activeElement, opener);
});

test('포커스가 있던 요소가 사라졌거나 disabled면 더보기 버튼으로 돌려준다', () => {
  for (const lose of [(el) => el.remove(), (el) => { el.disabled = true; }]) {
    addButton('first');
    const more = addButton('header-more-btn');
    const opener = addButton('opener');
    opener.focus();
    showToast('안내');
    closeButton().focus();
    lose(opener);
    closeButton().emit('click');
    assert.equal(document.activeElement, more);
    document.body.children = [];
    document.activeElement = document.body;
  }
});

test('띄울 때 포커스가 없었고 더보기 버튼도 없으면 화면의 첫 포커스 대상으로 보낸다', () => {
  const first = addButton('first');
  showToast('안내');
  closeButton().focus();
  closeButton().emit('click');
  assert.equal(document.activeElement, first);
});

test('포커스가 안내 밖에 있으면 사라질 때 포커스를 옮기지 않는다', () => {
  const opener = addButton('opener');
  const other = addButton('other');
  opener.focus();
  showToast('안내');
  other.focus();
  mock.timers.tick(TOAST_DURATION_MS);
  assert.equal(toast(), null);
  assert.equal(document.activeElement, other);
});

test('닫기에 포커스가 있는 동안은 사라지지 않고, 벗어나면 8초 뒤 사라진다', () => {
  const opener = addButton('opener');
  opener.focus();
  showToast('안내');
  mock.timers.tick(TOAST_DURATION_MS - 1);
  closeButton().focus();
  mock.timers.tick(TOAST_DURATION_MS * 3);
  assert.ok(toast());
  opener.focus();
  mock.timers.tick(TOAST_DURATION_MS - 1);
  assert.ok(toast());
  mock.timers.tick(1);
  assert.equal(toast(), null);
});

test('마우스가 위에 있는 동안은 사라지지 않고, 포커스와 마우스가 모두 벗어나야 다시 센다', () => {
  const opener = addButton('opener');
  showToast('안내');
  toast().emit('pointerenter');
  mock.timers.tick(TOAST_DURATION_MS * 3);
  assert.ok(toast());
  closeButton().focus();
  toast().emit('pointerleave');
  mock.timers.tick(TOAST_DURATION_MS * 3);
  assert.ok(toast());
  opener.focus();
  mock.timers.tick(TOAST_DURATION_MS);
  assert.equal(toast(), null);
});

test('persist면 저절로 사라지지 않고 닫을 때까지 남는다', () => {
  showToast('실패', { persist: true });
  mock.timers.tick(TOAST_DURATION_MS * 100);
  assert.ok(toast());
  closeButton().emit('click');
  assert.equal(toast(), null);
});

test('닫기 버튼은 안내 글을 설명으로 가져 포커스가 오면 내용이 함께 읽힌다', () => {
  showToast('내용');
  const text = document.querySelector('.mw-toast-text');
  assert.equal(text.textContent, '내용');
  assert.equal(closeButton().getAttribute('aria-describedby'), text.id);
});

/* useModalLayer와 같은 순서로 모달을 연다: toast를 옮긴 뒤 뒤 화면을 inert로 막는다 */
const layers = createLayerStack();
function openDialog() {
  const overlay = new FakeElement('div');
  const box = new FakeElement('div');
  const field = new FakeElement('button');
  overlay.append(box);
  box.append(field);
  document.body.append(overlay);
  const releaseToast = hostToastIn(box);
  layers.open(overlay);
  field.focus();
  const close = () => { releaseToast(); layers.close(overlay); overlay.remove(); };
  return { box, field, close };
}
function pressTab(box, shiftKey = false) {
  const items = box.querySelectorAll('button');
  let prevented = false;
  trapTabIn(box, { key: 'Tab', shiftKey, preventDefault: () => { prevented = true; } });
  if (!prevented) items[items.indexOf(document.activeElement) + (shiftKey ? -1 : 1)].focus();
}

test('Dialog가 열린 채 뜬 toast는 Tab으로 닿아 닫고, 포커스는 창 안의 원래 자리로 돌아간다', () => {
  const opener = addButton('opener');
  opener.focus();
  const dialog = openDialog();
  showToast('실패', { persist: true });
  pressTab(dialog.box);
  assert.equal(document.activeElement, closeButton());
  pressTab(dialog.box);
  assert.equal(document.activeElement, dialog.field);
  pressTab(dialog.box, true);
  assert.equal(document.activeElement, closeButton());
  closeButton().emit('click');
  assert.equal(toast(), null);
  assert.equal(document.activeElement, dialog.field);
  dialog.close();
});

test('떠 있던 toast는 나중에 열린 Dialog 안으로 옮겨져 막히지 않고, 창을 닫으면 body에 남는다', () => {
  showToast('실패', { persist: true });
  assert.equal(toast().getAttribute('role'), 'alert');
  const outer = openDialog();
  const inner = openDialog();
  assert.equal(toast().parentElement, inner.box);
  assert.equal(toast().isInert(), false);
  assert.equal(toast().getAttribute('role'), null, '옮길 때 새 알림으로 다시 읽히지 않는다');
  inner.close();
  assert.equal(toast().parentElement, outer.box);
  assert.equal(toast().isInert(), false);
  outer.close();
  assert.equal(toast().parentElement, document.body);
  assert.equal(toast().isInert(), false);
});

test('toast에 포커스를 둔 채 창을 닫아도 8초 뒤에는 사라진다', () => {
  const dialog = openDialog();
  showToast('안내');
  closeButton().focus();
  dialog.close();
  mock.timers.tick(TOAST_DURATION_MS);
  assert.equal(toast(), null);
});

test('폰 폭의 자리는 헤더나 열린 메뉴 아래이고 화면 밖으로 나가지 않는다', () => {
  assert.equal(compactToastTop({ coveredBottom: 60, toastHeight: 60, viewportHeight: 844 }), 68);
  assert.equal(compactToastTop({ coveredBottom: -40, toastHeight: 60, viewportHeight: 844 }), 8);
  assert.equal(compactToastTop({ coveredBottom: 330, toastHeight: 60, viewportHeight: 360 }), 292);
  assert.equal(compactToastTop({ coveredBottom: 330, toastHeight: 400, viewportHeight: 360 }), 8);
});
