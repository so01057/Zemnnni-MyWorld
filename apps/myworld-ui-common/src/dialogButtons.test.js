import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

function rules(file) {
  const css = readFileSync(new URL(file, import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  return (selector) => {
    for (const match of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
      if (match[1].replace(/\s+/g, ' ').trim() === selector) return match[2];
    }
    return null;
  };
}

function decl(body, prop) {
  return body.match(new RegExp(`(?:^|;|\\s)${prop}:\\s*([^;]+);`))?.[1].trim();
}

const withdrawal = rules('./withdrawalDialog.css');
const uploader = rules('./iconUploader.css');

test('두 대화상자의 버튼 누름 영역 높이는 44px 이상이다', () => {
  assert.equal(decl(withdrawal('.myworld-withdrawal-actions button'), 'min-height'), '44px');
  assert.equal(decl(uploader('.myworld-icon-uploader-btn'), 'min-height'), '44px');
});

test('두 대화상자의 보조 버튼은 같은 --mw-color 토큰으로 칠한다', () => {
  const cancel = withdrawal('.myworld-withdrawal-cancel');
  const secondary = uploader('.myworld-icon-uploader-btn-secondary');
  for (const prop of ['border', 'background', 'color']) {
    assert.equal(decl(cancel, prop), decl(secondary, prop), prop);
  }
  assert.equal(decl(cancel, 'border'), '1px solid var(--mw-color-border-strong)');
  assert.equal(decl(cancel, 'background'), 'var(--mw-color-bg-surface)');
  assert.equal(decl(cancel, 'color'), 'var(--mw-color-text-primary)');
  assert.equal(
    decl(withdrawal('.myworld-withdrawal-cancel:hover:not(:disabled)'), 'background'),
    decl(uploader('.myworld-icon-uploader-btn-secondary:hover:not(:disabled)'), 'background'),
  );
});

test('두 대화상자 카드 바탕이 같아 보조 버튼이 같은 바탕 위에 놓인다', () => {
  assert.equal(decl(withdrawal('.myworld-withdrawal-dialog'), 'background'), 'var(--mw-color-bg-surface)');
  assert.equal(decl(uploader('.myworld-icon-uploader-dialog'), 'background'), 'var(--mw-color-bg-surface)');
});

test('두 대화상자의 버튼 포커스 링은 primary-text 2px 윤곽선을 2px 띄운다', () => {
  for (const body of [withdrawal('.myworld-withdrawal-actions button:focus-visible'),
    uploader('.myworld-icon-uploader-close:focus-visible, .myworld-icon-uploader-btn:focus-visible')]) {
    assert.ok(body, '포커스 규칙이 없다');
    assert.equal(decl(body, 'outline'), '2px solid var(--mw-color-primary-text)');
    assert.equal(decl(body, 'outline-offset'), '2px');
  }
});
