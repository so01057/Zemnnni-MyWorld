import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { holdFocusOnDialog, needsFocusAfterBusy } from './modalFocus.js';

const css = readFileSync(new URL('./iconUploader.css', import.meta.url), 'utf8')
  .replace(/\/\*[\s\S]*?\*\//g, '');
const jsx = readFileSync(new URL('./IconUploader.jsx', import.meta.url), 'utf8');

function rule(selector) {
  for (const match of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    if (match[1].trim() === selector) return match[2];
  }
  return null;
}

test('앱 CSS의 .modal·.btn-* 클래스에 기대지 않고 자체 범위 클래스로 그린다', () => {
  assert.doesNotMatch(jsx, /className="(?:modal|btn-)[^"]*"/);
  assert.doesNotMatch(jsx, /\bbtn-(?:primary|secondary|icon)\b/);
  for (const selector of ['.myworld-icon-uploader-backdrop', '.myworld-icon-uploader-dialog', '.myworld-icon-uploader-header',
    '.myworld-icon-uploader-btn-primary', '.myworld-icon-uploader-btn-secondary']) {
    assert.ok(rule(selector), `${selector} 규칙이 없다`);
  }
  assert.match(rule('.myworld-icon-uploader-backdrop'), /position:\s*fixed/);
  assert.match(rule('.myworld-icon-uploader-dialog'), /background:\s*var\(--mw-color-bg-surface\)/);
});

test('색은 --mw-color 토큰만 쓴다(앱별 --color-* 나 색 리터럴 없음)', () => {
  assert.doesNotMatch(css, /var\(--color-/);
  assert.doesNotMatch(css.replace(/rgba\([^)]*\)/g, ''), /#[0-9a-fA-F]{3,6}\b/);
  assert.match(jsx, /import '\.\/themeTokens\.css';/);
});

test('오류 문구는 앰버 warning 색이고 aria-hidden ! 아이콘을 앞에 둔다', () => {
  assert.match(rule('.icon-uploader-error'), /color:\s*var\(--mw-color-warning\)/);
  assert.match(jsx, /<p className="icon-uploader-error" role="alert"><span className="icon-uploader-error-icon" aria-hidden="true">!<\/span>/);
});

test('대화상자 의미와 포커스 동작을 탈퇴 창과 같이 갖춘다', () => {
  assert.match(jsx, /role="dialog" aria-modal="true" aria-labelledby=\{titleId\}/);
  assert.match(jsx, /const titleId = useId\(\);/);
  assert.match(jsx, /<h2 id=\{titleId\}/);
  assert.match(jsx, /aria-label="닫기" onClick=\{onClose\} disabled=\{uploading\}>✕</);
  assert.match(jsx, /createPortal\(/);
  assert.match(jsx, /inertSiblings\(\[\.\.\.document\.body\.children\], backdrop\)/);
  assert.match(jsx, /returnFocusTarget\(openerChain\)/);
  assert.match(jsx, /handleModalEscape\(e, uploading \? null : onClose\)/);
  assert.match(jsx, /onKeyDown=\{trapTab\}/);
});

test('이미지 선택은 키보드로 닿는 버튼이고 숨은 파일 입력을 연다', () => {
  assert.match(jsx, /<button type="button"[^>]*ref=\{pickRef\}[\s\S]*?onClick=\{\(\) => fileRef\.current\?\.click\(\)\}/);
  assert.doesNotMatch(jsx, /<label[^>]*icon-uploader-file-label/);
});

test('Escape는 window capture 단계에서 받아 전파를 멈추고, 제거도 capture로 맞춘다', () => {
  assert.match(jsx, /handleModalEscape\(e, /);
  assert.match(jsx, /window\.addEventListener\('keydown', onKey, true\)/);
  assert.match(jsx, /window\.removeEventListener\('keydown', onKey, true\)/);
});

test('업로드·삭제 중에는 Escape·바탕 누름·✕로 닫히지 않는다(탈퇴 창의 submitting과 같다)', () => {
  assert.match(jsx, /handleModalEscape\(e, uploading \? null : onClose\)/);
  assert.match(jsx, /\}, \[onClose, uploading\]\);/);
  assert.match(jsx, /handleBackdropMouseDown\(e, uploading \? null : onClose\)/);
  assert.match(jsx, /className="myworld-icon-uploader-close"[^>]*disabled=\{uploading\}/);
});

test('업로드·삭제는 setUploading(true) 전에 대화상자로 포커스를 옮기고, 끝나면 이미지 선택으로 보낸다', () => {
  const start = jsx.match(/const startBusy = \(\) => \{[\s\S]*?\n  \};/)?.[0] ?? '';
  assert.ok(start.indexOf('holdFocusOnDialog(dialogRef.current, document.activeElement)') >= 0);
  assert.ok(start.indexOf('holdFocusOnDialog') < start.indexOf('setUploading(true)'));
  for (const name of ['handleUpload', 'handleDelete']) {
    const body = jsx.match(new RegExp(`const ${name} = async[\\s\\S]*?\\n  \\};`))?.[0] ?? '';
    assert.match(body, /startBusy\(\);/, `${name}이 startBusy를 부르지 않는다`);
    assert.doesNotMatch(body, /setUploading\(true\)/);
  }
  assert.match(jsx, /needsFocusAfterBusy\(dialog, document\.activeElement, held\)/);
  assert.match(jsx, /\(pickRef\.current \?\? dialog\)\.focus\(\)/);
});

test('적용하기를 누르면 업로드 중 포커스는 대화상자 안, 끝나면 이미지 선택 버튼에 있다', () => {
  const doc = { body: { tagName: 'BODY' } };
  const node = (tagName) => { const n = { tagName, disabled: false, focus() { doc.activeElement = n; } }; return n; };
  const dialog = node('DIV');
  const pick = node('BUTTON');
  const apply = node('BUTTON');
  dialog.contains = (el) => el === dialog || el === pick || el === apply;
  apply.focus();

  const held = holdFocusOnDialog(dialog, doc.activeElement);
  pick.disabled = true;
  apply.disabled = true;
  assert.ok(dialog.contains(doc.activeElement), '업로드 중 포커스가 대화상자 밖이다');
  assert.notEqual(doc.activeElement, doc.body);

  pick.disabled = false;
  if (needsFocusAfterBusy(dialog, doc.activeElement, held)) pick.focus();
  assert.equal(doc.activeElement, pick);
});

test('✕ 누름 영역은 44px 이상이고, 비활성 버튼 모양은 탈퇴 창과 같다', () => {
  const close = rule('.myworld-icon-uploader-close');
  assert.match(close, /width:\s*44px/);
  assert.match(close, /height:\s*44px/);
  assert.match(rule('.myworld-icon-uploader-close:disabled'), /opacity:\s*0\.5/);
  assert.match(rule('.myworld-icon-uploader-btn:disabled'), /opacity:\s*0\.5/);
  const primary = rule('.myworld-icon-uploader-btn.myworld-icon-uploader-btn-primary:disabled');
  assert.match(primary, /opacity:\s*1/);
  assert.match(primary, /background:\s*var\(--mw-color-bg-raised\)/);
  assert.match(primary, /color:\s*var\(--mw-color-text-muted\)/);
});
