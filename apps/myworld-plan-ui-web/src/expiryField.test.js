/*
 * 기프티콘 만료일 칸. 비우면 값 없이, 덜 적으면 글자를 두고 경고하며 옛 값을 보내지 않는다. 실제 창을 DOM 없이 돌린다.
 */
import { afterEach, beforeEach, test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { elementsIn, mountHooks } from '../../myworld-ui-common/src/testing/mountHooks.js';

const here = dirname(fileURLToPath(import.meta.url));
let loaded;
const load = () => (loaded ??= (async () => {
  const out = await build({
    stdin: {
      /* 포털은 DOM이 있어야 한다. 시험에서는 내용만 그린다 */
      contents: "import React from 'react'; import ExpiryField from './ExpiryField.jsx'; import GifticonEdit from './GifticonEdit.jsx'; export { React, ExpiryField, GifticonEdit };",
      resolveDir: here, loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    plugins: [{ name: 'fake-portal', setup: (b) => {
      b.onResolve({ filter: /^react-dom$/ }, () => ({ path: 'react-dom', namespace: 'fake' }));
      b.onLoad({ filter: /.*/, namespace: 'fake' }, () => ({ contents: 'export const createPortal = (node) => node; export const flushSync = (run) => run(); export default { createPortal, flushSync };' }));
    } }],
    alias: { react: dirname(createRequire(import.meta.url).resolve('react/package.json')) },
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'plan-expiry-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
})());

beforeEach(() => {
  globalThis.window = Object.assign(new EventTarget(), { location: { search: '', pathname: '/' }, history: { state: null, replaceState() {}, pushState() {} }, setTimeout: (...args) => setTimeout(...args), clearTimeout: (id) => clearTimeout(id) });
  globalThis.document = Object.assign(new EventTarget(), { querySelector: () => null, getElementById: () => null, body: {} });
});
afterEach(() => { delete globalThis.window; delete globalThis.document; });

const picker = (view) => elementsIn(view.result).find((el) => el.props && 'onIncomplete' in el.props)?.props;

test('다 적으면 날짜를, 모두 지우면 null을, 덜 적으면 앞 날짜와 함께 partial을 알린다', async () => {
  const { React, ExpiryField } = await load();
  React.useId = () => 'id';
  const told = [];
  const view = mountHooks(React, () => ExpiryField({ id: 'x', label: '만료일', day: '2099-12-31', state: 'full', onChange: (...args) => told.push(args) }));
  await view.settle();
  picker(view).onChange(new Date(2099, 0, 2));
  picker(view).onChange(null);
  picker(view).onIncomplete();
  assert.deepEqual(told, [['2099-01-02', 'full'], [null, 'empty'], ['2099-12-31', 'partial']]);
});

test('고치기 창은 만료일을 덜 적은 채로는 저장하지 않고, 모두 지우면 null을 보낸다', async () => {
  const { React, ExpiryField, GifticonEdit } = await load();
  React.useId = () => 'id';
  const saved = [];
  const view = mountHooks(React, () => GifticonEdit({ gifticon: { id: 'FAKE', title: '지어낸 이름', expireDate: '2099-12-31' }, onSave: async (edits) => { saved.push(edits); return null; }, onClose() {} }));
  await view.settle();
  const field = () => elementsIn(view.result).find((el) => el.type === ExpiryField).props;
  const submit = async () => { await elementsIn(view.result).find((el) => el.type === 'form').props.onSubmit({ preventDefault() {} }); await view.settle(); };
  field().onChange('2099-12-31', 'partial');
  await view.settle();
  await submit();
  assert.deepEqual(saved, []);
  field().onChange(null, 'empty');
  await view.settle();
  await submit();
  assert.deepEqual(saved, [{ expireDate: null }]);
});

test('값이 꼭 있어야 하는 날짜 칸은 null을 받지 않는다(칸이 마지막 값으로 되돌아온다)', () => {
  const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8');
  assert.match(app, /onChange=\{\(d\) => d && setDate\(/);
  for (const key of ['startDt', 'endDt']) assert.ok(app.includes(`onChange={(date) => date && set('${key}',`), key);
  /* 반복 종료일은 비울 수 있고, 저장할 때 "반복 종료일을 지정하거나…"로 막는다 */
  assert.match(app, /onChange=\{\(date\) => set\('recurrenceUntil', dateToString\(date, 'date'\)\)\}/);
});
