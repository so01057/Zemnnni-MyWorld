import { afterEach, beforeEach, test } from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import { createApiClient } from '../../myworld-ui-common/src/api/client.js';
import { mountHooks } from '../../myworld-ui-common/src/testing/mountHooks.js';
import { REREAD_DELAY_MS } from './settingsStore.js';
import { usePlanSettings } from './usePlanSettings.js';

const STORED = { showHolidaysYn: 'Y', showAnniversariesYn: 'Y', showPeriodYn: 'Y', defaultCycleLength: null, historyCycleCount: null, notificationTime: '09:00:00' };
const REQUEST = 'http://localhost:8080/api/v1/plan/settings';

beforeEach(() => { globalThis.window = new EventTarget(); });
afterEach(() => { delete globalThis.window; });

const reply = (status, body) => ({ ok: status < 400, status, headers: { get: (name) => (name === 'Content-Type' ? 'application/json' : null) }, json: async () => body });
const unanswered = ({ signal }) => new Promise((_, reject) => { signal.addEventListener('abort', () => reject(signal.reason)); });
/* 사람과 이름만 담은 지어낸 토큰 */
const tokenOf = (sub, name) => `h.${Buffer.from(JSON.stringify({ sub, name })).toString('base64url')}.s`;
const nameOf = (options) => JSON.parse(Buffer.from(options.headers.Authorization.split('.')[1], 'base64url')).name;

/*
 * 실제 훅을 실제 공용 클라이언트로 돌리고 fetch만 지어낸다. save는 PATCH, load는 GET에 답한다. 안 주면 보낸 칸을 저장한 답과 저장된 설정이다.
 * page.saves에는 PATCH가 [토큰 이름, 본문, keepalive]로, page.loads에는 GET을 보낸 토큰 이름이 보낸 차례대로 쌓인다.
 * page.renew는 401 뒤 새 토큰을 받는 일이다. 20초 시계가 시험 뒤에 남지 않게 시험용 시계를 쓴다
 */
async function open(t, { save, load } = {}) {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const page = { token: tokenOf('me', 'one'), userId: 'me', saves: [], loads: [], signals: [], notices: [], renew: async () => null };
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    assert.equal(url, REQUEST);
    if (options.method === 'GET') {
      page.loads.push(nameOf(options));
      return load ? load(options) : reply(200, { data: STORED });
    }
    const body = JSON.parse(options.body);
    page.saves.push([nameOf(options), body, options.keepalive]);
    page.signals.push(options.signal);
    return save ? save(options) : reply(200, { data: { ...STORED, ...body } });
  });
  const client = createApiClient({
    baseUrl: 'http://localhost:8080/api/v1/plan', getAccessToken: () => page.token, refreshAccessToken: () => page.renew(), onAuthFailed: () => { page.token = ''; page.userId = ''; },
  });
  const onSaveFailed = (text) => page.notices.push(text);
  page.view = mountHooks(React, () => usePlanSettings({ api: client.request, accessToken: page.token, userId: page.userId, onSaveFailed }));
  page.change = async (...edits) => {
    edits.forEach((edit) => page.view.result.changeSetting(edit));
    await page.view.settle();
  };
  page.fire = async (type, props) => {
    window.dispatchEvent(Object.assign(new Event(type), props));
    await page.view.settle();
  };
  page.pass = async (ms) => {
    t.mock.timers.tick(ms);
    await page.view.settle();
  };
  await page.view.settle();
  return page;
}

test('바꾼 칸을 저마다 keepalive로 보내고, pagehide에서 남은 것을 모아 그 자리에서 한 번 보낸다', async (t) => {
  const page = await open(t, { save: unanswered });
  await page.fire('pagehide');
  assert.equal(page.saves.length, 0);

  await page.change({ showHolidays: false }, { showPeriod: false });
  assert.deepEqual([page.view.result.settings.showHolidays, page.view.result.settings.showPeriod], [false, false]);
  window.dispatchEvent(new Event('pagehide'));
  assert.deepEqual(page.saves, [
    ['one', { showHolidaysYn: 'N' }, true], ['one', { showPeriodYn: 'N' }, true], ['one', { showHolidaysYn: 'N', showPeriodYn: 'N' }, true],
  ], 'pagehide가 끝나기 전에 나가야 한다');
});

