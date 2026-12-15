import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

/* index.css의 라이트·다크 토큰과 ui-common 공통 토큰을 읽어 글자 조합이 WCAG AA(4.5:1)인지 본다 */
const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8');
const appCss = read('./index.css');
const commonCss = read('../../myworld-ui-common/src/themeTokens.css');

function block(css, selector) {
  const at = css.indexOf(`${selector} {`);
  assert.ok(at >= 0, `${selector} 블록이 없다`);
  const body = css.slice(css.indexOf('{', at) + 1, css.indexOf('}', at));
  return Object.fromEntries([...body.matchAll(/(--[\w-]+)\s*:\s*([^;]+);/g)].map((m) => [m[1], m[2].trim()]));
}

function palette(theme) {
  const sel = theme === 'dark' ? ':root[data-theme="dark"]' : ':root';
  const common = { ...block(commonCss, ':root'), ...(theme === 'dark' ? block(commonCss, sel) : {}) };
  const app = { ...block(appCss, ':root'), ...(theme === 'dark' ? block(appCss, sel) : {}) };
  const resolve = (value) => {
    const ref = /^var\((--[\w-]+)(?:,\s*([^)]+))?\)$/.exec(value);
    if (!ref) return value;
    return resolve(app[ref[1]] ?? common[ref[1]] ?? ref[2]?.trim());
  };
  return (name) => {
    const value = resolve(app[name]);
    assert.match(value, /^#[0-9a-f]{6}$/i, `${theme} ${name}=${value}`);
    return value;
  };
}

const rgb = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
const luminance = (c) => {
  const [r, g, b] = c.map((v) => {
    const s = v / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const ratio = (a, b) => {
  const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
};
/* 뱃지 옅은 바탕(rgba)을 아래 바탕 위에 겹친 색 */
const over = (tint, alpha, bg) => tint.map((v, i) => v * alpha + bg[i] * (1 - alpha));

const BACKGROUNDS = ['--color-bg-base', '--color-bg-surface', '--color-bg-alt'];
const TEXTS = ['--color-text-1', '--color-text-2', '--color-text-3',
  '--color-green-text', '--color-red-text', '--color-amber-text', '--color-purple-text'];
/* index.css의 상태 뱃지·배너 옅은 바탕: [글자 토큰, rgba 색, 불투명도] */
const TINTS = [
  ['--color-green-text', [35, 201, 110], 0.1],
  ['--color-red-text', [240, 68, 56], 0.1],
  ['--color-amber-text', [242, 171, 40], 0.12],
  ['--color-amber-text', [242, 171, 40], 0.08],
  ['--color-amber-text', [232, 89, 12], 0.08],
];

for (const theme of ['light', 'dark']) {
  test(`${theme}: 글자 토큰은 바탕·카드·bg-alt 위 4.5:1 이상`, () => {
    const color = palette(theme);
    for (const text of TEXTS) {
      for (const bg of BACKGROUNDS) {
        const r = ratio(rgb(color(text)), rgb(color(bg)));
        assert.ok(r >= 4.5, `${text} ${color(text)} on ${bg} ${color(bg)} = ${r.toFixed(2)}`);
      }
    }
  });

  test(`${theme}: 상태 글자는 뱃지 옅은 바탕 위 4.5:1 이상`, () => {
    const color = palette(theme);
    for (const [text, tint, alpha] of TINTS) {
      for (const bg of BACKGROUNDS) {
        const r = ratio(rgb(color(text)), over(tint, alpha, rgb(color(bg))));
        assert.ok(r >= 4.5, `${text} on rgba(${tint},${alpha}) over ${bg} = ${r.toFixed(2)}`);
      }
    }
  });
}

/* 오류 배너의 다시 시도 버튼은 위험 동작이 아니므로 빨강 대신 카드 바탕 위 배너 글자색을 쓴다 */
function rule(css, selector) {
  const at = css.indexOf(`\n${selector} {`);
  assert.ok(at >= 0, `${selector} 규칙이 없다`);
  const body = css.slice(css.indexOf('{', at) + 1, css.indexOf('}', at));
  return Object.fromEntries([...body.matchAll(/([\w-]+)\s*:\s*([^;]+);/g)].map((m) => [m[1], m[2].trim()]));
}

for (const theme of ['light', 'dark']) {
  test(`${theme}: 다시 시도 버튼 글자는 버튼 바탕 위 4.5:1 이상이고 빨강을 쓰지 않는다`, () => {
    const color = palette(theme);
    const retry = rule(appCss, '.btn-retry');
    const token = (value) => /^var\((--[\w-]+)\)$/.exec(value)?.[1];
    const [bg, text] = [token(retry.background), token(retry.color)];
    assert.ok(bg && text, `.btn-retry background=${retry.background} color=${retry.color}`);
    assert.doesNotMatch(`${bg} ${text}`, /red/);
    const r = ratio(rgb(color(text)), rgb(color(bg)));
    assert.ok(r >= 4.5, `.btn-retry ${color(text)} on ${color(bg)} = ${r.toFixed(2)}`);
  });
}

/* hover는 opacity를 쓰지 않고 카드 바탕 위에 옅은 노랑을 겹치며, 글자·테두리 색은 바꾸지 않는다 */
for (const theme of ['light', 'dark']) {
  test(`${theme}: 다시 시도 버튼 hover는 opacity 없이 겹친 바탕 위 4.5:1 이상`, () => {
    const color = palette(theme);
    const retry = rule(appCss, '.btn-retry');
    const hover = rule(appCss, '.btn-retry:hover');
    assert.equal(hover.opacity, undefined, `.btn-retry:hover opacity=${hover.opacity}`);
    assert.equal(hover.color, undefined);
    assert.equal(hover.border, undefined);
    const tint = /^linear-gradient\(rgba\((\d+),\s*(\d+),\s*(\d+),\s*([\d.]+)\)/.exec(hover['background-image'] ?? '');
    assert.ok(tint, `.btn-retry:hover background-image=${hover['background-image']}`);
    const bg = /^var\((--[\w-]+)\)$/.exec(retry.background)[1];
    const text = /^var\((--[\w-]+)\)$/.exec(retry.color)[1];
    const under = over(tint.slice(1, 4).map(Number), Number(tint[4]), rgb(color(bg)));
    const r = ratio(rgb(color(text)), under);
    assert.ok(r >= 4.5, `.btn-retry:hover ${color(text)} on ${under.map(Math.round)} = ${r.toFixed(2)}`);
  });
}

test('상태색 원색과 강조색은 글자로 쓰지 않는다(큰 숫자 stat·metric 파랑만 예외)', () => {
  const uses = [...appCss.matchAll(/([^{}]+)\{([^}]*)\}/g)]
    .filter(([, , body]) => /(^|[;\s])color:\s*var\(--color-(green|red|amber|purple|primary)\)/.test(body))
    .map(([, sel]) => sel.trim().split('\n').pop().trim());
  assert.deepEqual(uses, ['.stat-color-blue', '.metric-blue']);
});

test('다크 팔레트는 공통 --mw-color-* 토큰에 잇는다', () => {
  const dark = block(appCss, ':root[data-theme="dark"]');
  for (const name of ['--color-bg-base', '--color-bg-surface', '--color-bg-alt', '--color-border',
    '--color-text-1', '--color-text-2', '--color-text-3']) {
    assert.match(dark[name], /^var\(--mw-color-[\w-]+\)$/, name);
  }
});
