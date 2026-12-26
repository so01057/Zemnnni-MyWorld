/* 훅 순서 검사(scripts/lint-hooks.mjs)의 시험. eslint 가 있어야 해서 bash scripts/verify.sh lint 의 훅 검사 단계가 돌린다. */
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { checkHooks } from './lint-hooks.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const CONFIG = readFileSync(join(here, '..', 'eslint.config.mjs'), 'utf8')
  .replace("'eslint-plugin-react-hooks'", JSON.stringify(import.meta.resolve('eslint-plugin-react-hooks')));
const GOOD = 'export function A() { useRef(0); return null; }\n';
const BAD = 'export function A({ off }) { if (off) return null; useRef(0); return null; }\n';

async function run(files, config = CONFIG) {
  const root = mkdtempSync(join(tmpdir(), 'lint-hooks-'));
  try {
    execFileSync('git', ['init', '-q'], { cwd: root });
    for (const [file, text] of Object.entries({ '.gitignore': 'apps/*/dist/\n', 'eslint.config.mjs': config, 'apps/a/src/A.jsx': GOOD, 'apps/b/src/b.js': GOOD, ...files })) {
      mkdirSync(dirname(join(root, file)), { recursive: true });
      writeFileSync(join(root, file), text);
    }
    return await checkHooks({ root });
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
}

test('설정의 플러그인 주소를 바꿔 넣었다', () => {
  assert.ok(CONFIG.includes(pathToFileURL(join(here, '..', 'node_modules')).href), CONFIG);
});

test('맞는 코드는 통과하고, 빌드 결과(apps/<앱>/dist)는 보지 않는다', async () => {
  assert.deepEqual(await run({ 'apps/a/dist/out.js': BAD, 'apps/a/scripts/tool.mjs': 'export const x = 1;\n' }), []);
});

test('js, jsx, mjs, cjs 와 이름이 dist 인 소스 폴더의 틀린 코드를 잡는다', async () => {
  for (const file of ['apps/a/src/X.js', 'apps/a/src/X.jsx', 'apps/a/src/X.mjs', 'apps/a/src/X.cjs', 'apps/a/src/dist/X.jsx', 'apps/new/X.jsx']) {
    const problems = await run({ [file]: BAD });
    assert.equal(problems.length, 1, `${file}: ${problems.join('\n')}`);
    assert.match(problems[0], new RegExp(`^${file}:.*rules-of-hooks`));
  }
});

test('eslint-disable 주석과 앱 폴더의 설정은 듣지 않는다', async () => {
  assert.equal((await run({ 'apps/a/src/X.jsx': `/* eslint-disable */\n${BAD}`, 'apps/a/eslint.config.mjs': 'export default [];\n' })).length, 1);
});

test('TypeScript 소스가 생기면 떨어진다', async () => {
  for (const file of ['apps/a/src/X.ts', 'apps/a/src/X.tsx', 'apps/a/src/X.mts']) assert.match((await run({ [file]: GOOD })).join('\n'), /TypeScript/, file);
});

test('검사가 앱 하나라도 놓치면 떨어진다', async () => {
  assert.match((await run({}, CONFIG.replace("'apps/**/*.{", "'apps/a/**/*.{"))).join('\n'), /^apps\/b\/.*잡지 못했다/);
  assert.match((await run({}, CONFIG.replace("'error'", "'warn'"))).join('\n'), /잡지 못했다/);
});

test('파일 하나라도 검사에서 빠지면 떨어진다', async () => {
  const problems = await run({ 'apps/a/src/skip/X.jsx': BAD }, CONFIG.replace("ignores: ['", "ignores: ['**/skip/**', '"));
  assert.equal(problems.length, 1);
  assert.match(problems[0], /^apps\/a\/src\/skip\/X\.jsx: 훅 검사가 보지 않는/);
});
