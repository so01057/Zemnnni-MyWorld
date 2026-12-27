import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ApiError, createApiClient, errorMessage } from './api/client.js';
import { createRefresh } from './auth/session.js';
import {
  LOGIN_UNVERIFIED_CODE, LOGIN_UNVERIFIED_MESSAGE, RETRY_WINDOW_MS, SILENT_RESULT, SILENT_TIMEOUT_MS,
  createSilentLogin, limitedDelayMs, requestSilentLogin,
} from './silentAuth.js';

const GATEWAY = 'http://gateway.test';

/* 서명 없는 지어낸 토큰. n으로 같은 사용자의 다른 토큰을 만든다 */
const tokenOf = (sub, n = 1) => `head.${btoa(JSON.stringify({ sub, n }))}.sign`;
const userA = (n) => tokenOf('made-up-a', n);
const userB = (n) => tokenOf('made-up-b', n);

const json = (status, body, headers = {}) => new Response(JSON.stringify(body), {
  status, headers: { 'Content-Type': 'application/json', ...headers },
});
const granted = (token) => () => json(200, { data: { accessToken: token } });
const answer = (status, headers) => () => json(status, { code: 'MADE_UP' }, headers);
const offline = () => { throw new TypeError('fetch failed'); };
/* 답이 오지 않는 요청. 끊으면 끝난다 */
const hang = ({ signal }) => new Promise((_, reject) => {
  signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')));
});

const isUnverified = (err) => err instanceof ApiError && err.code === LOGIN_UNVERIFIED_CODE && err.message === LOGIN_UNVERIFIED_MESSAGE;

/* 가짜 시계. ms만큼 100ms씩 흘리며 그사이 끝난 요청이 이어지게 한다 */
function fakeClock(t) {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now: 1_000_000 });
  const flush = () => new Promise((resolve) => { setImmediate(resolve); });
  return {
    flush,
    async advance(ms) {
      await flush();
      for (let left = ms; left > 0; left -= 100) {
        t.mock.timers.tick(Math.min(100, left));
        await flush();
      }
    },
  };
}

/* plan의 답을 차례로 준다. 다 쓰면 마지막 답을 되풀이한다. sentAt은 첫 요청부터 잰 보낸 시각 */
function fakeSilent(plan) {
  const start = Date.now();
  const sentAt = [];
  const fetchImpl = async (url, init) => {
    assert.equal(url, `${GATEWAY}/api/v1/auth/silent`);
    assert.equal(init.method, 'POST');
    assert.equal(init.credentials, 'include');
    const step = plan[Math.min(sentAt.length, plan.length - 1)];
    sentAt.push(Date.now() - start);
    return step(init);
  };
  return { sentAt, fetchImpl };
}

/* 끝났는지 볼 수 있게 감싼 Promise */
function watch(promise) {
  const seen = { done: false, value: undefined, error: undefined };
  promise.then((value) => Object.assign(seen, { done: true, value }), (error) => Object.assign(seen, { done: true, error }));
  return seen;
}

test('결과 분류: 분명한 거절만 끝남이고, 답을 모르는 것은 모두 확인 못 함이다', async () => {
  const kindOf = async (step) => (await requestSilentLogin(GATEWAY, async (_, init) => step(init))).kind;
  assert.equal(await kindOf(granted('made-up')), SILENT_RESULT.TOKEN);
  for (const status of [400, 401, 403, 404]) assert.equal(await kindOf(answer(status)), SILENT_RESULT.ENDED, String(status));
  for (const status of [408, 429, 500, 502, 503, 504]) assert.equal(await kindOf(answer(status)), SILENT_RESULT.UNVERIFIED, String(status));
  assert.equal(await kindOf(offline), SILENT_RESULT.UNVERIFIED);
  assert.equal(await kindOf(() => new Response('<html>', { status: 200 })), SILENT_RESULT.UNVERIFIED);
  assert.equal(await kindOf(() => new Response(null, { status: 204 })), SILENT_RESULT.UNVERIFIED);
  for (const body of [null, {}, { data: null }, { data: { accessToken: '' } }, { data: { accessToken: 1 } }]) {
    assert.equal(await kindOf(() => json(200, body)), SILENT_RESULT.UNVERIFIED, JSON.stringify(body));
  }
});

