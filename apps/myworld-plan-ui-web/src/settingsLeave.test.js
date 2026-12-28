import { afterEach, beforeEach, test } from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import { mountHooks } from '../../myworld-ui-common/src/testing/mountHooks.js';
import { patchSettings } from './settingsLeave.js';
import { usePlanSettings } from './usePlanSettings.js';

const URL_SETTINGS = 'http://localhost:8080/api/v1/plan/settings';
const STORED = { showHolidaysYn: 'Y', showAnniversariesYn: 'Y', showPeriodYn: 'Y', defaultCycleLength: null, historyCycleCount: null, notificationTime: '09:00:00' };
const OFF = '{"showHolidaysYn":"N"}';

beforeEach(() => { globalThis.window = new EventTarget(); });
afterEach(() => { delete globalThis.window; });

const reply = (status, body) => ({ ok: status < 400, status, json: async () => body });
const fakeFetch = (t, answer) => t.mock.method(globalThis, 'fetch', answer).mock;
const unanswered = (url, { signal }) => new Promise((_, reject) => { signal.addEventListener('abort', () => reject(signal.reason)); });

test('저장은 keepalive로 보내고 토큰은 헤더에만 싣는다', async (t) => {
  const fetches = fakeFetch(t, async () => reply(200, { success: true, data: STORED }));
  const { signal } = new AbortController();
  assert.deepEqual(await patchSettings({ url: URL_SETTINGS, token: 'fake', body: OFF, signal }), STORED);
  const [url, options] = fetches.calls[0].arguments;
  assert.equal(url, URL_SETTINGS);
  assert.deepEqual(options, {
    method: 'PATCH', headers: { Authorization: 'Bearer fake', 'Content-Type': 'application/json' }, body: OFF, signal, keepalive: true,
  });
});

test('거절되면 상태와 서버의 글을 담아 실패하고, 글이 없으면 상태를 적는다', async (t) => {
  const answers = [reply(400, { detail: '지어낸 까닭' }), { ok: false, status: 503, json: async () => { throw new SyntaxError('지어낸 깨진 본문'); } }];
  fakeFetch(t, async () => answers.shift());
  await assert.rejects(patchSettings({ url: URL_SETTINGS, token: 'fake', body: OFF }), { status: 400, message: '지어낸 까닭' });
  await assert.rejects(patchSettings({ url: URL_SETTINGS, token: 'fake', body: OFF }), { status: 503, message: '설정을 저장하지 못했습니다. (503)' });
});

/* 실제 훅을 돌린다. api는 공용 클라이언트 자리이고 읽기와, 토큰이 만료된 저장만 지난다. 20초 시계가 시험 뒤에 남지 않게 시험용 시계를 쓴다 */
async function open(t) {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const page = { token: 'one', userId: 'me', sent: [], notices: [] };
  const api = async (path, { method = 'GET', body } = {}) => {
    page.sent.push(body ? `${method} ${body}` : method);
    return body ? { ...STORED, ...JSON.parse(body) } : STORED;
  };
  const onSaveFailed = (text) => page.notices.push(text);
  page.view = mountHooks(React, () => usePlanSettings({ api, accessToken: page.token, userId: page.userId, url: URL_SETTINGS, onSaveFailed }));
  page.fire = async (type, props) => {
    window.dispatchEvent(Object.assign(new Event(type), props));
    await page.view.settle();
  };
  await page.view.settle();
  return page;
}
const bodies = (fetches) => fetches.calls.map((call) => JSON.parse(call.arguments[1].body));
const tokens = (fetches) => fetches.calls.map((call) => call.arguments[1].headers.Authorization);

test('바꾼 칸을 저마다 보내고, pagehide에서 남은 것을 모아 한 번 보낸다. 토큰이 바뀌면 다시 읽고 새 토큰을 쓴다', async (t) => {
  const fetches = fakeFetch(t, unanswered);
  const page = await open(t);
  await page.fire('pagehide');
  assert.equal(fetches.callCount(), 0);

  page.view.result.changeSetting({ showHolidays: false });
  page.view.result.changeSetting({ showPeriod: false });
  await page.view.settle();
  assert.deepEqual([page.view.result.settings.showHolidays, page.view.result.settings.showPeriod], [false, false]);
  await page.fire('pagehide');
  assert.deepEqual(bodies(fetches), [{ showHolidaysYn: 'N' }, { showPeriodYn: 'N' }, { showHolidaysYn: 'N', showPeriodYn: 'N' }]);

  page.token = 'two';
  await page.view.settle();
  assert.deepEqual(page.sent, ['GET', 'GET']);
  assert.equal(page.view.result.settings.showPeriod, false, '아직 확인되지 않은 바꿈은 그대로 보인다');
  page.view.result.changeSetting({ showAnniversaries: false });
  await page.view.settle();
  assert.deepEqual(tokens(fetches), ['Bearer one', 'Bearer one', 'Bearer one', 'Bearer two']);
});

test('뒤로 가기로 그대로 돌아온 때만 다시 읽는다', async (t) => {
  const page = await open(t);
  await page.fire('pageshow', { persisted: false });
  assert.deepEqual(page.sent, ['GET']);
  await page.fire('pageshow', { persisted: true });
  assert.deepEqual(page.sent, ['GET', 'GET']);
});

test('토큰이 만료됐으면(401) 공용 클라이언트로 다시 보낸다', async (t) => {
  fakeFetch(t, async () => reply(401, null));
  const page = await open(t);
  page.view.result.changeSetting({ showHolidays: false });
  await page.view.settle();
  assert.deepEqual(page.sent, ['GET', `PATCH ${OFF}`]);
  assert.deepEqual([page.view.result.settings.showHolidays, page.notices.length], [false, 0]);
});

test('저장을 기다리는 동안 로그아웃해도 다른 칸의 저장은 이미 나갔고 끊지 않는다. 그 뒤에는 읽지도 보내지도 않는다', async (t) => {
  const fetches = fakeFetch(t, unanswered);
  const page = await open(t);
  page.view.result.changeSetting({ showHolidays: false });
  page.view.result.changeSetting({ showPeriod: false });
  await page.view.settle();
  page.token = '';
  page.userId = '';
  await page.view.settle();
  assert.deepEqual(bodies(fetches), [{ showHolidaysYn: 'N' }, { showPeriodYn: 'N' }]);
  assert.ok(fetches.calls.every((call) => !call.arguments[1].signal.aborted));
  await page.fire('pagehide');
  assert.equal(fetches.callCount(), 2);
  assert.deepEqual(page.sent, ['GET']);
});

test('사람이 바뀌면 기다리던 앞사람의 바꿈을 새 사람에게 보내지도 보이지도 않는다', async (t) => {
  let fail;
  const fetches = fakeFetch(t, () => new Promise((_, reject) => { fail = () => reject(Object.assign(new Error('지어낸 실패'), { status: 400 })); }));
  const page = await open(t);
  page.view.result.changeSetting({ notificationTime: '07:15' });
  await page.view.settle();
  page.view.result.changeSetting({ notificationTime: '08:30' });
  await page.view.settle();
  page.token = 'two';
  page.userId = 'other';
  await page.view.settle();
  fail();
  await page.view.settle();
  assert.equal(fetches.callCount(), 1);
  assert.equal(page.view.result.settings.notificationTime, '09:00');
  assert.deepEqual(page.sent, ['GET', 'GET']);
});
