import test from 'node:test';
import assert from 'node:assert/strict';
import { PUSH_FAILED_MESSAGE, PUSH_UNSUPPORTED_MESSAGE, isPushOn, turnOnPush } from './pushSubscription.js';

/* 구독 하나를 갖는 가짜 pushManager. unsubscribe가 실패하는 브라우저도 흉내 낸다 */
function fakeBrowser({ existing = null, unsubscribeFails = false } = {}) {
  let made = 0;
  const make = (endpoint) => ({
    endpoint,
    toJSON: () => ({ endpoint, keys: { p256dh: 'fake-p', auth: 'fake-a' } }),
    unsubscribe: async () => {
      if (unsubscribeFails) throw new Error('unsubscribe');
      pushManager.current = null;
      return true;
    },
  });
  const pushManager = {
    current: existing && make(existing),
    getSubscription: async () => pushManager.current,
    subscribe: async () => { pushManager.current ??= make(`https://push.example/${++made}`); return pushManager.current; },
  };
  return pushManager;
}
const failing = (status) => async () => { throw Object.assign(new Error('fail'), status ? { status } : {}); };

test.beforeEach((t) => t.mock.method(console, 'warn', () => {}));

for (const [name, status, message] of [
  ['400', 400, PUSH_UNSUPPORTED_MESSAGE], ['503', 503, PUSH_FAILED_MESSAGE], ['끊김', undefined, PUSH_FAILED_MESSAGE],
]) {
  test(`서버 등록이 ${name}이면 브라우저 구독도 풀고 꺼짐이며, 다시 켤 수 있다`, async () => {
    const pushManager = fakeBrowser();
    assert.deepEqual(await turnOnPush({ pushManager, api: failing(status) }), { on: false, message });
    assert.equal(pushManager.current, null);
    const sent = [];
    const api = async (path, options) => { sent.push([path, JSON.parse(options.body).endpoint]); };
    assert.deepEqual(await turnOnPush({ pushManager, api }), { on: true });
    assert.deepEqual(sent, [['/push/subscribe', 'https://push.example/2']]);
  });
}

test('해제까지 실패해도 꺼짐이고, 다음에 켤 때 남은 구독을 풀고 새로 구독한다', async () => {
  const stuck = fakeBrowser({ unsubscribeFails: true });
  assert.equal((await turnOnPush({ pushManager: stuck, api: failing(503) })).on, false);
  const later = fakeBrowser({ existing: 'https://push.example/old' });
  let sent;
  await turnOnPush({ pushManager: later, api: async (_path, options) => { sent = JSON.parse(options.body).endpoint; } });
  assert.equal(sent, 'https://push.example/1');
});

test('브라우저가 구독을 거절한 것은 400이어도 지원하지 않는 브라우저로 말하지 않는다', async () => {
  const pushManager = { getSubscription: async () => null, subscribe: failing(400) };
  assert.deepEqual(await turnOnPush({ pushManager, api: async () => {} }), { on: false, message: PUSH_FAILED_MESSAGE });
});

test('화면을 열 때: 브라우저와 서버에 다 있어야 켜짐이고, 목록을 못 읽으면 브라우저 값만 본다', async () => {
  const pushManager = fakeBrowser({ existing: 'https://push.example/mine' });
  const list = (...endpoints) => async () => endpoints.map((endpoint) => ({ endpoint }));
  assert.equal(await isPushOn({ pushManager, api: list('https://push.example/mine') }), true);
  assert.equal(await isPushOn({ pushManager, api: list('https://push.example/other') }), false);
  assert.equal(await isPushOn({ pushManager, api: list() }), false);
  assert.equal(await isPushOn({ pushManager, api: failing(503) }), true);
  assert.equal(await isPushOn({ pushManager: fakeBrowser(), api: list('https://push.example/mine') }), false);
});
