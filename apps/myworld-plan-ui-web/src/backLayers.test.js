import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createBackLayers } from './backLayers.js';

/* 브라우저 기록 흉내. back·forward의 popstate와 setTimeout은 flush()에서 순서대로 온다 */
function fakeWindow(entries = [{ page: 'before' }, { page: 'app' }]) {
  let at = entries.length - 1;
  const queue = [];
  const on = {};
  const go = (by) => queue.push(() => { if (entries[at + by]) { at += by; on.popstate(); } });
  const win = {
    history: {
      get state() { return entries[at]; },
      pushState(state) { entries.splice(at + 1, Infinity, state); at += 1; },
      go,
    },
    setTimeout: (run) => queue.push(run),
    addEventListener: (name, run) => { on[name] = run; },
  };
  const flush = () => { while (queue.length) queue.shift()(); };
  return { win, flush, on, back: () => { go(-1); flush(); }, forward: () => { go(1); flush(); }, entries, page: () => (entries[at].planBackLayer ? 'layer' : entries[at].page) };
}

test('뒤로 가기 한 번에 창만 닫히고, 다음 뒤로 가기는 앞 페이지로 간다', () => {
  const b = fakeWindow();
  let closed = 0;
  const release = createBackLayers(b.win).open(() => { closed += 1; });
  b.flush();
  assert.equal(b.page(), 'layer');
  b.back();
  release();
  b.flush();
  assert.deepEqual([closed, b.page()], [1, 'app']);
  b.back();
  assert.equal(b.page(), 'before');
});

test('다른 길로 닫으면 쌓은 칸을 되돌린다. 앞으로 가기로 빈 칸에 가도 돌아온다', () => {
  const b = fakeWindow();
  const release = createBackLayers(b.win).open(() => assert.fail('닫은 창에 알리지 않는다'));
  b.flush();
  release();
  b.flush();
  assert.equal(b.page(), 'app');
  b.forward();
  assert.equal(b.page(), 'app');
  b.back();
  assert.equal(b.page(), 'before');
});

test('닫지 않고 두면(false) 칸을 다시 쌓아 다음 뒤로 가기에도 알린다', () => {
  const b = fakeWindow();
  let asked = 0;
  createBackLayers(b.win).open(() => { asked += 1; return false; });
  b.flush();
  b.back();
  b.back();
  assert.deepEqual([asked, b.page(), b.entries.length], [2, 'layer', 4]);
});

test('겹친 창은 맨 위부터 하나씩 닫히고 칸은 창 수만큼 늘지 않는다', () => {
  const b = fakeWindow();
  const layers = createBackLayers(b.win);
  const closed = [];
  layers.open(() => { closed.push('아래'); });
  layers.open(() => { closed.push('위'); });
  b.flush();
  assert.equal(b.entries.length, 4);
  b.back();
  assert.deepEqual([closed, b.page()], [['위'], 'layer']);
  b.back();
  assert.deepEqual([closed, b.page()], [['위', '아래'], 'app']);
});

test('닫자마자 다시 열어도(StrictMode 포함) 기록이 어긋나지 않는다', () => {
  const b = fakeWindow();
  const layers = createBackLayers(b.win);
  layers.open(() => {})();
  const release = layers.open(() => {});
  b.flush();
  assert.deepEqual([b.page(), b.entries.length], ['layer', 4]);
  release();
  b.win.setTimeout(() => layers.open(() => {})); /* 되돌아가는 중에 연다 */
  b.flush();
  assert.deepEqual([b.page(), b.entries.length], ['layer', 4]);
});

test('창을 띄운 채 새로고침해 남은 칸은 되돌린다', () => {
  const b = fakeWindow([{ page: 'before' }, { page: 'app' }, { planBackLayer: 1 }, { planBackLayer: 2 }]);
  createBackLayers(b.win);
  b.flush();
  assert.equal(b.page(), 'app');
});

test('다른 페이지로 떠나기 직전에 포기하면 되돌아가지 않는다', () => {
  const b = fakeWindow();
  const layers = createBackLayers(b.win);
  const release = layers.open(() => {});
  b.flush();
  release();
  layers.abandon();
  b.flush();
  assert.equal(b.page(), 'layer');
});

test('창이 남은 뒤 이어진 뒤로 가기는 새로 쌓지 않은 칸으로 받는다. 누르면 줄어든 칸을 채운다', () => {
  const b = fakeWindow();
  const pushes = [];
  const { pushState } = b.win.history;
  b.win.history.pushState = (state) => { pushes.push(state.planBackLayer); pushState(state); };
  let step = 0;
  createBackLayers(b.win).open(() => { step += 1; return step === 3; });
  b.flush();
  b.back();
  assert.deepEqual([step, pushes], [1, [1, 2]], '누르지 않은 채로는 쌓지 않는다');
  b.on.keydown({ key: 'Escape' });
  assert.deepEqual(pushes, [1, 2]);
  b.on.pointerup({});
  assert.deepEqual(pushes, [1, 2, 2]);
  b.back();
  b.back();
  b.flush();
  assert.deepEqual([step, b.page()], [3, 'app']);
  b.back();
  assert.equal(b.page(), 'before');
});

test('한꺼번에 온 뒤로 가기 두 번도 창에 하나씩 알린다', () => {
  const b = fakeWindow();
  let step = 0;
  createBackLayers(b.win).open(() => { step += 1; return step === 2; });
  b.flush();
  b.win.history.go(-1);
  b.win.history.go(-1);
  b.flush();
  assert.deepEqual([step, b.page()], [2, 'app']);
});
