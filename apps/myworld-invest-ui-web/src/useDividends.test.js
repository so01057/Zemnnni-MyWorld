/*
 * 배당 계산기에 직접 넣은 값이 어떤 순서로 옮겨지고 고쳐져도 사라지지 않는지. 실제 훅을 작은 실행기로 돌리고,
 * 한 저장소를 나눠 쓰는 탭 여럿과 늦게 오는 답을 흉내 낸다. 값은 모두 지어낸 것이다.
 */
import { afterEach, test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import React from 'react';
import { mountHooks } from '../../myworld-ui-common/src/testing/mountHooks.js';
import { DIVIDEND_KEY } from './userPrefs.js';
import { useDividends } from './useDividends.js';
import { clearUserStorage } from '@myworld/ui-common/userStorage';

const A = `${DIVIDEND_KEY}:user-a`;
const B = `${DIVIDEND_KEY}:user-b`;
const entry = (dps) => ({ dps, frequency: 'MONTHLY' });
const MANUAL_ROW = '000003_MANUAL:지어낸 일반';
const THREE = { '000001_key-a': entry('100'), '000002_key-a': entry('200'), [MANUAL_ROW]: entry('300') };
const HOLDINGS = [{ stockCode: '000003', accountLabel: '지어낸 일반' }];
const ownKeysOf = (owner, ids = ['key-a']) => ({ owner, ids });
const NOT_YET = { owner: null, ids: [] };

afterEach(() => { delete globalThis.window; });

/* 탭 여럿이 나눠 쓰는 저장소. 한 탭이 쓰면 다른 탭에 storage 이벤트가 쌓이고, deliver()가 전한다 */
function browser(initial = {}) {
  const data = new Map(Object.entries(initial).map(([key, value]) => [key, JSON.stringify(value)]));
  const tabs = [];
  let active = null;
  const box = { full: false };
  const announce = (key) => tabs.forEach((tab) => { if (tab !== active) tab.events.push({ key }); });
  const localStorage = {
    getItem: (key) => data.get(key) ?? null,
    setItem(key, value) {
      if (box.full) throw new Error('quota');
      data.set(key, value);
      announce(key);
    },
    removeItem(key) { data.delete(key); announce(key); },
  };

  box.read = (key) => JSON.parse(data.get(key) ?? 'null');
  box.write = (key, value) => data.set(key, JSON.stringify(value));
  box.open = async (key, ownKeys = ownKeysOf(key)) => {
    const listeners = new Set();
    const tab = { events: [], reads: [], props: { key, ownKeys } };
    const win = {
      localStorage,
      addEventListener: (type, run) => { if (type === 'storage') listeners.add(run); },
      removeEventListener: (type, run) => listeners.delete(run),
    };
    /* 직접 입력 보유 종목 읽기. 답은 시험이 reads[i]로 준다 */
    const listManualHoldings = () => new Promise((resolve, reject) => {
      tab.reads.push({ answer: () => resolve(HOLDINGS), fail: () => reject(new Error('made up')) });
    });
    const Dividends = () => useDividends(tab.props.key, tab.props.ownKeys, listManualHoldings);
    const view = mountHooks(React, Dividends);
    tab.act = async (run) => {
      active = tab;
      globalThis.window = win;
      run?.();
      await view.settle();
    };
    tab.rows = () => view.result[0];
    tab.change = (row, field, value) => tab.act(() => view.result[1](row, field, value));
    tab.deliver = () => tab.act(() => tab.events.splice(0).forEach((e) => listeners.forEach((run) => run(e))));
    tabs.push(tab);
    await tab.act();
    return tab;
  };
  return box;
}

const EDITED = { ...THREE, '000001_key-a': entry('111') };

test('옮긴 값이 바로 화면에 나온다', async () => {
  const box = browser({ [DIVIDEND_KEY]: THREE });
  const tab = await box.open(A);
  assert.deepEqual(tab.rows(), {});
  await tab.act(() => tab.reads[0].answer());
  assert.deepEqual(tab.rows(), THREE);
  assert.deepEqual(box.read(A), THREE);
  assert.equal(box.read(DIVIDEND_KEY), null);
});

test('옮기는 사이 키 목록을 다시 받아도(갱신 주기 바꾸기) 옮긴 값이 화면에 나오고, 한 칸을 고쳐도 나머지가 남는다', async () => {
  for (const second of ['answer', 'fail']) {
    for (const order of [[0, 1], [1, 0]]) {
      const box = browser({ [DIVIDEND_KEY]: THREE });
      const tab = await box.open(A);
      await tab.act(() => { tab.props.ownKeys = ownKeysOf(A); });
      assert.equal(tab.reads.length, 2);
      for (const i of order) await tab.act(() => tab.reads[i][i === 0 ? 'answer' : second]());
      const name = `두 번째 답 ${second}, 순서 ${order}`;
      assert.deepEqual(tab.rows(), THREE, name);
      await tab.change('000001_key-a', 'dps', '111');
      assert.deepEqual(box.read(A), EDITED, name);
    }
  }
});

test('키 목록을 못 받은 탭: 다른 탭이 옮긴 값이 전해지면 화면에 나온다', async () => {
  const box = browser({ [DIVIDEND_KEY]: THREE });
  const waiting = await box.open(A, NOT_YET);
  const other = await box.open(A);
  await other.act(() => other.reads[0].answer());
  assert.deepEqual(waiting.rows(), {});
  await waiting.deliver();
  assert.deepEqual(waiting.rows(), THREE);
});

test('다른 탭이 옮긴 것을 모르는 채 한 칸을 고쳐도 나머지 줄이 남고, 고친 뒤 화면에도 나온다', async () => {
  const box = browser({ [DIVIDEND_KEY]: THREE });
  const waiting = await box.open(A, NOT_YET);
  const other = await box.open(A);
  await other.act(() => other.reads[0].answer());
  await waiting.change('000001_key-a', 'dps', '111');
  assert.deepEqual(box.read(A), EDITED);
  assert.deepEqual(waiting.rows(), EDITED);
});

test('탭 셋을 함께 열어도 모두 옮긴 값을 보이고, 어느 탭에서 고쳐도 세 줄이 남는다', async () => {
  for (let editing = 0; editing < 3; editing += 1) {
    const box = browser({ [DIVIDEND_KEY]: THREE });
    const tabs = [await box.open(A), await box.open(A), await box.open(A)];
    /* storage 이벤트를 전하지 않아도 저마다 내 자리를 다시 읽는다 */
    for (const tab of tabs) await tab.act(() => tab.reads[0].answer());
    for (const tab of tabs) assert.deepEqual(tab.rows(), THREE);
    await tabs[editing].change('000001_key-a', 'dps', '111');
    assert.deepEqual(box.read(A), EDITED);
    for (const tab of tabs) await tab.deliver();
    for (const tab of tabs) assert.deepEqual(tab.rows(), EDITED);
  }
});

test('화면이 모르는 줄이 있을 때: 고치기, 지우기, 새로 넣기 모두 그 줄을 건드리지 않는다', async () => {
  const box = browser({ [A]: { '000001_key-a': entry('100') } });
  const tab = await box.open(A);
  box.write(A, THREE);
  await tab.change('000001_key-a', 'dps', '111');
  assert.deepEqual(box.read(A), EDITED);

  box.write(A, { ...EDITED, '000009_key-a': entry('900') });
  await tab.change('000001_key-a', 'dps', '');
  assert.deepEqual(box.read(A), { ...THREE, '000001_key-a': entry(''), '000009_key-a': entry('900') });

  box.write(A, THREE);
  await tab.change('000004_key-a', 'dps', '4');
  assert.deepEqual(box.read(A)['000004_key-a'], { dps: '4', frequency: 'QUARTERLY' });
  assert.deepEqual(box.read(A)[MANUAL_ROW], THREE[MANUAL_ROW]);
});

test('화면에 빈칸으로 보이는 줄의 주기만 고쳐도, 다른 탭이 넣은 배당금은 남는다', async () => {
  const box = browser();
  const tab = await box.open(A);
  box.write(A, THREE);
  await tab.change('000002_key-a', 'frequency', 'ANNUAL');
  assert.deepEqual(box.read(A)['000002_key-a'], { dps: '200', frequency: 'ANNUAL' });
});

test('쓰지 못하면 화면이 고친 칸을 모두 들고 있다가, 다시 쓸 수 있을 때 함께 쓴다', async () => {
  const box = browser({ [A]: THREE });
  const tab = await box.open(A);
  box.full = true;
  await tab.change('000001_key-a', 'dps', '111');
  await tab.change('000002_key-a', 'dps', '222');
  const both = { ...EDITED, '000002_key-a': entry('222') };
  assert.deepEqual(tab.rows(), both);
  assert.deepEqual(box.read(A), THREE);
  box.full = false;
  await tab.change(MANUAL_ROW, 'dps', '333');
  assert.deepEqual(box.read(A), { ...both, [MANUAL_ROW]: entry('333') });
});

test('내 자리에 쓰지 못하면 옛 값은 화면에 보이고 옛 자리에도 남는다', async () => {
  const box = browser({ [DIVIDEND_KEY]: THREE });
  box.full = true;
  const tab = await box.open(A);
  await tab.act(() => tab.reads[0].answer());
  assert.deepEqual(tab.rows(), THREE);
  assert.deepEqual(box.read(DIVIDEND_KEY), THREE);
  assert.equal(box.read(A), null);
});

test('옮기는 사이 사용자가 바뀌면 앞 사람의 값은 그 사람 자리로만 가고 다음 사람 화면에 나오지 않는다', async () => {
  const box = browser({ [DIVIDEND_KEY]: THREE, [B]: { '000008_key-b': entry('8') } });
  const tab = await box.open(A);
  await tab.act(() => { Object.assign(tab.props, { key: B, ownKeys: NOT_YET }); });
  await tab.act(() => tab.reads[0].answer());
  assert.deepEqual(tab.rows(), { '000008_key-b': entry('8') });
  assert.deepEqual(box.read(A), THREE);
  await tab.change('000008_key-b', 'dps', '88');
  assert.deepEqual(box.read(B), { '000008_key-b': entry('88') });
  assert.deepEqual(box.read(A), THREE);
});

test('앞 사람의 키 목록이 아직 남아 있는 동안에는 다음 사람의 자리로 옛 값을 옮기지 않는다', async () => {
  const box = browser({ [DIVIDEND_KEY]: { '000001_key-a': entry('100') } });
  const tab = await box.open(B, ownKeysOf(A));
  assert.deepEqual(tab.rows(), {});
  assert.equal(box.read(B), null);
  assert.deepEqual(box.read(DIVIDEND_KEY), { '000001_key-a': entry('100') });
  /* 내 키 목록이 오면 그때 가린다 */
  await tab.act(() => { tab.props.ownKeys = ownKeysOf(B, ['key-b']); });
  assert.equal(box.read(B), null);
});

test('화면 연결: App은 이 훅의 값과 고치기를 배당 계산기에 넘기고, 계산기는 고친 칸만 알린다', () => {
  const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8');
  const app = read('./App.jsx');
  assert.match(app, /const \[dividendData, changeDividend\]\s*= useDividends\(dividendKey, ownKeys, investApi\.listManualHoldings\);/);
  assert.match(app, /dividendData=\{dividendData\}\s*onDividendChange=\{changeDividend\}/);
  const calculator = read('./dashboard/DividendCalculator.jsx');
  for (const field of ['dps', 'frequency']) assert.ok(calculator.includes(`onDividendChange(key, '${field}', e.target.value)`), field);
});

/* 값을 지운 것은 페이지 끝까지 남으므로 이 파일의 다른 시험이 쓰지 않는 사용자로 본다 */
test('탈퇴해 지운 뒤 늦게 온 직접 입력 답이 옛 값을 내 자리에 다시 쓰지 않는다', async () => {
    const key = `${DIVIDEND_KEY}:user-gone`;
    const store = browser({ [DIVIDEND_KEY]: THREE });
    const tab = await store.open(key);
    assert.equal(tab.reads.length, 1);
    clearUserStorage('user-gone', {});
    await tab.act(() => tab.reads[0].answer());
    assert.equal(store.read(key), null);
    assert.deepEqual(store.read(DIVIDEND_KEY), THREE);
});
