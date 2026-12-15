import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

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

test('오류 문구는 앰버 warning 색이고 aria-hidden ! 아이콘을 앞에 둔다', () => {
  assert.match(rule('.myworld-withdrawal-error'), /color:\s*var\(--mw-color-warning\)/);
  assert.match(jsx, /className="myworld-withdrawal-error-icon" aria-hidden="true">!</);
  const errors = jsx.match(/<p className="myworld-withdrawal-error">[^\n]*<\/p>/g) ?? [];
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
