import { test } from 'node:test';
import assert from 'node:assert/strict';
import { keepFocusClear } from './scrollPadding.js';

const styleOf = () => ({ bottom: '0px' });

function screen() {
  const boxed = (height) => ({ height, inside: new Set(), getBoundingClientRect() { return { height: this.height }; }, contains(el) { return this.inside.has(el); } });
  const bar = boxed(60.4);
  const header = boxed(56);
  const strip = boxed(45);
  const listeners = new Map();
  const doc = {
    body: {},
    activeElement: null,
    documentElement: { style: { scrollPaddingTop: '', scrollPaddingBottom: '' } },
    querySelector: (selector) => (selector === '.app-header' ? header : null),
    addEventListener: (name, fn) => listeners.set(name, fn),
    removeEventListener: (name) => listeners.delete(name),
  };
  const seen = { watched: [], notify: null };
  class Observer {
    constructor(callback) { seen.notify = callback; }
    observe(el) { seen.watched.push(el); }
    disconnect() { seen.watched = []; }
  }
  return { bar, header, strip, doc, listeners, seen, Observer };
}

test('scroll-padding은 머리와 고정 바의 높이를 따라가고, 바가 없어지면 치운다', () => {
  const { bar, header, doc, listeners, seen, Observer } = screen();
  const release = keepFocusClear(bar, { doc, Observer, styleOf });
  const { style } = doc.documentElement;
  assert.deepEqual([style.scrollPaddingTop, style.scrollPaddingBottom], ['64px', '69px']);
  assert.deepEqual(seen.watched, [bar, header]);
  bar.height = 150;
  seen.notify();
  assert.equal(style.scrollPaddingBottom, '158px');
  release();
  assert.deepEqual([style.scrollPaddingTop, style.scrollPaddingBottom], ['', '']);
  assert.equal(seen.watched.length, 0);
  assert.equal(listeners.size, 0);
});

test('Tab으로 옮긴 칸만 통째로 보이게 내리고, 바와 머리 안의 단추는 두고 본다', () => {
  const { bar, header, doc, listeners, Observer } = screen();
  keepFocusClear(bar, { doc, Observer, styleOf });
  let moved = 0;
  const field = { scrollIntoView: () => { moved += 1; } };
  doc.activeElement = field;
  listeners.get('keyup')({ key: 'a' });
  assert.equal(moved, 0);
  listeners.get('keyup')({ key: 'Tab' });
  assert.equal(moved, 1);
  for (const box of [bar, header]) {
    box.inside.add(field);
    listeners.get('keyup')({ key: 'Tab' });
    box.inside.clear();
  }
  assert.equal(moved, 1);
});

test('고정 바가 없는 화면(초안)에서는 머리만 본다', () => {
  const { header, doc, listeners, seen, Observer } = screen();
  const release = keepFocusClear(null, { doc, Observer, styleOf });
  const { style } = doc.documentElement;
  assert.deepEqual([style.scrollPaddingTop, style.scrollPaddingBottom], ['64px', '']);
  assert.deepEqual(seen.watched, [header]);
  let moved = 0;
  doc.activeElement = { scrollIntoView: () => { moved += 1; } };
  listeners.get('keyup')({ key: 'Tab' });
  assert.equal(moved, 1);
  release();
  assert.equal(style.scrollPaddingTop, '');
});

test('좁은 화면의 한 줄 메뉴는 머리와 함께 위 자리로 세고, 그 안의 링크는 두고 본다', () => {
  const { bar, header, strip, doc, listeners, seen, Observer } = screen();
  doc.querySelector = (selector) => ({ '.app-header': header, '.review-strip-slot': strip })[selector] ?? null;
  keepFocusClear(bar, { doc, Observer, styleOf });
  assert.equal(doc.documentElement.style.scrollPaddingTop, '109px');
  assert.deepEqual(seen.watched, [bar, header, strip]);
  let moved = 0;
  doc.activeElement = { scrollIntoView: () => { moved += 1; } };
  strip.inside.add(doc.activeElement);
  listeners.get('keyup')({ key: 'Tab' });
  assert.equal(moved, 0);
});

test('반쯤 가린 글 칸을 누르면 통째로 보이게 내린다. 글 칸이 아니면 두고 본다', () => {
  const { bar, doc, listeners, Observer } = screen();
  keepFocusClear(bar, { doc, Observer, styleOf });
  let moved = 0;
  const box = (text) => ({ matches: () => text, scrollIntoView: () => { moved += 1; } });
  const field = box(true);
  doc.activeElement = field;
  listeners.get('click')({ target: field });
  assert.equal(moved, 1);
  listeners.get('click')({ target: box(true) });
  const button = box(false);
  doc.activeElement = button;
  listeners.get('click')({ target: button });
  assert.equal(moved, 1);
});

test('안내가 떠 높아진 바가 쓰던 칸을 덮으면 내리고, 화면 밖으로 넘겨 둔 칸은 두고 본다', () => {
  const { bar, doc, seen, Observer } = screen();
  bar.height = 60;
  bar.getBoundingClientRect = () => ({ height: bar.height, top: 700 - bar.height });
  keepFocusClear(bar, { doc, Observer, styleOf });
  let moved = 0;
  let bottom = 630;
  doc.activeElement = { matches: () => true, getBoundingClientRect: () => ({ bottom }), scrollIntoView: () => { moved += 1; } };
  bar.height = 100;
  seen.notify();
  assert.equal(moved, 1, '640이던 바의 위가 600이 되어 630까지 있던 칸을 덮었다');
  bar.height = 60;
  seen.notify();
  bottom = 900;
  bar.height = 100;
  seen.notify();
  assert.equal(moved, 1);
});

test('큰 글자라 화면에 붙지 않은 바는 자리를 남기지 않고, 높아져도 칸을 옮기지 않는다', () => {
  const { bar, doc, seen, Observer } = screen();
  bar.getBoundingClientRect = () => ({ height: bar.height, top: 700 - bar.height });
  let bottom = '-191808px';
  let moved = 0;
  doc.activeElement = { matches: () => true, getBoundingClientRect: () => ({ bottom: 630 }), scrollIntoView: () => { moved += 1; } };
  keepFocusClear(bar, { doc, Observer, styleOf: () => ({ bottom }) });
  const { style } = doc.documentElement;
  assert.deepEqual([style.scrollPaddingTop, style.scrollPaddingBottom], ['64px', '']);
  bar.height = 360;
  seen.notify();
  assert.equal(moved, 0);
  bottom = '0px';
  bar.height = 60;
  seen.notify();
  assert.equal(style.scrollPaddingBottom, '68px', '글자를 되돌리면 다시 자리를 남긴다');
});