test('10초 넘게 답이 없으면(머리든 본문이든) 끊고 확인 못 함으로 본다', async (t) => {
  const clock = fakeClock(t);
  const bodyHangs = (init) => ({ ok: true, status: 200, json: () => hang(init) });
  for (const step of [hang, bodyHangs]) {
    const seen = watch(requestSilentLogin(GATEWAY, async (_, init) => step(init)));
    await clock.advance(SILENT_TIMEOUT_MS - 100);
    assert.equal(seen.done, false);
    await clock.advance(100);
    assert.deepEqual(seen.value, { kind: SILENT_RESULT.UNVERIFIED });
  }
});

test('Retry-After: 초를 그대로 쓰고, 읽을 수 없으면 10초, 길어도 60초다', () => {
  assert.deepEqual(['3', '0', ' 2 ', '600'].map(limitedDelayMs), [3000, 0, 2000, 60000]);
  assert.deepEqual([null, undefined, '', '-1', 'Wed, 21 Oct 2026 07:28:00 GMT'].map(limitedDelayMs), Array(5).fill(10000));
});

test('확인하지 못하면 1초, 3초, 8초 뒤 다시 보내고, 그래도 안 되면 오류로 끝난다', async (t) => {
  const clock = fakeClock(t);
  const server = fakeSilent([answer(502)]);
  const seen = watch(createSilentLogin(GATEWAY, { fetchImpl: server.fetchImpl, random: () => 0 })());
  await clock.advance(11900);
  assert.equal(seen.done, false);
  await clock.advance(100);
  assert.deepEqual(server.sentAt, [0, 1000, 4000, 12000]);
  assert.ok(isUnverified(seen.error));
});

test('분명한 답(토큰, 끝남)을 받으면 거기서 끝난다', async (t) => {
  const clock = fakeClock(t);
  const ok = fakeSilent([offline, answer(503), granted('made-up')]);
  const token = watch(createSilentLogin(GATEWAY, { fetchImpl: ok.fetchImpl, random: () => 0 })());
  const refused = fakeSilent([answer(502), answer(401)]);
  const ended = watch(createSilentLogin(GATEWAY, { fetchImpl: refused.fetchImpl, random: () => 0 })());
  await clock.advance(30000);
  assert.equal(token.value, 'made-up');
  assert.equal(ok.sentAt.length, 3);
  assert.equal(ended.value, null);
  assert.equal(refused.sentAt.length, 2);
});

test('기다리는 시간은 늘리는 쪽으로만 흩고, 429는 Retry-After보다 일찍 보내지 않는다', async (t) => {
  const clock = fakeClock(t);
  const server = fakeSilent([answer(502)]);
  watch(createSilentLogin(GATEWAY, { fetchImpl: server.fetchImpl, random: () => 1 })());
  const limited = fakeSilent([answer(429, { 'Retry-After': '2' }), granted('made-up')]);
  watch(createSilentLogin(GATEWAY, { fetchImpl: limited.fetchImpl, random: () => 1 })());
  await clock.advance(20000);
  assert.deepEqual(server.sentAt, [0, 1300, 5200, 15600]);
  assert.deepEqual(limited.sentAt, [0, 2600]);
});

test('첫 요청에서 25초가 지나면 자동 재시도는 0번이고, 그 뒤로는 부를 때마다 한 번씩만 보낸다', async (t) => {
  const clock = fakeClock(t);
  const server = fakeSilent([hang]);
  const silentLogin = createSilentLogin(GATEWAY, { fetchImpl: server.fetchImpl, random: () => 0 });
  const first = watch(silentLogin());
  /* 0초, 11초, 24초에 보내고 34초에 그만둔다. 8초 뒤(42초)의 재시도는 하지 않는다 */
  await clock.advance(120000);
  assert.deepEqual(server.sentAt, [0, 11000, 24000]);
  assert.ok(server.sentAt.every((at) => at <= RETRY_WINDOW_MS));
  assert.ok(isUnverified(first.error));

  const second = watch(silentLogin());
  await clock.advance(120000);
  assert.equal(server.sentAt.length, 4);
  assert.ok(isUnverified(second.error));
});

test('먼저 끝난 확인의 25초를 다음 확인이 새로 세지 않는다. 분명한 답을 받으면 다시 센다', async (t) => {
  const clock = fakeClock(t);
  const plan = [answer(502)];
  const server = fakeSilent(plan);
  const silentLogin = createSilentLogin(GATEWAY, { fetchImpl: server.fetchImpl, random: () => 0 });
  watch(silentLogin());
  await clock.advance(20000);
  watch(silentLogin());
  await clock.advance(60000);
  assert.deepEqual(server.sentAt, [0, 1000, 4000, 12000, 20000, 21000, 24000]);

  plan[0] = granted('made-up');
  assert.equal(await silentLogin(), 'made-up');
  plan[0] = answer(502);
  const before = server.sentAt.length;
  watch(silentLogin());
  await clock.advance(20000);
  assert.equal(server.sentAt.length - before, 4);
});

