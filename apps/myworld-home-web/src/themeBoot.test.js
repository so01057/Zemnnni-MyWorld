import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { THEME_BOOT_SCRIPT } from '../../myworld-ui-common/src/themeMode.js';

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8');
const html = read('../index.html');

/* index.html의 첫 인라인 스크립트를 가짜 브라우저에서 돌려 <html>에 붙는 값을 본다 */
function bootWith({ cached, systemDark, storageBlocked = false }) {
  const script = /<script>([\s\S]*?)<\/script>/.exec(html)[1];
  const attrs = {};
  const style = {};
  const window = { matchMedia: (q) => ({ matches: q === '(prefers-color-scheme: dark)' && systemDark }) };
  const localStorage = {
    getItem: (key) => {
      if (storageBlocked) throw new Error('SecurityError');
      return key === 'mwThemeMode' ? cached ?? null : null;
    },
  };
  const document = { documentElement: { setAttribute: (k, v) => { attrs[k] = v; }, style } };
  new Function('window', 'localStorage', 'document', script)(window, localStorage, document);
  return { theme: attrs['data-theme'], colorScheme: style.colorScheme };
}

test('index.html <head>에 공통 THEME_BOOT_SCRIPT가 다른 <link>와 번들보다 먼저 그대로 들어 있다', () => {
  const head = html.slice(0, html.indexOf('</head>'));
  const at = head.indexOf(`<script>${THEME_BOOT_SCRIPT}</script>`);
  assert.ok(at >= 0, 'ui-common의 THEME_BOOT_SCRIPT와 다르다. index.html을 다시 맞춘다');
  assert.ok(at < head.indexOf('<link'), '<link>보다 앞에 둔다');
});

test('첫 칠하기: 캐시가 없으면 시스템 설정을 따른다', () => {
  assert.deepEqual(bootWith({ systemDark: true }), { theme: 'dark', colorScheme: 'dark' });
  assert.deepEqual(bootWith({ systemDark: false }), { theme: 'light', colorScheme: 'light' });
});

test('첫 칠하기: 캐시된 LIGHT/DARK는 시스템 설정보다 앞선다', () => {
  assert.deepEqual(bootWith({ cached: 'LIGHT', systemDark: true }), { theme: 'light', colorScheme: 'light' });
  assert.deepEqual(bootWith({ cached: 'DARK', systemDark: false }), { theme: 'dark', colorScheme: 'dark' });
  assert.deepEqual(bootWith({ cached: 'SYSTEM', systemDark: true }), { theme: 'dark', colorScheme: 'dark' });
});

test('첫 칠하기: 저장소가 막혀도 시스템 설정으로 칠한다', () => {
  assert.deepEqual(bootWith({ storageBlocked: true, systemDark: true }), { theme: 'dark', colorScheme: 'dark' });
  assert.deepEqual(bootWith({ storageBlocked: true, systemDark: false }), { theme: 'light', colorScheme: 'light' });
});

test('다크 색은 prefers-color-scheme가 아니라 data-theme를 따른다', () => {
  const css = read('./index.css');
  assert.doesNotMatch(css, /prefers-color-scheme/);
  assert.match(css, /\[data-theme="dark"\]/);
  assert.match(css, /--color-text-3:\s*var\(--mw-color-text-muted\)/);
});

test('앱은 자기 다크 상태나 matchMedia 대신 공통 훅, 컨트롤, 헤더를 쓴다', () => {
  const header = read('./SiteHeader.jsx');
  for (const page of [read('./App.jsx'), read('./developer/DeveloperPage.jsx')]) {
    assert.doesNotMatch(page + header, /darkMode|matchMedia|darkModeYn/);
    assert.match(page, /useAuthSession\(/);
    assert.match(page, /useThemePreference\(\{ accessToken: session\.accessToken, api: session\.api \}\)/);
    assert.match(page, /<SiteHeader session=\{session\} theme=\{theme\}/);
  }
  assert.match(header, /<AppHeader/);
  assert.match(header, /moreChildren=\{<ThemeModeControl /);
});

test('홈은 로그인을 강제하지 않고, 로그인한 경우에만 개발자 센터와 로그아웃을 moreActions로 넘긴다', () => {
  const app = read('./App.jsx');
  assert.doesNotMatch(app, /redirectToLogin|loginPageUrl/);
  assert.match(app, /actions=\{\[DEVELOPER_ACTION\]\}/);
  assert.match(read('./SiteHeader.jsx'), /moreActions=\{session\.isLoggedIn \? \[\.\.\.actions, \{ key: 'logout'[^\]]*\] : \[\]\}/);
});
