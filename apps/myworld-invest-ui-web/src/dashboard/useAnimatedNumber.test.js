/* 숫자를 세어 올리는 훅. 실제 훅을 묶어 작은 실행기로 돌리고, 그리기 시계(requestAnimationFrame)는 손으로 돌린다 */
import { afterEach, test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { mountHooks } from '../../../myworld-ui-common/src/testing/mountHooks.js';

const here = dirname(fileURLToPath(import.meta.url));
const reactDir = dirname(createRequire(import.meta.url).resolve('react/package.json'));

let loaded;
const load = () => (loaded ??= (async () => {
  const out = await build({
    stdin: { contents: "import * as React from 'react'; export { React }; export { useAnimatedNumber } from './useAnimatedNumber.js';", resolveDir: here, loader: 'js' },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    alias: { react: reactDir },
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'invest-animated-number-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
})());

const realNow = performance.now;
afterEach(() => {
  performance.now = realNow;
  for (const name of ['matchMedia', 'requestAnimationFrame', 'cancelAnimationFrame']) delete globalThis[name];
});

async function shown(first, { reduced = false, options } = {}) {
  const { React, useAnimatedNumber } = await load();
  let time = 0;
  let frames = new Map();
  let seq = 0;
  performance.now = () => time;
  globalThis.matchMedia = (query) => ({ matches: reduced && query.includes('prefers-reduced-motion') });
  globalThis.requestAnimationFrame = (run) => { seq += 1; frames.set(seq, run); return seq; };
  globalThis.cancelAnimationFrame = (id) => frames.delete(id);
  let target = first;
  const seen = [];
  const view = mountHooks(React, () => { const value = useAnimatedNumber(target, options); seen.push(value); return value; });
  await view.settle();
  return {
    seen,
    value: () => view.result,
    waiting: () => frames.size,
    async to(next) { seen.length = 0; target = next; await view.settle(); },
    async frame(ms) {
      time += ms;
      const due = [...frames.values()];
      frames = new Map();
      due.forEach((run) => run(time));
      await view.settle();
    },
  };
}

test('옛 값에서 세어 올라가 정확히 새 값에서 멈춘다', async () => {
  const number = await shown(1000);
  await number.to(2000.37);
  await number.frame(200);
  assert.ok(number.value() > 1000 && number.value() < 2000.37, String(number.value()));
  await number.frame(449);
  assert.notEqual(number.value(), 2000.37);
  await number.frame(1);
  assert.equal(number.value(), 2000.37);
  assert.equal(number.waiting(), 0);
});

test('세는 중에 값이 또 바뀌면 보이던 값에서 이어 세고 마지막 값에서 멈춘다', async () => {
  const number = await shown(0);
  await number.to(100);
  await number.frame(300);
  const middle = number.value();
  await number.to(50);
  assert.equal(number.value(), middle);
  assert.equal(number.waiting(), 1);
  await number.frame(650);
  assert.equal(number.value(), 50);
});

test('움직임 줄이기를 켰으면 중간 값 없이 바로 새 값이다', async () => {
  const number = await shown(1000, { reduced: true });
  await number.to(2000);
  assert.equal(number.value(), 2000);
  assert.deepEqual([...new Set(number.seen)], [1000, 2000]);
  assert.equal(number.waiting(), 0);
});

test('실시간 시세로 바뀌는 중(animate: false)이면 누구에게나 바로 새 값이고 옛 값도 다시 그리지 않는다', async () => {
  const number = await shown(1000, { options: { animate: false } });
  await number.to(2000);
  assert.deepEqual([...new Set(number.seen)], [2000]);
  assert.equal(number.waiting(), 0);
});

test('값이 없으면(null) 세지 않고, 없던 값이 생기면 바로 보인다', async () => {
  const number = await shown(1000);
  await number.to(null);
  assert.equal(number.value(), null);
  await number.to(500);
  assert.equal(number.value(), 500);
  assert.equal(number.waiting(), 0);
});
