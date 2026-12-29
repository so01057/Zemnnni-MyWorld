import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ApiError, createApiClient, errorMessage, toFieldErrors } from './client.js';

function problemResponse(status, body) {
  return {
    ok: false,
    status,
    headers: { get: (name) => (name === 'Content-Type' ? 'application/problem+json' : null) },
    json: async () => body,
  };
}

async function failWith(response) {
  const original = globalThis.fetch;
  globalThis.fetch = async () => response;
  try {
    await createApiClient().get('/x');
    assert.fail('던져야 한다');
  } catch (err) {
    return err;
  } finally {
    globalThis.fetch = original;
  }
}

test('Go 서비스의 errors 맵을 fields로 넘긴다', async () => {
  const err = await failWith(problemResponse(400, {
    code: 'COMMON400', detail: '요청 값이 올바르지 않습니다.', traceId: 't1',
    errors: { requiredGrade: '등급 마스터에 없는 등급입니다.' },
  }));
  assert.ok(err instanceof ApiError);
  assert.deepEqual(err.fields, { requiredGrade: '등급 마스터에 없는 등급입니다.' });
  assert.equal(err.status, 400);
  assert.equal(err.code, 'COMMON400');
  assert.equal(err.detail, '요청 값이 올바르지 않습니다.');
  assert.equal(err.traceId, 't1');
  assert.equal(err.message, '요청 값이 올바르지 않습니다.');
});

test('Spring의 errors 배열과 fields 이름도 같은 모양으로 맞춘다', async () => {
  const spring = await failWith(problemResponse(400, {
    code: 'COMMON400', detail: 'd', errors: [{ field: 'title', message: '필수입니다.' }, { field: 'title', message: '두 번째' }],
  }));
  assert.deepEqual(spring.fields, { title: '필수입니다.' });
  const named = await failWith(problemResponse(400, { code: 'X', detail: 'd', fields: { name: '깁니다.' } }));
  assert.deepEqual(named.fields, { name: '깁니다.' });
});

test('필드 오류가 없거나 본문이 깨졌으면 fields는 빈 객체이고 나머지는 그대로다', async () => {
  const none = await failWith(problemResponse(404, { code: 'COMMON404', detail: '없음' }));
  assert.deepEqual(none.fields, {});
  const broken = await failWith({ ...problemResponse(500, null), json: async () => { throw new Error('bad'); } });
  assert.deepEqual(broken.fields, {});
  assert.equal(broken.code, null);
  assert.equal(broken.message, '요청이 실패했습니다. (500)');
  assert.deepEqual(new ApiError({ status: 409 }).fields, {});
  assert.equal(errorMessage(none), '없음');
});

test('toFieldErrors는 문자열이 아닌 값과 이름 없는 항목을 버린다', () => {
  assert.deepEqual(toFieldErrors({ a: 'x', b: 1, c: null }), { a: 'x' });
  assert.deepEqual(toFieldErrors([{ message: 'no field' }, null, { field: 'f' }]), { f: '' });
  assert.deepEqual(toFieldErrors('oops'), {});
  assert.deepEqual(toFieldErrors(undefined), {});
});

/* 끊기(signal) 시험의 가짜 fetch. 답을 주지 않는 fetch는 진짜처럼 signal이 끊긴 때 그 까닭으로 실패한다 */
const untilCut = (signal) => new Promise((_, reject) => { signal.addEventListener('abort', () => reject(signal.reason), { once: true }); });
const jsonResponse = (status, json) => ({
  ok: status < 400, status, headers: { get: () => (status < 400 ? 'application/json' : 'application/problem+json') }, json,
});
const turn = () => new Promise((resolve) => { setImmediate(resolve); });

/* answers: 보낼 때마다의 답. 결과의 calls는 fetch가 받은 값, authFailed는 onAuthFailed를 부른 횟수 */
async function withFetch(answers, options, run) {
  const original = globalThis.fetch;
  const calls = [];
  let authFailed = 0;
  globalThis.fetch = async (url, init) => { calls.push(init); return answers[calls.length - 1](init); };
  try {
    await run(createApiClient({ getAccessToken: () => 'old', onAuthFailed: () => { authFailed += 1; }, ...options }), calls);
    return { calls, authFailed };
  } finally {
    globalThis.fetch = original;
  }
}
const abortError = (e) => e.name === 'AbortError';

test('signal이 없으면 fetch에 signal을 넘기지 않는다', async () => {
  const { calls } = await withFetch([() => jsonResponse(200, async () => ({ data: 1 }))], {}, async (client) => {
    assert.equal(await client.get('/x'), 1);
  });
  assert.deepEqual(calls, [{ method: 'GET', headers: { Authorization: 'Bearer old' }, body: undefined, credentials: undefined }]);
});

test('첫 요청 중에 끊기면 끊긴 오류를 그대로 던진다', async () => {
  const { calls, authFailed } = await withFetch([({ signal }) => untilCut(signal)], { refreshAccessToken: async () => 'new' }, async (client) => {
    const cut = new AbortController();
    const sent = client.get('/x', { signal: cut.signal });
    cut.abort();
    await assert.rejects(sent, abortError);
  });
  assert.deepEqual([calls.length, authFailed], [1, 0]);
});

