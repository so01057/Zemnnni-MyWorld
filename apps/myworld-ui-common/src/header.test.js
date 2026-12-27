import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { handleMoreMenuKey } from './moreMenu.js';
import { ACCENT_COLOR_PRESETS, resolveAccentColor } from './theme.js';

const css = readFileSync(new URL('./header.css', import.meta.url), 'utf8')
  .replace(/\/\*[\s\S]*?\*\//g, '');

function oneSpace(text) {
  return text.trim().replace(/\s+/g, ' ');
}

function rule(selector) {
  const wanted = oneSpace(selector);
  for (const match of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    if (oneSpace(match[1]) === wanted) return match[2];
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

test('더보기 메뉴의 진행 중(aria-disabled) 버튼은 흐리게 하지 않고 글자와 윤곽선을 --mw-color-text-muted로 그린다', () => {
  const body = rule('.header-more-dropdown > button[aria-disabled="true"]');
  assert.ok(body, 'aria-disabled 규칙이 없다');
  assert.doesNotMatch(body, /opacity/);
  assert.match(body, /[^-]color:\s*var\(--mw-color-text-muted\)/);
  assert.match(rule('.header-more-dropdown > button[aria-disabled="true"]:focus-visible'), /outline-color:\s*var\(--mw-color-text-muted\)/);
  const danger = css.indexOf('button.header-more-danger');
  assert.ok(danger >= 0 && danger < css.indexOf('button[aria-disabled="true"]'), '위험 동작 색이 진행 중 색을 덮는다');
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

test('떠 있는 머리(.app-header)는 sticky이고 바탕을 bg-surface로 칠해 스크롤한 본문 글을 가린다', () => {
  const body = rule('.app-header');
  assert.ok(body, '.app-header 규칙이 없다');
  assert.match(body, /position:\s*sticky/);
  assert.match(body, /background:\s*var\(--color-bg-surface,\s*var\(--mw-color-bg-surface\)\)/);
});

test('header.css의 앱 색 토큰(--color-*)은 모두 공통 토큰(--mw-color-*)으로 대체값을 가진다', () => {
  const uses = [...css.matchAll(/var\(--color-[a-z0-9-]+(\)|,\s*var\(--mw-color-[a-z0-9-]+\)\))/g)];
  assert.ok(uses.length > 0, 'header.css에 --color-* 쓰임이 없다');
  for (const [use, tail] of uses) assert.notEqual(tail, ')', `대체값 없는 토큰: ${use}`);
  const tokens = readFileSync(new URL('./themeTokens.css', import.meta.url), 'utf8');
  const blocks = tokens.split(/:root\[data-theme="dark"\]/);
  for (const [, name] of css.matchAll(/var\((--mw-color-[a-z0-9-]+)/g)) {
    assert.match(blocks[0], new RegExp(`${name}:`), `밝은 테마에 ${name}이 없다`);
    assert.match(blocks[1], new RegExp(`${name}:`), `어두운 테마에 ${name}이 없다`);
  }
});

test('Header는 themeTokens.css를 불러와 --mw-color-* 대체값이 어느 앱에서나 정의되게 한다', () => {
  const jsx = readFileSync(new URL('./Header.jsx', import.meta.url), 'utf8');
  assert.match(jsx, /import '\.\/themeTokens\.css';/);
});

function hexRgb(hex) {
  const n = parseInt(hex.replace('#', ''), 16);
  return [(n >> 16) & 0xff, (n >> 8) & 0xff, n & 0xff];
}

function luminance(rgb) {
  const [r, g, b] = rgb.map((v) => {
    const c = v / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a, b) {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

function themeToken(block, name) {
  return block.match(new RegExp(`${name}:\\s*(#[0-9a-fA-F]{6})`))?.[1];
}

test('제품 이름표(.brand-tag)는 글자가 본문 보조색이고 바탕은 테마 색을 옅게 섞어, 테마 색이 무엇이든 라이트·다크에서 4.5:1 이상이다', () => {
  const body = rule('.brand-tag');
  assert.ok(body, '.brand-tag 규칙이 없다');
  assert.match(body, /[^-]color:\s*var\(--color-text-2,\s*var\(--mw-color-text-secondary\)\)/);
  const mix = body.match(/background:\s*color-mix\(in srgb,\s*var\(--color-primary,\s*var\(--mw-color-primary\)\)\s*(\d+)%,\s*transparent\)/);
  assert.ok(mix, '바탕이 테마 색 토큰을 섞은 값이 아니다');
  assert.doesNotMatch(body, /rgba?\(|#[0-9a-fA-F]{3,8}\b/);
  const ratio = Number(mix[1]) / 100;

  const tokens = readFileSync(new URL('./themeTokens.css', import.meta.url), 'utf8');
  const [light, dark] = tokens.split(/:root\[data-theme="dark"\]/);
  const accents = [...ACCENT_COLOR_PRESETS, '#000000', '#ffffff', '#ffff00', '#00ffff', '#ff00ff'];
  for (const [mode, block] of [['light', light], ['dark', dark]]) {
    const text = hexRgb(themeToken(block, '--mw-color-text-secondary'));
    const surface = hexRgb(themeToken(block, '--mw-color-bg-surface'));
    for (const accent of [...accents, themeToken(block, '--mw-color-primary')]) {
      const primary = hexRgb(resolveAccentColor(accent, mode === 'dark'));
      const bg = surface.map((v, i) => Math.round(v * (1 - ratio) + primary[i] * ratio));
      const got = contrast(text, bg);
      assert.ok(got >= 4.5, `${mode} ${accent}: ${got.toFixed(2)}:1`);
    }
  }
});

test('헤더 아이콘 버튼은 보이는 크기 32px에 누를 곳 44px이고, 이웃 누를 곳이 겹치지 않게 간격을 둔다', () => {
  const header = rule('.app-header');
  const btn = Number(header.match(/--header-btn-size:\s*(\d+)px/)?.[1]);
  const hit = Number(header.match(/--header-hit-size:\s*(\d+)px/)?.[1]);
  assert.equal(btn, 32);
  assert.ok(hit >= 44, `누를 곳이 ${hit}px이다`);
  for (const selector of ['.app-header-icon-btn', '.svc-menu-btn']) {
    const body = rule(selector);
    assert.match(body, /position:\s*relative/, selector);
    assert.match(body, /width:\s*var\(--header-btn-size,/, selector);
    assert.match(body, /height:\s*var\(--header-btn-size,/, selector);
  }
  assert.match(rule('.app-header .myworld-onboarding-trigger'), /position:\s*relative/);
  const area = rule('.app-header-icon-btn::before,\n.svc-menu-btn::before,\n.app-header .myworld-onboarding-trigger::before');
  assert.ok(area, '누를 곳 ::before 규칙이 없다');
  assert.match(area, /width:\s*var\(--header-hit-size,/);
  assert.match(area, /height:\s*var\(--header-hit-size,/);
  assert.match(area, /transform:\s*translate\(-50%,\s*-50%\)/);
  for (const selector of ['.header-controls', '.header-more-children']) {
    assert.match(rule(selector), /gap:\s*max\(8px,\s*calc\(var\(--header-hit-size\) - var\(--header-btn-size\)\)\)/, selector);
  }
  assert.match(css, /@media \(max-width: 720px\) \{\s*\.app-header \{ --header-btn-size: var\(--header-hit-size\); \}\s*\}/);
  assert.match(rule('.app-header-icon-btn:focus-visible,\n.svc-menu-btn:focus-visible,\n.svc-menu-item:focus-visible'), /outline:\s*2px solid/);
});

test('헤더 탭(.nav-tab)은 보이는 모양을 두고 누를 곳을 44px로 넓히며, 스크롤 영역이 그것을 자르지 않는다', () => {
  const tab = rule('.nav-tab::before');
  assert.ok(tab, '.nav-tab::before 규칙이 없다');
  assert.match(tab, /height:\s*var\(--header-hit-size,/);
  assert.match(rule('.nav-tab'), /position:\s*relative/);
  const tabs = rule('.header-nav-tabs');
  const pad = Number(tabs.match(/padding:\s*(\d+)px\s+\d+px/)?.[1]);
  const pull = Number(tabs.match(/margin:\s*-(\d+)px\s+0/)?.[1]);
  /* 보이는 탭 줄은 그대로다: 늘린 padding에서 음수 margin을 빼면 전의 3px이다 */
  assert.equal(pad - pull, 3);
  /* 글자 100%의 낮은 탭(28px)도 누를 곳이 스크롤 영역 안에 든다 */
  assert.ok(28 + pad * 2 >= 44, `스크롤 영역이 ${28 + pad * 2}px이다`);
  assert.match(rule('.header-center:has(> .header-nav-tabs)'), /border:\s*1px solid/);
  const jsx = readFileSync(new URL('./Header.jsx', import.meta.url), 'utf8');
  assert.match(jsx, /<div className="header-center">\{center\}<\/div>/);
});

test('로고 글자는 line-height 1이라 글자를 200%로 키워도 32px 칸에서 위아래로 잘리지 않는다', () => {
  const body = rule('.brand-logo');
  assert.match(body, /line-height:\s*1;/);
  const size = Number(body.match(/font-size:\s*([\d.]+)rem/)[1]);
  assert.ok(size * 16 * 2 <= 32, `200%에서 줄 상자가 ${size * 32}px이다`);
});
