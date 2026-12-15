import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { THEME_BOOT_SCRIPT } from '../../myworld-ui-common/src/themeMode.js';

const html = readFileSync(new URL('../index.html', import.meta.url), 'utf8');

test('index.html의 첫 칠하기 스크립트가 ui-common THEME_BOOT_SCRIPT와 같다', () => {
  assert.ok(html.includes(`<script>${THEME_BOOT_SCRIPT}</script>`));
});

test('첫 칠하기 스크립트가 스타일시트보다 먼저 온다', () => {
  assert.ok(html.indexOf(THEME_BOOT_SCRIPT) < html.indexOf('rel="stylesheet"'));
});