test('본문을 읽는 중에 끊기면 상태 코드 오류로 바꾸지 않는다', async () => {
  for (const status of [200, 500]) {
    const { authFailed } = await withFetch([({ signal }) => jsonResponse(status, () => untilCut(signal))], {}, async (client) => {
      const cut = new AbortController();
      const sent = client.get('/x', { signal: cut.signal });
      await turn();
      cut.abort();
      await assert.rejects(sent, abortError);
    });
    assert.equal(authFailed, 0);
  }
});

test('토큰을 기다리는 중에 끊기면 그 요청만 끝나고, 다른 요청은 새 토큰으로 이어진다', async () => {
  let give;
  let refreshes = 0;
  const denied = () => jsonResponse(401, async () => ({}));
  const refreshAccessToken = () => { refreshes += 1; return new Promise((resolve) => { give = resolve; }); };
  const { calls, authFailed } = await withFetch([denied, denied, () => jsonResponse(200, async () => ({ data: 'ok' }))], { refreshAccessToken }, async (client) => {
    const cut = new AbortController();
    const stopped = client.get('/stopped', { signal: cut.signal });
    const other = client.get('/other');
    await turn();
    cut.abort();
    await assert.rejects(stopped, abortError);
    give('new');
    assert.equal(await other, 'ok');
    await turn();
  });
  assert.deepEqual([calls.length, refreshes, authFailed], [3, 1, 0]);
  assert.equal(calls[2].headers.Authorization, 'Bearer new');
});

test('토큰을 기다리는 중에 끊긴 뒤 로그인이 끝난 것으로 와도 onAuthFailed를 부르지 않는다', async () => {
  let give;
  const { calls, authFailed } = await withFetch([() => jsonResponse(401, async () => ({}))], { refreshAccessToken: () => new Promise((resolve) => { give = resolve; }) }, async (client) => {
    const cut = new AbortController();
    const sent = client.get('/x', { signal: cut.signal });
    await turn();
    give(null);
    cut.abort();
    await assert.rejects(sent, abortError);
    await turn();
  });
  assert.deepEqual([calls.length, authFailed], [1, 0]);
});

test('새 토큰으로 다시 보낸 요청도 끊긴다', async () => {
  const { calls, authFailed } = await withFetch(
    [() => jsonResponse(401, async () => ({})), ({ signal }) => untilCut(signal)], { refreshAccessToken: async () => 'new' },
    async (client) => {
      const cut = new AbortController();
      const sent = client.get('/x', { signal: cut.signal });
      await turn();
      cut.abort();
      await assert.rejects(sent, abortError);
    },
  );
  assert.deepEqual([calls.length, authFailed], [2, 0]);
});

test('ApiError는 Retry-After(초)를 담고, 없거나 숫자가 아니면 null이다', async (t) => {
  const original = globalThis.fetch;
  t.after(() => { globalThis.fetch = original; });
  for (const [header, expected] of [['120', 120], [' 30 ', 30], [null, null], ['', null], ['Wed, 21 Oct 2026 07:28:00 GMT', null], ['-5', null], ['1.5', null]]) {
    const headers = { 'Content-Type': 'application/problem+json', 'Retry-After': header };
    globalThis.fetch = async () => ({ ok: false, status: 429, headers: { get: (name) => headers[name] ?? null }, json: async () => ({ code: 'AUTH050' }) });
    const err = await createApiClient().get('/made-up').catch((e) => e);
    assert.equal(err.retryAfter, expected, String(header));
  }
  globalThis.fetch = async () => ({ ok: false, status: 503, headers: { get: (name) => (name === 'Retry-After' ? '7' : null) } });
  assert.equal((await createApiClient().get('/made-up').catch((e) => e)).retryAfter, 7, '본문이 JSON이 아니어도 담는다');
});

test('keepalive는 첫 요청과 토큰을 다시 받은 뒤의 재시도에 모두 붙고, 넘기지 않으면 붙지 않는다', async () => {
  const answers = () => [() => jsonResponse(401, async () => ({})), () => jsonResponse(200, async () => ({ data: 'ok' }))];
  const send = async (options) => {
    const { calls } = await withFetch(answers(), { refreshAccessToken: async () => 'new' }, async (client) => {
      assert.equal(await client.patch('/x', { a: 1 }, options), 'ok');
    });
    return calls;
  };
  assert.deepEqual((await send({ keepalive: true })).map((call) => call.keepalive), [true, true]);
  for (const options of [undefined, {}]) {
    assert.deepEqual((await send(options)).map((call) => 'keepalive' in call), [false, false]);
  }
});

test('요청은 부르는 즉시 나간다. 화면을 떠날 때(pagehide)의 저장이 여기에 기댄다', async (t) => {
  const { mock } = t.mock.method(globalThis, 'fetch', () => new Promise(() => {}));
  createApiClient({ getAccessToken: () => 'fake' }).patch('/x', { a: 1 }, { keepalive: true });
  assert.equal(mock.callCount(), 1);
});