test('토큰이 바뀌면 확인되지 않은 바꿈을 새 토큰으로 바로 보내고 다시 읽으며, 앞서 걸어 둔 것은 걷혀 떠날 때와 돌아올 때 한 번씩만 보낸다', async (t) => {
  const page = await open(t, { save: unanswered });
  await page.change({ showPeriod: false });
  page.token = tokenOf('me', 'two');
  await page.view.settle();
  assert.deepEqual(page.loads, ['one', 'two']);
  assert.deepEqual(page.saves.slice(1), [['two', { showPeriodYn: 'N' }, true]]);
  assert.equal(page.view.result.settings.showPeriod, false, '아직 확인되지 않은 바꿈은 그대로 보인다');
  await page.fire('pagehide');
  assert.deepEqual(page.saves.slice(2), [['two', { showPeriodYn: 'N' }, true]]);
  await page.fire('pageshow', { persisted: true });
  assert.deepEqual(page.loads, ['one', 'two', 'two']);
});

test('뒤로 가기로 그대로 돌아온 때만 다시 읽는다', async (t) => {
  const page = await open(t);
  await page.fire('pageshow', { persisted: false });
  assert.equal(page.loads.length, 1);
  await page.fire('pageshow', { persisted: true });
  assert.equal(page.loads.length, 2);
});

test('만료된 토큰으로 바꾸면 옛 토큰으로는 한 번만 보내고, 새 토큰으로 keepalive를 켠 채 다시 보낸다', async (t) => {
  const page = await open(t, { save: (options) => (nameOf(options) === 'one' ? reply(401, {}) : unanswered(options)) });
  page.renew = async () => { page.token = tokenOf('me', 'two'); return page.token; };
  await page.change({ showHolidays: false });
  await page.view.settle();
  const [one, two] = ['one', 'two'].map((name) => [name, { showHolidaysYn: 'N' }, true]);
  assert.deepEqual(page.saves, [one, two, two], '클라이언트의 재시도와, 토큰이 바뀌어 보낸 것');
  await page.fire('pagehide');
  assert.deepEqual(page.saves.slice(3), [two]);
  assert.deepEqual([page.view.result.settings.showHolidays, page.notices.length], [false, 0]);
});

test('새 토큰을 받을 때 보낸 저장이 뒤바뀌어 늦게 닿아도, 그사이 다시 켠 같은 칸의 값이 서버에 남는다', async (t) => {
  let stored = 'Y';
  const late = [];
  const page = await open(t, {
    save: (options) => {
      if (nameOf(options) === 'one') return reply(401, {});
      const { showHolidaysYn } = JSON.parse(options.body);
      const arrive = () => { stored = showHolidaysYn; return reply(200, { data: { ...STORED, showHolidaysYn } }); };
      return late.length > 0 || page.saves.length < 3 ? arrive() : new Promise((resolve) => { late.push(() => resolve(arrive())); });
    },
  });
  page.renew = async () => { page.token = tokenOf('me', 'two'); return page.token; };
  /* 재시도의 답을 받기 전에 토큰이 바뀐 화면이 그려져 한 번 더 나간다 */
  const retried = globalThis.fetch;
  let release;
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    const answer = await retried(url, options);
    if (page.saves.length === 2 && !release) await new Promise((resolve) => { release = resolve; });
    return answer;
  });
  await page.change({ showHolidays: false });
  await page.view.settle();
  assert.deepEqual([page.saves.length, late.length], [3, 1]);
  release();
  await page.view.settle();
  await page.change({ showHolidays: true });
  assert.equal(page.saves.length, 3, '늦은 저장이 끝날 때까지 기다린다');
  late[0]();
  await page.view.settle();
  assert.deepEqual(page.saves.at(-1), ['two', { showHolidaysYn: 'Y' }, true]);
  assert.deepEqual([stored, page.view.result.settings.showHolidays, page.notices.length], ['Y', true, 0]);
});

