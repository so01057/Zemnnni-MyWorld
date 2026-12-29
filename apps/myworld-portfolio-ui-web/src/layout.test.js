import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

/* 좁은 폰과 글자를 키운 폰에서 화면 밖으로 나가지 않는지 본다(T-102) */
const css = readFileSync(new URL('./index.css', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8');

test('새 포트폴리오 버튼은 "+"만 남아도 이름이 있고, 글자는 헤더의 남은 폭으로 숨긴다', () => {
  const button = /<button className="btn-primary btn-create"[\s\S]*?<\/button>/.exec(app)?.[0];
  assert.ok(button, '버튼이 없다');
  assert.match(button, /aria-label="새 포트폴리오"/);
  assert.match(button, /title="새 포트폴리오"/);
  assert.match(button, />\s*\+<span className="btn-create-text"> 새 포트폴리오<\/span>/);
  const query = /@container \(max-width: calc\((\d+)px \+ ([\d.]+)em\)\) or \(\(min-width: (\d+)px\) and \(max-width: (\d+)em\)\) \{([\s\S]*?)\n\}/.exec(css.replace(/\r\n/g, '\n'));
  assert.ok(query, '@container 규칙이 없다');
  assert.match(query[5], /\.btn-create-text \{ display: none; \}/);
  assert.match(query[5], /\.btn-create \{ min-width: var\(--header-hit-size\); min-height: var\(--header-hit-size\); \}/);
  assert.ok(Number(query[4]) * 16 < Number(query[3]), '둘째 조건은 글자 100%에서 걸리지 않는다');
  assert.ok(Number(query[4]) * 32 >= 733, '둘째 조건은 글자 200%에서 눕힌 폰 721px을 덮는다');
  const limit = (fontSize) => Number(query[1]) + Number(query[2]) * fontSize;
  assert.ok(limit(16) >= 320 && limit(16) < 360, `글자 100%의 경계 ${limit(16)}px`);
  assert.ok(limit(32) >= 441, `글자 200%의 경계 ${limit(32)}px`);
});

test('종료일 지우기 버튼은 누를 곳이 44px 이상이다', () => {
  assert.match(app, /className="btn-link btn-clear-date"/);
  assert.match(css, /\.btn-clear-date \{[^}]*min-height: var\(--hit-size\)/);
  assert.match(css, /--hit-size:\s*44px;/);
});

test('격자 칸의 최소 폭은 화면보다 넓어지지 않는다', () => {
  assert.match(css, /\.portfolio-grid \{[^}]*minmax\(min\(320px, 100%\), 1fr\)/);
  assert.match(css, /\.modal-dates \{[^}]*minmax\(min\(100%, max\(180px, 60px \+ 6rem\)\), 1fr\)/);
});

test('버튼 줄은 좁으면 줄을 바꾸고, 가로 넘침을 숨겨서 덮지 않는다', () => {
  for (const selector of ['.card-actions', '.detail-footer']) {
    const at = css.search(new RegExp(`(^|\\n)\\${selector} \\{`));
    assert.ok(at >= 0, `${selector} 블록이 없다`);
    assert.match(css.slice(at, css.indexOf('}', at)), /flex-wrap:\s*wrap/, selector);
  }
  assert.doesNotMatch(css, /(body|\.app-layout|\.app-main) \{[^}]*overflow-x:\s*(hidden|clip)/);
});
