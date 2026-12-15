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

test('index.html <head>에 공통 THEME_BOOT_SCRIPT가 스타일과 번들보다 먼저 그대로 들어 있다', () => {
  const head = html.slice(0, html.indexOf('</head>'));
  const at = head.indexOf(`<script>${THEME_BOOT_SCRIPT}</script>`);
  assert.ok(at >= 0, 'ui-common의 THEME_BOOT_SCRIPT와 다르다. index.html을 다시 맞춘다');
  assert.ok(at < head.indexOf('<link'), '스타일시트보다 앞에 둔다');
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

test('첫 칠하기: 저장소가 막혀도 시스템 설정으로 data-theme을 붙인다', () => {
  assert.deepEqual(bootWith({ cached: 'DARK', systemDark: false, storageBlocked: true }), { theme: 'light', colorScheme: 'light' });
  assert.deepEqual(bootWith({ systemDark: true, storageBlocked: true }), { theme: 'dark', colorScheme: 'dark' });
});

test('다크 값은 data-theme 블록에만 있고, 앱은 공통 훅과 컨트롤을 쓴다', () => {
  const css = read('./index.css');
  assert.doesNotMatch(css, /prefers-color-scheme/, '테마는 훅이 붙이는 data-theme만 따른다');
  assert.match(css, /:root\[data-theme="dark"\]/);
  const app = read('./App.jsx');
  assert.doesNotMatch(app, /darkModeYn|onToggleDarkMode/);
  assert.match(app, /useThemePreference\(\{ accessToken, api \}\)/);
  assert.match(app, /<ThemeModeControl /);
});
