/*
 * 토스 키를 저장한 뒤의 확인. 실제 BrokerKeyDialog를 esbuild로 묶어 DOM 없이 돌리고, 가짜 서버의 답을 시험이 정한다.
 * 키와 계좌 값은 모두 지어낸 짧은 글자다.
 */
import { afterEach, beforeEach, mock, test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { elementsIn, mountHooks, textOf } from '../../../myworld-ui-common/src/testing/mountHooks.js';
import { KEY_CHECKING, KEY_REJECTED, KEY_UNCONFIRMED } from './brokerKeyForm.js';
import { KEY_CHECK_TIMEOUT_MS, checkKey } from './keyCheck.js';

const here = dirname(fileURLToPath(import.meta.url));
const reactDir = dirname(createRequire(import.meta.url).resolve('react/package.json'));

let loaded;
const load = () => (loaded ??= (async () => {
  const out = await build({
    stdin: {
      contents: "import * as React from 'react'; import BrokerKeyDialog from './BrokerKeyDialog.jsx'; export { React, BrokerKeyDialog };",
      resolveDir: here, loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    alias: { react: reactDir },
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'invest-key-dialog-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
})());

beforeEach(() => mock.timers.enable({ apis: ['setTimeout'] }));
afterEach(() => mock.timers.reset());

const ACCOUNT = { accountSeq: '1', name: '종합매매', tail: '0001' };
const REJECTED = Object.assign(new Error('거절'), { status: 422, code: 'INV025' });
const UNAVAILABLE = Object.assign(new Error('장애'), { status: 502, code: 'INV017' });

/* 창을 열어 둔 사람. reads는 계좌 목록 요청이고 시험이 ok·fail로 답한다 */
async function openDialog({ keys = [] } = {}) {
  const { React, BrokerKeyDialog } = await load();
  const reads = [];
  const puts = [];
  const investApi = {
    createBrokerKey: async (body) => ({ id: 'K1', brokerCode: 'TOSS', nickname: body.nickname }),
    updateBrokerKey: async (id, body) => { puts.push([id, body]); return { id, brokerCode: 'TOSS', nickname: body.nickname }; },
    listBrokerKeyAccounts: (id, { signal }) => new Promise((resolve, reject) => {
      reads.push({ id, signal, ok: (list = [ACCOUNT]) => resolve(list), fail: reject });
    }),
  };
  /* 실행기에는 창 닫기(unmount)가 없어, 창이 떠 있는 동안 한 번만 도는 effect의 뒷정리를 모아 두었다가 부른다 */
  const slot = React.__SECRET_INTERNALS_DO_NOT_USE_OR_YOU_WILL_BE_FIRED.ReactCurrentDispatcher;
  const cleanups = [];
  const view = mountHooks(React, () => {
    const hooks = slot.current;
    slot.current = { ...hooks, useEffect: (run, deps) => hooks.useEffect(deps?.length === 0 ? () => { cleanups.push(run()); } : run, deps) };
    return BrokerKeyDialog({ keys, investApi, onClose() {}, onChanged() {} });
  });
  const all = () => elementsIn(view.result);
  const act = async (run) => { run(); await view.settle(); };
  const button = (text) => all().find((el) => el.type === 'button' && textOf(el) === text);
  await view.settle();
  return {
    reads, puts, act, button,
    close: () => act(() => cleanups.forEach((run) => run?.())),
    find: (className) => all().find((el) => el.props?.className === className),
    text: () => all().filter((el) => ['p', 'h3'].includes(el.type)).map(textOf).filter(Boolean),
    alerts: () => all().filter((el) => typeof el.type === 'function' && el.type.name.startsWith('Alert')).map(textOf),
    busy: () => all().find((el) => el.props?.title === '토스증권 API 키 관리').props.busy,
    type: (label, value) => act(() => all().find((el) => el.props?.label === label).props.children({}).props.onChange({ target: { value } })),
    submit: () => act(() => { all().find((el) => el.type === 'form').props.onSubmit({ preventDefault() {} }); }),
    press: (text) => act(() => button(text).props.onClick()),
  };
}

async function registered(error) {
  const dialog = await openDialog();
  await dialog.type('계좌 명칭', '지어낸 키');
  await dialog.type('App Key', 'made-up');
  await dialog.type('App Secret', 'made-up');
  await dialog.submit();
  if (error) await dialog.act(() => dialog.reads[0].fail(error));
  return dialog;
}

test('저장한 순간부터 확인 중에도 창을 닫을 수 있고, 확인하는 중이라고 알린다', async () => {
  const dialog = await registered();
  assert.equal(dialog.busy(), false);
  assert.ok(dialog.text().includes(KEY_CHECKING));
  await dialog.act(() => dialog.reads[0].ok());
  assert.ok(!dialog.text().includes(KEY_CHECKING));
  assert.ok(dialog.text().includes('키를 등록했습니다.'));
  assert.deepEqual(dialog.alerts(), []);
});

test('거절(INV025)과 그 밖의 실패는 다른 글이다', async () => {
  assert.deepEqual((await registered(REJECTED)).alerts(), [KEY_REJECTED]);
  assert.deepEqual((await registered(UNAVAILABLE)).alerts(), [KEY_UNCONFIRMED]);
});

test('확인은 15초에 끊고 지금은 확인하지 못했다고 알린다. 늦게 온 결과는 화면을 바꾸지 않는다', async () => {
  const dialog = await registered();
  await dialog.act(() => mock.timers.tick(KEY_CHECK_TIMEOUT_MS - 1));
  assert.deepEqual(dialog.alerts(), []);
  await dialog.act(() => mock.timers.tick(1));
  assert.equal(KEY_CHECK_TIMEOUT_MS, 15_000);
  assert.equal(dialog.reads[0].signal.aborted, true);
  assert.deepEqual(dialog.alerts(), [KEY_UNCONFIRMED]);
  await dialog.act(() => dialog.reads[0].ok());
  assert.deepEqual(dialog.alerts(), [KEY_UNCONFIRMED]);
});

test('확인 안 된 키를 빈 칸으로 저장하면 다시 확인한다: 성공하면 경고를 지운다', async () => {
  const dialog = await registered(REJECTED);
  await dialog.submit();
  assert.equal(dialog.reads.length, 2);
  assert.equal(dialog.puts[0][1].appKey, '');
  await dialog.act(() => dialog.reads[1].ok());
  assert.deepEqual(dialog.alerts(), []);
  assert.ok(dialog.text().includes('키를 확인했어요.'));
});

test('확인 안 된 키를 빈 칸으로 저장했는데 또 실패하면 경고를 두고, 바꾼 명칭은 저장됐다고 알린다', async () => {
  const dialog = await registered(REJECTED);
  await dialog.type('계좌 명칭', '새 명칭');
  await dialog.submit();
  await dialog.act(() => dialog.reads[1].fail(UNAVAILABLE));
  /* 앞서 거절된 키라는 것은 그대로다 */
  assert.deepEqual(dialog.alerts(), [KEY_REJECTED]);
  assert.ok(dialog.text().includes('명칭은 저장했어요. 키는 아직 확인하지 못했어요.'));
  assert.ok(!dialog.text().includes('키를 고쳤습니다.'));
});

test('"다시 확인"은 적은 값을 보내지 않고 같은 확인을 한다. 성공해도 적던 값은 남는다', async () => {
  const dialog = await registered(UNAVAILABLE);
  await dialog.type('계좌 명칭', '적던 명칭');
  await dialog.press('다시 확인');
  assert.equal(dialog.puts.length, 0);
  assert.equal(dialog.reads.length, 2);
  await dialog.press('다시 확인');
  assert.equal(dialog.reads.length, 2, '확인하는 중에는 또 부르지 않는다');
  await dialog.act(() => dialog.reads[1].fail(UNAVAILABLE));
  assert.ok(dialog.text().includes('이번에도 확인하지 못했어요.'));
  await dialog.press('다시 확인');
  await dialog.act(() => dialog.reads[2].ok());
  assert.deepEqual(dialog.alerts(), []);
  assert.equal(dialog.button('다시 확인'), undefined);
  assert.ok(dialog.text().includes('키를 확인했어요.'));
  assert.ok(dialog.text().includes('키 고치기'));
});

test('확인된 키의 명칭만 바꾸면 토스를 부르지 않는다', async () => {
  const dialog = await openDialog({ keys: [{ id: 'K9', brokerCode: 'TOSS', supported: true, nickname: '지어낸 키' }] });
  await dialog.press('고치기');
  await dialog.act(() => dialog.reads[0].ok());
  await dialog.type('계좌 명칭', '새 명칭');
  await dialog.submit();
  assert.equal(dialog.puts.length, 1);
  assert.equal(dialog.reads.length, 1);
  assert.ok(dialog.text().includes('키를 고쳤습니다.'));
});

test('확인하는 사이 다른 키로 옮기면 그 확인을 끊고, 늦은 결과가 화면을 바꾸지 않는다', async () => {
  const dialog = await registered();
  await dialog.press('취소');
  assert.equal(dialog.reads[0].signal.aborted, true);
  const before = dialog.text();
  await dialog.act(() => dialog.reads[0].fail(REJECTED));
  assert.deepEqual(dialog.text(), before);
  assert.deepEqual(dialog.alerts(), []);
});

test('창을 닫으면(부른 쪽이 끊으면) 요청도 끊고 stale로 끝난다', async () => {
  const closing = new AbortController();
  let seen;
  const checking = checkKey((signal) => { seen = signal; return new Promise(() => {}); }, { signal: closing.signal });
  closing.abort();
  assert.deepEqual(await checking, { stale: true });
  assert.equal(seen.aborted, true);
  assert.deepEqual(await checkKey(() => assert.fail('부르지 않는다'), { signal: closing.signal }), { stale: true });
});

test('창을 닫으면 확인하던 요청을 끊고, 늦은 결과가 화면을 바꾸지 않는다', async () => {
  const dialog = await registered();
  assert.equal(dialog.reads[0].signal.aborted, false);
  await dialog.close();
  assert.equal(dialog.reads[0].signal.aborted, true);
  const before = dialog.text();
  await dialog.act(() => dialog.reads[0].fail(REJECTED));
  assert.deepEqual(dialog.text(), before);
  assert.deepEqual(dialog.alerts(), []);
});

test('"다시 확인"이 또 실패하면 경고와 결과 글을 묶은 칸을 보이게 옮긴다. 움직임 줄이기면 바로 옮긴다', async () => {
  const dialog = await registered(UNAVAILABLE);
  const scrolls = [];
  dialog.find('bk-check').ref.current = { scrollIntoView: (options) => scrolls.push(options) };
  const again = async (at) => {
    await dialog.press('다시 확인');
    await dialog.act(() => dialog.reads[at].fail(UNAVAILABLE));
  };
  try {
    await again(1);
    assert.deepEqual(scrolls, [{ block: 'nearest', behavior: 'smooth' }]);
    assert.match(textOf(dialog.find('bk-check')), /다시 확인이번에도 확인하지 못했어요\./);
    globalThis.matchMedia = (query) => ({ matches: query.includes('prefers-reduced-motion') });
    await again(2);
    assert.deepEqual(scrolls[1], { block: 'nearest', behavior: 'auto' });
  } finally { delete globalThis.matchMedia; }
});
