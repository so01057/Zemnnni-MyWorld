import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { POPUP_ROOT_IDS, closeUnlessBusy, createLayerStack } from './modalLayer.js';

const source = (file) => readFileSync(new URL(`./${file}`, import.meta.url), 'utf8');

test('처리 중이면 닫는 함수를 주지 않고, 아니면 그대로 준다', () => {
  const onClose = () => {};
  assert.equal(closeUnlessBusy(onClose, true), null);
  assert.equal(closeUnlessBusy(onClose, false), onClose);
  assert.equal(closeUnlessBusy(onClose, undefined), onClose);
});

/* 같은 부모를 가진 가짜 층. inert 기록으로 어느 층 기준으로 막았는지 본다 */
function fakeParent(...names) {
  const parent = { children: [] };
  for (const name of names) parent.children.push({ name, id: name, parentElement: parent });
  return parent;
}

function recordingInert(log) {
  return (siblings, keep) => {
    log.push({ keep: keep.name, blocked: siblings.filter((el) => el !== keep).map((el) => el.name) });
    return () => log.push({ released: keep.name });
  };
}

test('맨 위 층만 맨 위로 보고, 닫으면 아래 층이 맨 위가 된다', () => {
  const parent = fakeParent('root', 'day', 'photo');
  const [, day, photo] = parent.children;
  const stack = createLayerStack(() => () => {});
  stack.open(day);
  assert.equal(stack.isTop(day), true);
  stack.open(photo);
  assert.equal(stack.isTop(day), false);
  assert.equal(stack.isTop(photo), true);
  stack.close(photo);
  assert.equal(stack.isTop(day), true);
  stack.close(day);
  assert.equal(stack.isTop(day), false);
  assert.equal(stack.isTop(null), false);
});

test('맨 위가 바뀌면 앞서 막은 것을 풀고 새 맨 위 기준으로 다시 막는다', () => {
  const parent = fakeParent('root', 'day', 'photo');
  const [, day, photo] = parent.children;
  const log = [];
  const stack = createLayerStack(recordingInert(log));
  stack.open(day);
  stack.open(photo);
  stack.close(photo);
  stack.close(day);
  assert.deepEqual(log, [
    { keep: 'day', blocked: ['root', 'photo'] },
    { released: 'day' },
    { keep: 'photo', blocked: ['root', 'day'] },
    { released: 'photo' },
    { keep: 'day', blocked: ['root', 'photo'] },
    { released: 'day' },
  ]);
});

test('공통 DatePicker 팝업 칸은 모달의 형제여도 막지 않는다', () => {
  const parent = fakeParent('root', 'myworld-datepicker-portal', 'dialog');
  const log = [];
  const stack = createLayerStack(recordingInert(log));
  stack.open(parent.children[2]);
  assert.deepEqual(log, [{ keep: 'dialog', blocked: ['root'] }]);
  assert.match(source('DatePicker.jsx'), new RegExp(`portalId="${[...POPUP_ROOT_IDS][0]}"`));
});

test('Dialog는 busy일 때 Escape·바탕 누름·✕로 닫지 않는다', () => {
  const text = source('Dialog.jsx');
  assert.match(text, /const close = closeUnlessBusy\(onClose, busy\);/);
  assert.match(text, /closeRef\.current = close;/);
  assert.match(text, /useModalEscape\(overlayRef, \(\) => closeRef\.current/);
  assert.match(text, /useBackdropPress\(overlayRef, close\)/);
  assert.match(text, /className="myworld-dialog-close" aria-disabled=\{busy\} onClick=\{\(\) => close\?\.\(\)\}/);
});

test('Dialog 바탕은 data-modal-layer라 뒤 더보기 메뉴가 바깥 누름으로 보지 않는다', () => {
  assert.match(source('Dialog.jsx'), /className="myworld-dialog-overlay" data-modal-layer=""/);
});

test('Dialog 바탕은 공통 헤더 위, 공통 DatePicker 팝업 아래에 뜬다', () => {
  const z = (file, selector) => {
    const css = source(file).replace(/\/\*[\s\S]*?\*\//g, '');
    const start = css.indexOf(`${selector} {`);
    assert.ok(start >= 0, `${file} ${selector}`);
    return Number(css.slice(start, css.indexOf('}', start)).match(/z-index:\s*(\d+)/)[1]);
  };
  const dialog = z('dialog.css', '.myworld-dialog-overlay');
  assert.ok(dialog > z('header.css', '.app-header'), '헤더보다 위');
  assert.ok(dialog < z('datepicker.css', '.react-datepicker__portal'), '달력 팝업보다 아래');
});