test('기다리는 사이 PC가 잠들어 25초를 넘겼으면 깨어나도 다시 보내지 않는다', async (t) => {
  const clock = fakeClock(t);
  const server = fakeSilent([answer(502)]);
  const seen = watch(createSilentLogin(GATEWAY, { fetchImpl: server.fetchImpl, random: () => 0 })());
  await clock.flush();
  t.mock.timers.setTime(Date.now() + 600000);
  await clock.advance(20000);
  assert.deepEqual(server.sentAt, [0]);
  assert.ok(isUnverified(seen.error));
});

test('429는 25초 제한과 상관없지만, 그 전에 답을 잃은 요청이 있으면 제한을 지킨다', async (t) => {
  const clock = fakeClock(t);
  const only = fakeSilent([answer(429, { 'Retry-After': '40' }), granted('made-up')]);
  const allowed = watch(createSilentLogin(GATEWAY, { fetchImpl: only.fetchImpl, random: () => 0 })());
  const after = fakeSilent([answer(502), answer(429, { 'Retry-After': '40' }), granted('made-up')]);
  const blocked = watch(createSilentLogin(GATEWAY, { fetchImpl: after.fetchImpl, random: () => 0 })());
  await clock.advance(60000);
  assert.deepEqual(only.sentAt, [0, 40000]);
  assert.equal(allowed.value, 'made-up');
  assert.deepEqual(after.sentAt, [0, 1000]);
  assert.ok(isUnverified(blocked.error));
});

test('429의 Retry-After가 지나기 전에 다시 부르면 요청 없이 확인 못 함이고, 지나면 다시 보낸다', async (t) => {
  const clock = fakeClock(t);
  const server = fakeSilent([answer(502), answer(429, { 'Retry-After': '40' }), granted('made-up')]);
  const silentLogin = createSilentLogin(GATEWAY, { fetchImpl: server.fetchImpl, random: () => 0 });
  watch(silentLogin());
  await clock.advance(10000);
  const early = watch(silentLogin());
  await clock.flush();
  assert.ok(isUnverified(early.error));
  assert.equal(server.sentAt.length, 2);
  await clock.advance(31000);
  assert.equal(await silentLogin(), 'made-up');
  assert.equal(server.sentAt.length, 3);
});

/* ── 쓰던 중: 세션(createRefresh)과 API 클라이언트를 useAuthSession과 같게 묶는다 ── */

/* silent는 plan대로 답하고, 나머지 요청은 valid 토큰만 받아들인다 */
function openSession(t, { plan, valid }) {
  const server = fakeSilent(plan);
  const state = { token: userA(1), expired: 0, userChanged: 0, sent: [], server };
  const refresh = createRefresh({
    requestToken: createSilentLogin(GATEWAY, { fetchImpl: server.fetchImpl, random: () => 0 }),
    getToken: () => state.token,
    onToken: (token) => { state.token = token; },
    onUserChanged: () => { state.userChanged += 1; state.token = ''; return false; },
  });
  const api = createApiClient({
    baseUrl: GATEWAY,
    getAccessToken: () => state.token,
    refreshAccessToken: refresh,
    onAuthFailed: () => { state.expired += 1; state.token = ''; },
  });
  t.mock.method(globalThis, 'fetch', async (url, { method, headers, body }) => {
    state.sent.push({ method, body, auth: headers.Authorization });
    return headers.Authorization === `Bearer ${valid}` ? json(200, { data: 'saved' }) : json(401, { code: 'MADE_UP' });
  });
  return { state, api, refresh };
}

test('쓰던 중 502가 두 번 난 뒤 성공: 원래 요청이 보낸 내용 그대로 끝난다', async (t) => {
  const clock = fakeClock(t);
  const { state, api } = openSession(t, { plan: [answer(502), answer(502), granted(userA(2))], valid: userA(2) });
  const seen = watch(api.post('/items', { title: '쓰던 글' }));
  await clock.advance(3900);
  assert.equal(state.token, userA(1));
  assert.equal(seen.done, false);
  await clock.advance(100);
  assert.equal(seen.value, 'saved');
  assert.equal(state.token, userA(2));
  assert.equal(state.expired, 0);
  assert.deepEqual(state.sent.map((s) => s.body), Array(2).fill('{"title":"쓰던 글"}'));
});