test('둘째 저장의 401이 새 토큰을 받은 뒤에 와도, 새 토큰을 받은 때 이미 두 칸을 모두 보냈다', async (t) => {
  const late = [];
  const page = await open(t, {
    save: (options) => {
      if (nameOf(options) !== 'one') return unanswered(options);
      return options.body.includes('showPeriodYn') ? new Promise((resolve) => { late.push(() => resolve(reply(401, {}))); }) : reply(401, {});
    },
  });
  page.renew = async () => { page.token = tokenOf('me', 'two'); return page.token; };
  await page.change({ showHolidays: false }, { showPeriod: false });
  await page.view.settle();
  assert.equal(late.length, 1);
  assert.deepEqual(page.saves.at(-1), ['two', { showHolidaysYn: 'N', showPeriodYn: 'N' }, true]);
});

test('저장을 기다리는 동안 로그아웃해도 다른 칸의 저장은 이미 나갔고 끊지 않는다. 그 뒤에는 읽지도 보내지도 않는다', async (t) => {
  const page = await open(t, { save: unanswered });
  await page.change({ showHolidays: false }, { showPeriod: false });
  page.token = '';
  page.userId = '';
  await page.view.settle();
  assert.deepEqual(page.saves.map(([, body]) => body), [{ showHolidaysYn: 'N' }, { showPeriodYn: 'N' }]);
  assert.ok(page.signals.every((signal) => !signal.aborted));
  await page.fire('pagehide');
  await page.fire('pageshow', { persisted: true });
  assert.deepEqual([page.saves.length, page.loads.length], [2, 1]);
});

test('토큰이 없으면 사람이 그대로여도 기다리던 값을 보내지 않고 알린다', async (t) => {
  let fail;
  const page = await open(t, { save: () => new Promise((resolve) => { fail = () => resolve(reply(400, {})); }) });
  await page.change({ notificationTime: '07:15' });
  await page.change({ notificationTime: '08:30' });
  page.token = '';
  await page.view.settle();
  fail();
  await page.view.settle();
  assert.deepEqual([page.saves.length, page.notices.length], [1, 1]);
});

test('로그인이 끝나면 남아 있던 다시 읽기를 그만둔다', async (t) => {
  const page = await open(t, { load: () => reply(503, {}) });
  page.token = '';
  await page.view.settle();
  await page.pass(REREAD_DELAY_MS);
  assert.deepEqual([page.loads.length, page.view.result.settings.unread], [1, false]);
});

test('사람이 바뀌면 기다리던 앞사람의 바꿈을 새 사람에게 보내지도 보이지도 않는다', async (t) => {
  let fail;
  const page = await open(t, {
    save: () => new Promise((resolve) => { fail = () => resolve(reply(400, {})); }),
    load: (options) => reply(200, { data: nameOf(options) === 'one' ? STORED : { ...STORED, notificationTime: '21:00:00' } }),
  });
  await page.change({ notificationTime: '07:15' });
  await page.change({ notificationTime: '08:30' });
  page.token = tokenOf('other', 'two');
  page.userId = 'other';
  await page.view.settle();
  assert.equal(page.view.result.settings.notificationTime, '21:00', '새 사람의 값이 보인다');
  fail();
  await page.view.settle();
  assert.equal(page.saves.length, 1);
  assert.equal(page.view.result.settings.notificationTime, '21:00', '앞사람의 저장소가 화면을 바꾸지 않는다');
  assert.deepEqual(page.loads, ['one', 'two']);
});
