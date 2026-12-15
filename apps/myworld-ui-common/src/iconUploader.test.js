import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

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
  assert.match(jsx, /aria-label="닫기" onClick=\{onClose\}>✕</);
  assert.match(jsx, /createPortal\(/);
  assert.match(jsx, /inertSiblings\(\[\.\.\.document\.body\.children\], backdrop\)/);
  assert.match(jsx, /returnFocusTarget\(openerChain\)/);
  assert.match(jsx, /handleModalEscape\(e, onClose\)/);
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
