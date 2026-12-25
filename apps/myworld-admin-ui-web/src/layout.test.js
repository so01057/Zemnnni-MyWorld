import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

/* index.css의 격자가 폰 폭에서 화면 밖으로 나가지 않는지 본다.
   minmax(360px, 1fr)처럼 최소 폭을 값만으로 쓰면 그보다 좁은 화면에서 칸이 360px로 남아 본문이 가로로 넘친다(T-67) */
const css = readFileSync(new URL('./index.css', import.meta.url), 'utf8');

test('auto-fit·auto-fill 격자의 최소 폭은 min(값, 100%)다', () => {
  const grids = [...css.matchAll(/grid-template-columns:\s*repeat\(\s*auto-(?:fit|fill)\s*,\s*minmax\(([^;]+);/g)].map((m) => m[1]);
  assert.ok(grids.length >= 5, `격자 ${grids.length}개만 찾았다`);
  for (const grid of grids) {
    assert.match(grid, /^min\(\s*\d+px\s*,\s*100%\s*\)\s*,/, `minmax(${grid}`);
  }
});

test('가로 넘침을 overflow-x: hidden으로 덮지 않는다', () => {
  assert.doesNotMatch(css, /overflow-x:\s*(hidden|clip)/);
});

test('패널 줄(이름 + 상태·버튼)은 좁으면 줄을 바꾼다', () => {
  for (const selector of ['.health-panel', '.health-status-row']) {
    const at = css.indexOf(`${selector} {`);
    assert.ok(at >= 0, `${selector} 블록이 없다`);
    assert.match(css.slice(at, css.indexOf('}', at)), /flex-wrap:\s*wrap/, selector);
  }
});
