import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { handleMoreMenuKey } from './moreMenu.js';

const css = readFileSync(new URL('./header.css', import.meta.url), 'utf8')
  .replace(/\/\*[\s\S]*?\*\//g, '');

function rule(selector) {
  for (const match of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    if (match[1].trim() === selector) return match[2];
  }
  return null;
}

test('더보기 메뉴 글자 버튼은 높이 44px 이상이고 글자가 세로 가운데에 온다', () => {
  const body = rule('.header-more-dropdown > button');
  assert.ok(body, '.header-more-dropdown > button 규칙이 없다');
  assert.match(body, /min-height:\s*44px/);
  assert.match(body, /display:\s*flex/);
  assert.match(body, /align-items:\s*center/);
});

test('더보기 메뉴 글자 버튼은 키보드 포커스를 2px 윤곽선으로 보인다', () => {
  const body = rule('.header-more-dropdown > button:focus-visible');
  assert.ok(body, ':focus-visible 규칙이 없다');
  assert.match(body, /outline:\s*2px solid/);
});

test('더보기 메뉴 위험 동작 버튼은 --mw-color-danger 토큰으로 글자색을 정한다', () => {
  const body = rule('.header-more-dropdown > button.header-more-danger');
  assert.ok(body, '.header-more-danger 규칙이 없다');
  assert.match(body, /color:\s*var\(--mw-color-danger/);
  assert.doesNotMatch(body.replace(/var\([^)]*\)/g, ''), /color:\s*#/);
  assert.equal(rule('[data-theme="dark"] .header-more-dropdown > button.header-more-danger'), null);
});

test('Header의 모든 <button>은 type="button"이라 폼 안에서도 제출하지 않는다', () => {
  const jsx = readFileSync(new URL('./Header.jsx', import.meta.url), 'utf8');
  const buttons = [...jsx.matchAll(/<button\b(?:=>|[^>])*>/g)].map((m) => m[0]);
  assert.ok(buttons.length >= 4, `button이 ${buttons.length}개뿐이다`);
  for (const tag of buttons) assert.match(tag, /type="button"/, tag);
});

test('더보기 메뉴가 열린 동안 Escape면 닫고 포커스를 더보기 버튼으로 돌린다', () => {
  const calls = [];
  const deps = { close: () => calls.push('close'), focusButton: () => calls.push('focus') };
  assert.equal(handleMoreMenuKey({ key: 'Escape' }, deps), true);
  assert.deepEqual(calls, ['close', 'focus']);
  assert.equal(handleMoreMenuKey({ key: 'Escape', isComposing: true }, deps), false);
  assert.equal(handleMoreMenuKey({ key: 'Enter' }, deps), false);
  assert.deepEqual(calls, ['close', 'focus']);
});

test('Header는 열린 더보기 메뉴에서 Escape를 handleMoreMenuKey로 처리하고, 더보기 버튼에 aria-expanded·aria-controls를 준다', () => {
  const jsx = readFileSync(new URL('./Header.jsx', import.meta.url), 'utf8');
  assert.match(jsx, /handleMoreMenuKey\(e, \{ close: closeMore, focusButton: \(\) => moreBtnRef\.current\?\.focus\(\) \}\)/);
  const moreBtn = jsx.match(/<button\b(?:=>|[^>])*header-more-btn(?:=>|[^>])*>/)?.[0];
  assert.ok(moreBtn, '더보기 버튼이 없다');
  assert.match(moreBtn, /ref=\{moreBtnRef\}/);
  assert.match(moreBtn, /aria-expanded=\{moreOpen\}/);
  assert.match(moreBtn, /aria-controls=\{moreOpen \? moreMenuId : undefined\}/);
  assert.match(jsx, /<div id=\{moreMenuId\} className=\{`header-more-dropdown/);
});

test('ui-common의 모든 <button>은 type 속성을 가진다', () => {
  const dir = new URL('./', import.meta.url);
  for (const file of readdirSync(dir).filter((f) => f.endsWith('.jsx'))) {
    const jsx = readFileSync(new URL(file, dir), 'utf8');
    for (const [tag] of jsx.matchAll(/<button\b(?:=>|[^>])*>/g)) {
      assert.match(tag, /\btype="(button|submit)"/, `${file}: ${tag}`);
    }
  }
});
