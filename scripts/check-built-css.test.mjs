/* 빌드 CSS 검사(scripts/check-built-css.mjs)의 시험. 빌드하지 않고 ui-common 소스로 빌드 결과를 꾸민다. */
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const src = join(here, '..', 'apps', 'myworld-ui-common', 'src');
const read = (name) => readFileSync(join(src, name), 'utf8');
const sheets = readdirSync(src).filter((f) => f.endsWith('.css'));

/* 앱 하나의 빌드 결과를 꾸며 검사를 돌린다: { status, stderr } */
function check(js, css) {
  const out = mkdtempSync(join(tmpdir(), 'built-css-'));
  try {
    mkdirSync(join(out, 'fake-app', 'assets'), { recursive: true });
    writeFileSync(join(out, 'fake-app', 'assets', 'index.js'), js);
    writeFileSync(join(out, 'fake-app', 'assets', 'index.css'), css);
    return spawnSync(process.execPath, [join(here, 'check-built-css.mjs'), out], { encoding: 'utf8' });
  } finally {
    rmSync(out, { recursive: true, force: true });
  }
}

test('authorizedImage.css 가 통째로 빠진 빌드는 떨어진다', () => {
  const { status, stderr } = check(read('AuthorizedImage.jsx'), read('themeTokens.css'));
  assert.equal(status, 1, stderr);
  assert.match(stderr, /fake-app: .*authorizedImage\.css/);
});

test('CSS 가 들어 있는 빌드는 통과한다', () => {
  const { status, stderr } = check(read('AuthorizedImage.jsx'), `${read('authorizedImage.css')}\n${read('themeTokens.css')}`);
  assert.equal(status, 0, stderr);
});

test('ui-common 을 다 쓰는 빌드에서 CSS 를 하나씩 빼면 빠진 그 파일로 떨어진다', () => {
  const js = readdirSync(src).filter((f) => /\.jsx?$/.test(f) && !f.includes('.test.')).map(read).join('\n');
  for (const gone of sheets) {
    const { status, stderr } = check(js, sheets.filter((f) => f !== gone).map(read).join('\n'));
    assert.equal(status, 1, `${gone}: ${stderr}`);
    assert.ok(stderr.includes(`: ${gone} (`), `${gone}: ${stderr}`);
  }
});
