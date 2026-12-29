import { test } from 'node:test';
import assert from 'node:assert/strict';
import { block, contrast, css, over, rgb, tokens, value } from './testing/cssColors.js';

const light = block(css, ':root');
const THEMES = {
  light: { token: block(tokens, ':root'), bases: ['--color-bg-base', '--color-bg-surface', '--color-bg-alt'].map((name) => value(light, name)), pink: '.calendar-cell' },
  dark: { token: block(tokens, ':root[data-theme="dark"]'), pink: '[data-theme="dark"] .calendar-cell' },
};
THEMES.dark.bases = ['base', 'surface', 'raised'].map((name) => value(THEMES.dark.token, `--mw-color-bg-${name}`));

const readable = (fg, bg, label) => {
  const ratio = contrast(rgb(fg), bg);
  assert.ok(ratio >= 4.5, `${fg} 대 ${label} = ${ratio.toFixed(2)}:1`);
};
const DANGER = block(css, '.btn-danger');
const OFF = ':is(:disabled, [aria-disabled="true"])';

test('지우기 단추는 옅은 바탕에 danger 글자이고, 두 테마에서 4.5:1 이상이다', () => {
  assert.equal(value(DANGER, 'color'), 'var(--mw-color-danger)');
  readable(value(THEMES.light.token, '--mw-color-danger'), [255, 240, 240], '#fff0f0');
  assert.equal(value(DANGER, 'background'), '#fff0f0');
  const tint = value(block(css, '[data-theme="dark"] .btn-danger'), 'background');
  for (const base of THEMES.dark.bases) readable(value(THEMES.dark.token, '--mw-color-danger'), over(tint, rgb(base)), `${tint} 아래 ${base}`);
});

test('옅은 글자(--color-text-3)는 두 테마 모두 공통 muted를 따르고, 바탕마다 4.5:1 이상이다', () => {
  assert.deepEqual(css.match(/--color-text-3:[^;]+;/g), ['--color-text-3: var(--mw-color-text-muted);']);
  for (const { token, bases, pink } of Object.values(THEMES)) {
    const muted = value(token, '--mw-color-text-muted');
    for (const base of bases) readable(muted, rgb(base), base);
    for (const day of ['period-day', 'period-day:hover']) readable(muted, over(block(css, `${pink}.${day}`), rgb(bases[1])), day);
  }
});

test('꺼졌거나 처리 중인 글자 단추는 흐리게 하지 않고 muted 글자로 그리며, 바탕이 있는 것은 raised 위에서도 4.5:1 이상이다', () => {
  const text = block(css, `:root :is(.btn-primary, .btn-secondary, .btn-danger, .btn-ghost, .modal-tab, .modal-close, .myworld-dialog-close)${OFF}`);
  assert.deepEqual([value(text, 'opacity'), value(text, 'color')], ['1', 'var(--mw-color-text-muted)']);
  const filled = block(css, `:root :is(.btn-primary, .btn-secondary, .btn-danger)${OFF}`);
  assert.deepEqual([value(filled, 'background'), value(filled, 'border-color')], ['var(--mw-color-bg-raised)', 'var(--mw-color-border)']);
  for (const { token } of Object.values(THEMES)) readable(value(token, '--mw-color-text-muted'), rgb(value(token, '--mw-color-bg-raised')), 'raised');
});

/* 크게 보기는 테마와 상관없이 사진은 어둡고 기프티콘은 밝다 */
test('크게 보기의 꺼진 메뉴 글자도 제 바탕에서 4.5:1 이상이다', () => {
  readable(value(light, '--viewer-text-muted'), rgb(value(light, '--viewer-surface')), 'viewer-surface');
  readable(value(light, '--bright-text-muted'), rgb(value(light, '--bright-surface')), 'bright-surface');
});

test('휴대폰 폭에서 묻는 창의 단추는 44px 이상이다', () => {
  const phone = css.slice(css.lastIndexOf('@media (max-width: 720px)'));
  assert.match(phone, /\.myworld-dialog-actions button \{ min-height: 44px; \}/);
});
