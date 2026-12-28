import { afterEach, beforeEach, test } from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import { mountHooks } from '../../myworld-ui-common/src/testing/mountHooks.js';
import { putOnLeave } from './settingsLeave.js';
import { usePlanSettings } from './usePlanSettings.js';

const URL_SETTINGS = 'http://localhost:8080/api/v1/plan/settings';
const STORED = { showHolidaysYn: 'Y', showAnniversariesYn: 'Y', showPeriodYn: 'Y', defaultCycleLength: null, historyCycleCount: null, notificationTime: '09:00:00' };

beforeEach(() => { globalThis.window = new EventTarget(); });
afterEach(() => { delete globalThis.window; });

const fakeFetch = (t, res = { ok: true, status: 200 }) => t.mock.method(globalThis, 'fetch', async () => res).mock;

test('떠날 때는 keepalive로 보내고 토큰은 헤더에만 싣는다', async (t) => {
  const fetches = fakeFetch(t);
  const { signal } = new AbortController();
  await putOnLeave({ url: URL_SETTINGS, token: 'fake', body: '{}', signal });
  const [url, options] = fetches.calls[0].arguments;
  assert.equal(url, URL_SETTINGS);
  assert.deepEqual(options, {
    method: 'PUT', headers: { Authorization: 'Bearer fake', 'Content-Type': 'application/json' }, body: '{}', signal, keepalive: true,
  });
});

test('떠날 때 보낸 것이 거절되면 상태를 담아 실패한다', async (t) => {
  fakeFetch(t, { ok: false, status: 503 });
  await assert.rejects(putOnLeave({ url: URL_SETTINGS, token: 'fake', body: '{}' }), { status: 503 });
});

/* 실제 훅을 돌린다. PUT은 끊길 때까지 답이 없다. 20초 시계가 시험 뒤에 남지 않게 시험용 시계를 쓴다 */
function open(t) {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const page = { token: 'one', sent: [], signals: [] };
  const api = (path, { method = 'GET', signal } = {}) => {
    page.sent.push(method);
    page.signals.push(signal);
    if (method === 'GET') return Promise.resolve(STORED);
    return new Promise((_, reject) => { signal.addEventListener('abort', () => reject(signal.reason)); });
  };
  const onSaveFailed = () => {};
  page.view = mountHooks(React, () => usePlanSettings({ api, accessToken: page.token, url: URL_SETTINGS, onSaveFailed }));
  page.fire = async (type, props) => {
    window.dispatchEvent(Object.assign(new Event(type), props));
    await page.view.settle();
  };
  return page;
}

test('pagehide에서 남은 바꿈을 지금 토큰으로 한 번 보낸다. 토큰이 바뀌면 다시 읽고 새 토큰을 쓴다', async (t) => {
  const fetches = fakeFetch(t);
  const page = open(t);
  await page.view.settle();
  await page.fire('pagehide');
  assert.equal(fetches.callCount(), 0);

  page.view.result.changeSetting({ showHolidays: false });
  page.view.result.changeSetting({ showPeriod: false });
  await page.view.settle();
  assert.deepEqual(page.sent, ['GET', 'PUT']);
  await page.fire('pagehide');
  assert.equal(fetches.callCount(), 1);
  const first = fetches.calls[0].arguments[1];
  assert.equal(first.headers.Authorization, 'Bearer one');
  assert.deepEqual(JSON.parse(first.body), { ...STORED, showHolidaysYn: 'N', showPeriodYn: 'N', notificationTime: '09:00' });

  page.token = 'two';
  await page.view.settle();
  assert.deepEqual(page.sent, ['GET', 'PUT', 'GET']);
  page.view.result.changeSetting({ showAnniversaries: false });
  await page.view.settle();
  await page.fire('pagehide');
  assert.equal(fetches.callCount(), 2);
  assert.equal(fetches.calls[1].arguments[1].headers.Authorization, 'Bearer two');
});

test('뒤로 가기로 그대로 돌아온 때만 다시 읽는다', async (t) => {
  const page = open(t);
  await page.view.settle();
  await page.fire('pageshow', { persisted: false });
  assert.deepEqual(page.sent, ['GET']);
  await page.fire('pageshow', { persisted: true });
  assert.deepEqual(page.sent, ['GET', 'GET']);
});

test('로그인이 끝나면 앞 토큰으로 보내지 않는다', async (t) => {
  const fetches = fakeFetch(t);
  const page = open(t);
  await page.view.settle();
  page.view.result.changeSetting({ showHolidays: false });
  await page.view.settle();
  page.token = '';
  await page.view.settle();
  await page.fire('pagehide');
  assert.equal(fetches.callCount(), 0);
});
