import { afterEach, beforeEach, mock, test } from 'node:test';
import assert from 'node:assert/strict';
import { NOTICE_DURATION_MS, showNotice } from './noticeElement.js';

/* noticeElement.js가 쓰는 만큼만 흉내 낸 DOM. 브라우저처럼 disabled이거나 화면에 없는 요소는 포커스를 받지 않고,
   포커스를 가진 요소를 지우면 포커스가 body로 간다 */
class FakeElement {
  constructor(tagName) {
    this.tagName = tagName.toUpperCase();
    this.className = '';
    this.children = [];
    this.parentElement = null;
    this.listeners = {};
  }

  get isConnected() { return this === document.body || Boolean(this.parentElement?.isConnected); }

  setAttribute() {}

  addEventListener(type, fn) { (this.listeners[type] ??= []).push(fn); }

  emit(type) { (this.listeners[type] ?? []).forEach((fn) => fn({ type })); }

  bubble(type) { for (let el = this; el; el = el.parentElement) el.emit(type); }

  append(...children) {
    children.forEach((child) => { child.parentElement = this; this.children.push(child); });
  }

  contains(el) { return el === this || this.children.some((child) => child.contains(el)); }

  remove() {
    const hadFocus = this.contains(document.activeElement);
    this.parentElement.children = this.parentElement.children.filter((child) => child !== this);
    this.parentElement = null;
    if (hadFocus) document.activeElement = document.body;
  }

  focus() {
    if (this.disabled || !this.isConnected || document.activeElement === this) return;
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

const notice = () => document.querySelector('.mw-notice');
const closeButton = () => document.querySelector('.mw-notice-close');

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
  closeButton()?.emit('click');
  mock.timers.reset();
  delete globalThis.document;
});

test('닫기를 누르면 안내를 띄울 때 포커스가 있던 요소로 포커스를 돌려준다', () => {
  addButton('first');
  const opener = addButton('opener');
  opener.focus();
  showNotice('안내');
  closeButton().focus();
  closeButton().emit('click');
  assert.equal(notice(), null);
  assert.equal(document.activeElement, opener);
});

test('포커스가 있던 요소가 사라졌거나 disabled면 더보기 버튼으로 돌려준다', () => {
  for (const lose of [(el) => el.remove(), (el) => { el.disabled = true; }]) {
    addButton('first');
    const more = addButton('header-more-btn');
    const opener = addButton('opener');
    opener.focus();
    showNotice('안내');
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
  showNotice('안내');
  closeButton().focus();
  closeButton().emit('click');
  assert.equal(document.activeElement, first);
});

test('포커스가 안내 밖에 있으면 사라질 때 포커스를 옮기지 않는다', () => {
  const opener = addButton('opener');
  const other = addButton('other');
  opener.focus();
  showNotice('안내');
  other.focus();
  mock.timers.tick(NOTICE_DURATION_MS);
  assert.equal(notice(), null);
  assert.equal(document.activeElement, other);
});

test('닫기에 포커스가 있는 동안은 사라지지 않고, 벗어나면 8초 뒤 사라진다', () => {
  const opener = addButton('opener');
  opener.focus();
  showNotice('안내');
  mock.timers.tick(NOTICE_DURATION_MS - 1);
  closeButton().focus();
  mock.timers.tick(NOTICE_DURATION_MS * 3);
  assert.ok(notice());
  opener.focus();
  mock.timers.tick(NOTICE_DURATION_MS - 1);
  assert.ok(notice());
  mock.timers.tick(1);
  assert.equal(notice(), null);
});

test('마우스가 위에 있는 동안은 사라지지 않고, 포커스와 마우스가 모두 벗어나야 다시 센다', () => {
  const opener = addButton('opener');
  showNotice('안내');
  notice().emit('pointerenter');
  mock.timers.tick(NOTICE_DURATION_MS * 3);
  assert.ok(notice());
  closeButton().focus();
  notice().emit('pointerleave');
  mock.timers.tick(NOTICE_DURATION_MS * 3);
  assert.ok(notice());
  opener.focus();
  mock.timers.tick(NOTICE_DURATION_MS);
  assert.equal(notice(), null);
});
