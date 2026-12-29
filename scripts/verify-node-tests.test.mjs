/* scripts/verify.sh 가 desktop 단계에서 쓰는 run_node_tests 의 시험. 임시 폴더에 지어낸 시험 파일을 두고 함수만 꺼내 돌린다. */
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const HEAD = "const { test } = require('node:test');\n";
const PASS = (name) => `test('${name}', () => {});\n`;

/* files 를 임시 폴더에 두고 run_node_tests 를 돌린다: { status, stdout, stderr } */
function run(files) {
  const dir = mkdtempSync(join(tmpdir(), 'verify-node-tests-'));
  try {
    for (const [file, text] of Object.entries(files)) {
      mkdirSync(dirname(join(dir, file)), { recursive: true });
      writeFileSync(join(dir, file), text);
    }
    const script = `eval "$(sed -n '/^run_node_tests() {$/,/^}$/p' scripts/verify.sh)"\nrun_node_tests "$1"`;
    const env = { ...process.env };
    delete env.NODE_TEST_CONTEXT;
    return spawnSync('bash', ['-c', script, 'bash', dir.replaceAll('\\', '/')], { cwd: root, env, encoding: 'utf8' });
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

test('선언한 시험이 모두 통과하면 그 수를 찍는다', () => {
  const { status, stdout, stderr } = run({ 'src/a.test.js': HEAD + PASS('a1') + PASS('a2'), 'src/lib/b.test.js': HEAD + PASS('b1') });
  assert.equal(status, 0, stderr);
  assert.match(stdout, /ok \(시험 3개\)/);
});

test('파일 하나가 시험 전에 끝나면 다른 파일이 통과해도 떨어진다', () => {
  const { status, stderr } = run({ 'src/a.test.js': HEAD + PASS('a1') + PASS('a2'), 'src/b.test.js': `process.exit(0);\n${HEAD}${PASS('b1')}${PASS('b2')}` });
  assert.equal(status, 1, stderr);
  assert.match(stderr, /선언한 시험은 4개인데 2개만 통과했다/);
});

test('주석 안의 test( 는 선언한 시험으로 세지 않는다', () => {
  const comments = "/*\ntest('c1', () => {});\n  it('c2', () => {});\n*/\n// test('c3', () => {});\n  // it('c4', () => {});\n/**\n * test('c5', () => {});\n */\nconst text = 'test(';\n";
  const { status, stdout, stderr } = run({ 'src/a.test.js': HEAD + comments + PASS('a1') + PASS('a2') });
  assert.equal(status, 0, stderr);
  assert.match(stdout, /ok \(시험 2개\)/);
});

test('건너뛴 시험은 선언한 수에 들어가고, 건너뛴 것으로 세어 하한을 채운다', () => {
  const skips = "test('s1', { skip: true }, () => {});\ntest.skip('s2', () => {});\ntest.todo('s3');\ntest('s4', (t) => { t.skip(); });\n";
  const { status, stdout, stderr } = run({ 'src/a.test.js': HEAD + PASS('a1') + skips });
  assert.equal(status, 0, stderr);
  assert.match(stdout, /ok \(시험 1개, 건너뜀 4개\)/);
});

test('건너뛴 시험이 있어도 시험 전에 끝난 파일은 잡는다', () => {
  const { status, stderr } = run({ 'src/a.test.js': `${HEAD}${PASS('a1')}test.skip('a2', () => {});\n`, 'src/b.test.js': `process.exit(0);\n${HEAD}${PASS('b1')}` });
  assert.equal(status, 1, stderr);
  assert.match(stderr, /선언한 시험은 3개인데 1개만 통과했다\(건너뜀 1개\)/);
});

test('건너뛴 시험뿐이면 떨어진다', () => {
  assert.match(run({ 'src/a.test.js': `${HEAD}test.skip('a1', () => {});\n` }).stderr, /통과한 시험이 없다/);
});

test('떨어진 시험, 시험 없는 파일, 시험 파일이 없는 폴더는 떨어진다', () => {
  assert.equal(run({ 'src/a.test.js': `${HEAD}test('a1', () => { throw new Error('fake'); });\n` }).status, 1);
  assert.match(run({ 'src/a.test.js': 'module.exports = 1;\n' }).stderr, /통과한 시험이 없다/);
  assert.match(run({ 'src/a.js': 'module.exports = 1;\n' }).stderr, /시험 파일\(\*\.test\.js\)이 없다/);
});
