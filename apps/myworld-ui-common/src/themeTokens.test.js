import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const css = readFileSync(new URL('./themeTokens.css', import.meta.url), 'utf8');

function parseBlocks(source) {
  const blocks = {};
  const pattern = /([^{}]+)\{([^{}]*)\}/g;
  for (const match of source.matchAll(pattern)) {
    const selector = match[1].replace(/\/\*[\s\S]*?\*\//g, '').trim();
    const vars = {};
    for (const decl of match[2].matchAll(/(--mw-color-[\w-]+)\s*:\s*([^;]+);/g)) {
      vars[decl[1]] = decl[2].trim();
    }
    blocks[selector] = vars;
  }
  return blocks;
}

function luminance(hex) {
  const value = hex.replace('#', '');
  const channels = [0, 2, 4].map((i) => parseInt(value.slice(i, i + 2), 16) / 255);
  const [r, g, b] = channels.map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a, b) {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

const blocks = parseBlocks(css);
const themes = {
  light: blocks[':root'],
  dark: blocks[':root[data-theme="dark"]'],
  'system dark': blocks[':root:not([data-theme])'],
};

test('라이트, 다크, 시스템 다크 블록이 모두 있다', () => {
  for (const [name, vars] of Object.entries(themes)) {
    assert.ok(vars, `${name} 블록이 없다`);
  }
});

test('시스템 다크 블록은 data-theme 다크 블록과 값이 같다', () => {
  assert.deepEqual(themes['system dark'], themes.dark);
});

test('contrast 계산이 WCAG 기준값과 맞다', () => {
  assert.equal(contrast('#ffffff', '#000000'), 21);
  assert.equal(Number(contrast('#1f6feb', '#0d1117').toFixed(2)), 4.08);
});

for (const [name, vars] of Object.entries(themes)) {
  for (const bg of ['primary', 'primary-hover', 'primary-active']) {
    test(`${name}: on-primary 대 ${bg} 대비가 4.5:1 이상이다`, () => {
      const fg = vars['--mw-color-on-primary'];
      const back = vars[`--mw-color-${bg}`];
      assert.ok(fg && back, `${name} 블록에 on-primary나 ${bg}가 없다`);
      const ratio = contrast(fg, back);
      assert.ok(ratio >= 4.5, `${fg} 대 ${back} = ${ratio.toFixed(2)}:1`);
    });
  }
  for (const token of ['warning', 'danger']) {
    for (const bg of ['bg-base', 'bg-surface', 'bg-raised']) {
      test(`${name}: ${token} 대 ${bg} 대비가 4.5:1 이상이다`, () => {
        const fg = vars[`--mw-color-${token}`];
        const back = vars[`--mw-color-${bg}`];
        assert.ok(fg && back, `${name} 블록에 ${token}나 ${bg}가 없다`);
        const ratio = contrast(fg, back);
        assert.ok(ratio >= 4.5, `${fg} 대 ${back} = ${ratio.toFixed(2)}:1`);
      });
    }
  }
  for (const bg of ['bg-base', 'bg-surface', 'bg-raised']) {
    test(`${name}: primary-text 대 ${bg} 대비가 4.5:1 이상이다`, () => {
      const fg = vars['--mw-color-primary-text'];
      const back = vars[`--mw-color-${bg}`];
      assert.ok(fg && back, `${name} 블록에 primary-text나 ${bg}가 없다`);
      const ratio = contrast(fg, back);
      assert.ok(ratio >= 4.5, `${fg} 대 ${back} = ${ratio.toFixed(2)}:1`);
    });
  }
}

for (const [name, vars] of Object.entries(themes)) {
  for (const bg of ['danger', 'danger-hover']) {
    test(`${name}: on-danger 대 ${bg} 대비가 4.5:1 이상이다`, () => {
      const fg = vars['--mw-color-on-danger'];
      const back = vars[`--mw-color-${bg}`];
      assert.ok(fg && back, `${name} 블록에 on-danger나 ${bg}가 없다`);
      const ratio = contrast(fg, back);
      assert.ok(ratio >= 4.5, `${fg} 대 ${back} = ${ratio.toFixed(2)}:1`);
    });
  }
  test(`${name}: text-muted 대 bg-raised 대비가 4.5:1 이상이다(비활성 위험 버튼)`, () => {
    const ratio = contrast(vars['--mw-color-text-muted'], vars['--mw-color-bg-raised']);
    assert.ok(ratio >= 4.5, `${ratio.toFixed(2)}:1`);
  });
}

for (const [name, vars] of Object.entries(themes)) {
  for (const bg of ['bg-base', 'bg-surface', 'bg-raised']) {
    test(`${name}: border-strong 대 ${bg} 대비가 3:1 이상이다(보조 버튼 테두리)`, () => {
      const ratio = contrast(vars['--mw-color-border-strong'], vars[`--mw-color-${bg}`]);
      assert.ok(ratio >= 3, `${ratio.toFixed(2)}:1`);
    });
    test(`${name}: text-primary 대 ${bg} 대비가 4.5:1 이상이다(보조 버튼 글자)`, () => {
      const ratio = contrast(vars['--mw-color-text-primary'], vars[`--mw-color-${bg}`]);
      assert.ok(ratio >= 4.5, `${ratio.toFixed(2)}:1`);
    });
  }
}

for (const [name, vars] of Object.entries(themes)) {
  test(`${name}: text-muted 대 bg-base 대비가 4.5:1 이상이다(입력칸 placeholder)`, () => {
    const ratio = contrast(vars['--mw-color-text-muted'], vars['--mw-color-bg-base']);
    assert.ok(ratio >= 4.5, `${ratio.toFixed(2)}:1`);
  });
  for (const bg of ['bg-base', 'bg-surface']) {
    test(`${name}: warning 대 ${bg} 대비가 3:1 이상이다(오류 입력칸 테두리)`, () => {
      const ratio = contrast(vars['--mw-color-warning'], vars[`--mw-color-${bg}`]);
      assert.ok(ratio >= 3, `${ratio.toFixed(2)}:1`);
    });
  }
  test(`${name}: text-secondary 대 bg-surface 대비가 4.5:1 이상이다(입력칸 라벨·안내)`, () => {
    const ratio = contrast(vars['--mw-color-text-secondary'], vars['--mw-color-bg-surface']);
    assert.ok(ratio >= 4.5, `${ratio.toFixed(2)}:1`);
  });
}
