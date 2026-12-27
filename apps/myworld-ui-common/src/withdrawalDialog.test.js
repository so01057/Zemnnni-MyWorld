import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { focusAfterFailure, holdFocusOnDialog } from './modalFocus.js';

const css = readFileSync(new URL('./withdrawalDialog.css', import.meta.url), 'utf8')
  .replace(/\/\*[\s\S]*?\*\//g, '');
const jsx = readFileSync(new URL('./WithdrawalDialog.jsx', import.meta.url), 'utf8');

function rule(selector) {
  for (const match of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    if (match[1].trim() === selector) return match[2];
  }
  return null;
}

test('탈퇴 창은 앱별 빨강(--color-red)이나 색 리터럴 대신 --mw-color 토큰을 쓴다', () => {
  assert.doesNotMatch(css, /--color-red/);
  assert.doesNotMatch(css.replace(/rgba\([^)]*\)/g, ''), /#[0-9a-fA-F]{3,6}\b/);
});

test('입력칸은 공통 입력칸 규칙대로 --mw-color 토큰만 쓰고 앱 토큰(--color-*)은 없다', () => {
  assert.doesNotMatch(css, /var\(--color-/);
  const input = rule('.myworld-withdrawal-field input');
  assert.match(input, /border:\s*1px solid var\(--mw-color-border-strong\)/);
  assert.match(input, /background:\s*var\(--mw-color-bg-base\)/);
  assert.match(input, /color:\s*var\(--mw-color-text-primary\)/);
  assert.match(rule('.myworld-withdrawal-field'), /color:\s*var\(--mw-color-text-secondary\)/);
  const placeholder = rule('.myworld-withdrawal-field input::placeholder');
  assert.match(placeholder, /color:\s*var\(--mw-color-text-muted\)/);
  assert.match(placeholder, /opacity:\s*1/);
  assert.match(rule('.myworld-withdrawal-field input:focus'), /outline:\s*2px solid var\(--mw-color-primary-text\)/);
});

test('오류 문구는 앰버 warning 색이고 aria-hidden ! 아이콘을 앞에 둔다', () => {
  assert.match(rule('.myworld-withdrawal-error'), /color:\s*var\(--mw-color-warning\)/);
  assert.match(jsx, /className="myworld-withdrawal-error-icon" aria-hidden="true">!</);
  const errors = jsx.match(/<p className="myworld-withdrawal-error"[^>]*>[^\n]*<\/p>/g) ?? [];
  assert.equal(errors.length, 2);
  for (const line of errors) assert.match(line, /<ErrorIcon \/>/);
});

test('제출 버튼은 danger 바탕에 on-danger 글자이고, 비활성은 흐리게 하지 않는다', () => {
  const submit = rule('.myworld-withdrawal-submit');
  assert.match(submit, /background:\s*var\(--mw-color-danger\)/);
  assert.match(submit, /color:\s*var\(--mw-color-on-danger\)/);
  assert.match(rule('.myworld-withdrawal-submit:hover:not(:disabled)'), /background:\s*var\(--mw-color-danger-hover\)/);
  const disabled = rule('.myworld-withdrawal-actions .myworld-withdrawal-submit:disabled');
  assert.match(disabled, /opacity:\s*1/);
  assert.match(disabled, /color:\s*var\(--mw-color-text-muted\)/);
  assert.match(disabled, /background:\s*var\(--mw-color-bg-raised\)/);
});

test('입력칸 포커스는 윤곽선을 없애지 않고 2px 링으로 보인다', () => {
  const focus = rule('.myworld-withdrawal-field input:focus');
  assert.doesNotMatch(focus, /outline:\s*none/);
  assert.match(focus, /outline:\s*2px solid var\(--mw-color-primary-text\)/);
  assert.match(focus, /outline-offset:\s*2px/);
});

/* 제출 중 disabled로 포커스가 body에 빠진 상태를 흉내 내는 최소 DOM */
function fakeDom() {
  const doc = { body: { tagName: 'BODY' } };
  doc.activeElement = doc.body;
  const dialog = { tagName: 'FORM', children: [] };
  const el = (tagName, extra = {}) => {
    const node = { tagName, isConnected: true, disabled: false, parent: dialog, focus() { doc.activeElement = node; }, ...extra };
    dialog.children.push(node);
    return node;
  };
  const inDialog = (node) => node?.parent === dialog;
  return { doc, el, inDialog };
}

test('제출이 실패하면 body에 빠진 포커스를 대화상자 안 비밀번호 입력으로 옮긴다', () => {
  const { doc, el, inDialog } = fakeDom();
  const password = el('INPUT');
  const confirm = el('INPUT');
  const error = el('P');
  assert.equal(doc.activeElement, doc.body);
  focusAfterFailure([password, confirm, error]);
  assert.equal(doc.activeElement, password);
  assert.ok(inDialog(doc.activeElement));
});

test('비밀번호 칸이 없으면 확인 문구 입력, 입력이 없으면 오류 문구로 옮긴다', () => {
  const a = fakeDom();
  const confirm = a.el('INPUT');
  focusAfterFailure([null, confirm, a.el('P')]);
  assert.equal(a.doc.activeElement, confirm);

  const b = fakeDom();
  const error = b.el('P');
  focusAfterFailure([null, b.el('INPUT', { isConnected: false }), error]);
  assert.equal(b.doc.activeElement, error);
  assert.ok(b.inDialog(b.doc.activeElement));
});

test('실패 뒤 포커스 이동이 연결되어 있고, 입력은 오류 문구를 aria-describedby로 가리킨다', () => {
  assert.match(jsx, /setFailures\(\(n\) => n \+ 1\)/);
  assert.match(jsx, /focusAfterFailure\(\[passwordRef\.current, confirmRef\.current, errorRef\.current\]\)/);
  const submitError = jsx.match(/<p className="myworld-withdrawal-error" id=\{errorId\}[^>]*>/)?.[0];
  assert.ok(submitError, '제출 오류 문구에 id가 없다');
  assert.match(submitError, /role="alert"/);
  assert.match(submitError, /tabIndex=\{-1\}/);
  assert.match(submitError, /ref=\{errorRef\}/);
  const password = jsx.match(/<input type="password"[\s\S]*?\/>/)?.[0];
  assert.match(password, /ref=\{passwordRef\}/);
  assert.match(password, /aria-invalid=\{invalid \? true : undefined\}/);
  assert.match(password, /aria-describedby=\{error \? errorId : undefined\}/);
});

test('제목·오류 id는 useId로 만들어 창이 둘 그려져도 겹치지 않는다', () => {
  assert.doesNotMatch(jsx, /ERROR_ID|id="myworld-withdrawal-/);
  assert.match(jsx, /const titleId = useId\(\);/);
  assert.match(jsx, /const errorId = useId\(\);/);
  assert.match(jsx, /aria-labelledby=\{titleId\}/);
  assert.match(jsx, /<h2 id=\{titleId\}/);
});

test('제출이 실패하면 aria-invalid가 붙고, 입력을 고치면 오류 문구는 남긴 채 aria-invalid만 풀린다', () => {
  assert.match(jsx, /const failure = withdrawalFailure\(err\);\s*setError\(failure\.message\);\s*setInvalid\(failure\.rejected\);/);
  assert.match(jsx, /if \(failure\.clearPassword\) setPassword\(''\);/);
  assert.match(jsx, /if \(failure\.rejected\) setFailures\(\(n\) => n \+ 1\);/);
  const inputs = jsx.match(/<input type="(?:password|text)"[\s\S]*?\/>/g) ?? [];
  assert.equal(inputs.length, 2);
  for (const input of inputs) {
    assert.match(input, /aria-invalid=\{invalid[^}]*\}/);
    assert.match(input, /onChange=\{\(e\) => \{ set(?:Password|ConfirmText)\(e\.target\.value\); setInvalid\(false\); \}\}/);
  }
  assert.doesNotMatch(jsx, /onChange=[^\n]*setError\(/);
});

test('Escape는 window capture 단계에서 받아 전파를 멈추고, 제거도 capture로 맞춘다', () => {
  assert.match(jsx, /handleModalEscape\(e, /);
  assert.match(jsx, /window\.addEventListener\('keydown', onKey, true\)/);
  assert.match(jsx, /window\.removeEventListener\('keydown', onKey, true\)/);
});

test('제출을 시작하면 곧 disabled가 될 제출 버튼의 포커스가 body가 아니라 대화상자 안에 남는다', () => {
  const { doc, el } = fakeDom();
  const submit = el('BUTTON');
  const dialog = { tagName: 'FORM', focus() { doc.activeElement = dialog; } };
  submit.focus();
  holdFocusOnDialog(dialog, doc.activeElement);
  submit.disabled = true;
  assert.equal(doc.activeElement, dialog);
  assert.notEqual(doc.activeElement, doc.body);
});

test('submit은 setSubmitting(true) 전에 대화상자로 포커스를 옮기고, 처리 중 문구는 숨은 status로 알린다', () => {
  const submit = jsx.match(/const submit = async[\s\S]*?\n  \};/)?.[0] ?? '';
  const hold = submit.indexOf('holdFocusOnDialog(dialogRef.current, document.activeElement)');
  assert.ok(hold >= 0, 'submit에서 holdFocusOnDialog를 부르지 않는다');
  assert.ok(hold < submit.indexOf('setSubmitting(true)'));
  assert.match(jsx, /<form className="myworld-withdrawal-dialog"[^>]*\n\s*tabIndex=\{-1\} ref=\{dialogRef\}/);
  assert.match(jsx, /<p className="myworld-withdrawal-status" role="status">\{submitting \? '처리 중…' : ''\}<\/p>/);
  assert.match(rule('.myworld-withdrawal-status'), /clip:\s*rect\(0 0 0 0\)/);
});

test('제출 실패한 입력칸(aria-invalid=true)은 앰버 warning 테두리다', () => {
  assert.match(rule('.myworld-withdrawal-field input[aria-invalid="true"]'), /border-color:\s*var\(--mw-color-warning\)/);
});

test('바탕은 누름과 뗌이 모두 바탕일 때만 닫고, 처리 중에는 닫지 않는다(createBackdropPress)', () => {
  assert.match(jsx, /useState\(createBackdropPress\)/);
  assert.match(jsx, /onMouseDown=\{backdropPress\.onMouseDown\} onMouseUp=\{backdropPress\.onMouseUp\}/);
  assert.match(jsx, /backdropPress\.onClick\(e, submitting \? null : onClose\)/);
});
