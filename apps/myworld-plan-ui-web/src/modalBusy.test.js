import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { closeUnlessBusy } from './modalBusy.js';

const source = (file) => readFileSync(new URL(`./${file}`, import.meta.url), 'utf8');

/* 컴포넌트 본문(function Name(...) 부터 다음 최상위 function 앞까지) */
function component(text, name) {
  const start = text.indexOf(`function ${name}(`);
  assert.ok(start >= 0, `${name}이 있어야 한다`);
  const next = text.slice(start + 1).search(/\n(export )?(default )?function /);
  return next < 0 ? text.slice(start) : text.slice(start, start + 1 + next);
}

test('처리 중이면 닫는 함수를 주지 않고, 아니면 그대로 준다', () => {
  const onClose = () => {};
  assert.equal(closeUnlessBusy(onClose, true), null);
  assert.equal(closeUnlessBusy(onClose, false), onClose);
  assert.equal(closeUnlessBusy(onClose, undefined), onClose);
});

test('PlanModal은 busy일 때 Escape·바탕 누름·✕로 닫지 않는다', () => {
  const body = component(source('PlanModal.jsx'), 'PlanModal');
  assert.match(body, /closeUnlessBusy\(onClose, busy\)/);
  assert.match(body, /useBackdropPress\(overlayRef, close\)/);
  assert.match(body, /onCloseRef\.current = close;/);
  assert.match(body, /className="modal-close" aria-disabled=\{busy\} onClick=\{\(\) => close\?\.\(\)\}/);
});

for (const [name, busy] of [
  ['EventModal', 'saving'],
  ['AddCalendarModal', 'saving'],
  ['PeriodMarkerModal', 'saving \\|\\| cycleSaving'],
  ['PeriodShareModal', 'redeeming \\|\\| creating'],
]) {
  test(`${name}은 처리 중에 PlanModal을 busy로 열어 둔다`, () => {
    const body = component(source('App.jsx'), name);
    assert.match(body, new RegExp(`<PlanModal[^>]*busy=\\{${busy}\\}`));
    assert.doesNotMatch(body, /onClick=\{onClose\}/, '취소·닫기 버튼도 처리 중에는 닫지 않아야 한다');
  });
}

test('DayPhotoSheet는 업로드·삭제 중에 Escape·바탕 누름·✕로 닫지 않는다', () => {
  const text = source('DayPhotoSheet.jsx');
  assert.match(text, /const close = closeUnlessBusy\(onClose, busy\)/);
  assert.match(text, /useBackdropPress\(overlayRef, close\)/);
  assert.match(text, /useModalEscape\(overlayRef, \(\) => \(viewing \? \(\) => setViewing\(null\) : close\)\)/);
  assert.doesNotMatch(text, /onClick=\{onClose\}/);
});