test('쓰던 중 계속 확인하지 못하면: 토큰을 그대로 두고 문구가 든 오류로 끝난다. 다음 요청이 다시 확인한다', async (t) => {
  const clock = fakeClock(t);
  const plan = [answer(502)];
  const { state, api } = openSession(t, { plan, valid: userA(2) });
  const seen = watch(api.post('/items', {}));
  await clock.advance(60000);
  assert.ok(isUnverified(seen.error));
  assert.equal(errorMessage(seen.error), LOGIN_UNVERIFIED_MESSAGE);
  assert.equal(state.token, userA(1));
  assert.equal(state.expired, 0);

  plan[0] = granted(userA(2));
  assert.equal(await api.post('/items', {}), 'saved');
  assert.equal(state.expired, 0);
});

test('쓰던 중 끝남(401): 지금처럼 로그인이 만료된다', async (t) => {
  fakeClock(t);
  const { state, api } = openSession(t, { plan: [answer(401)], valid: userA(2) });
  await assert.rejects(api.get('/items'), (err) => err instanceof ApiError && err.status === 401);
  assert.equal(state.token, '');
  assert.equal(state.expired, 1);
  assert.equal(state.server.sentAt.length, 1);
});

test('요청 다섯 개가 함께 401을 받고 스트림도 갱신을 불러도 silent는 하나다', async (t) => {
  const clock = fakeClock(t);
  const { state, api, refresh } = openSession(t, { plan: [granted(userA(2))], valid: userA(2) });
  const seen = [1, 2, 3, 4, 5].map((n) => watch(api.get(`/${n}`)));
  const stream = watch(refresh());
  await clock.flush();
  await clock.flush();
  assert.deepEqual(seen.map((s) => s.value), Array(5).fill('saved'));
  assert.equal(stream.value, userA(2));
  assert.equal(state.server.sentAt.length, 1);
});

test('확인하지 못하다가 다른 사용자의 토큰이 오면 받아들이지 않는다', async (t) => {
  const clock = fakeClock(t);
  const { state, api, refresh } = openSession(t, { plan: [answer(502), offline, granted(userB())], valid: userB() });
  const seen = watch(api.post('/items', {}));
  await clock.advance(10000);
  assert.equal(seen.error.status, 401);
  assert.equal(state.userChanged, 1);
  assert.equal(state.token, '');
  assert.equal(await refresh(), null);
  assert.ok(state.sent.every((s) => s.auth !== `Bearer ${userB()}`));

  /* 앞 확인이 오류로 끝난 뒤의 확인에서 와도 같다 */
  const plan = [answer(502)];
  const later = openSession(t, { plan, valid: userB() });
  const failed = watch(later.refresh());
  await clock.advance(60000);
  assert.ok(isUnverified(failed.error));
  plan[0] = granted(userB());
  assert.equal(await later.refresh(), null);
  assert.equal(later.state.userChanged, 1);
  assert.equal(later.state.token, '');
});

test('쓰던 중 긴 Retry-After를 받으면 60초까지만 기다려 가며 다시 보내고, 끝까지 막히면 토큰을 둔 채 오류로 끝난다', async (t) => {
  const clock = fakeClock(t);
  const plan = [answer(429, { 'Retry-After': '3600' })];
  const { state, api } = openSession(t, { plan, valid: userA(2) });
  const seen = watch(api.post('/items', {}));
  await clock.advance(179900);
  assert.equal(seen.done, false);
  assert.deepEqual(state.server.sentAt, [0, 60000, 120000]);
  await clock.advance(100);
  assert.ok(isUnverified(seen.error));
  assert.deepEqual(state.server.sentAt, [0, 60000, 120000, 180000]);
  assert.equal(state.token, userA(1));
  assert.equal(state.expired, 0);
});

test('429를 받은 뒤 시계가 거꾸로 가면 막지 않고 다시 보낸다', async (t) => {
  const clock = fakeClock(t);
  const server = fakeSilent([answer(502), answer(429, { 'Retry-After': '40' }), granted('made-up')]);
  const silentLogin = createSilentLogin(GATEWAY, { fetchImpl: server.fetchImpl, random: () => 0 });
  watch(silentLogin());
  await clock.advance(10000);
  t.mock.timers.setTime(Date.now() - 600000);
  assert.equal(await silentLogin(), 'made-up');
  assert.equal(server.sentAt.length, 3);
});
