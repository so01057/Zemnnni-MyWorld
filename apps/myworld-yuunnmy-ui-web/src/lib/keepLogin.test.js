/*
 * 로그인이 끊긴 동안 화면의 요청을 붙잡는 규칙(T-40ee). ui-common의 진짜 토큰 갱신과 API 클라이언트에 가짜 fetch를 물려 본다.
 * 서버는 valid 토큰만 받아들이고, silent()가 다시 받는 토큰(없으면 null)이다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createApiClient } from '../../../myworld-ui-common/src/api/client.js';
import { createRefresh } from '../../../myworld-ui-common/src/auth/session.js';
import { LOGIN, LOGIN_ENDED_TEXT, createLoginKeeper } from './keepLogin.js';

/* 서명 없는 지어낸 토큰. n으로 같은 사람의 다른 토큰을 만든다 */
const token = (sub, n = 1) => `head.${btoa(JSON.stringify({ sub, n }))}.sign`;
const A = token('made-up-a');
const A2 = token('made-up-a', 2);
const B = token('made-up-b');

const settled = (promise) => Promise.race([
  promise.then((value) => ['done', value], (error) => ['failed', error]),
  new Promise((resolve) => { setTimeout(resolve, 20, ['pending']); }),
]);

function open(t) {
  const server = { valid: A, silent: null, sent: [] };
  const session = { token: A };
  const refresh = createRefresh({
    requestToken: async () => server.silent,
    getToken: () => session.token,
    onToken: (next) => { session.token = next; },
    onUserChanged: () => { session.token = ''; return true; },
  });
  const source = createApiClient({ getAccessToken: () => session.token, refreshAccessToken: refresh, onAuthFailed: () => { session.token = ''; } });
  t.mock.method(globalThis, 'fetch', async (url, { method, headers }) => {
    const auth = (headers.Authorization ?? '').replace('Bearer ', '');
    server.sent.push([method, url, auth]);
    const ok = auth === server.valid;
    return { ok, status: ok ? 200 : 401, headers: { get: () => 'application/json' }, json: async () => (ok ? { data: url } : { code: 'COMMON401' }) };
  });
  const keeper = createLoginKeeper(source);
  assert.equal(keeper.standing(), LOGIN.SAME);
  const end = () => { server.valid = null; server.silent = null; };
  const loginAs = async (next) => { server.valid = next; server.silent = next; await refresh(); };
  return { server, session, keeper, end, loginAs };
}

test('로그인한 동안에는 그대로 보내고 돌려준다', async (t) => {
  const { server, keeper } = open(t);
  assert.equal(await keeper.api.get('/r'), '/r');
  assert.equal(await keeper.api.patch('/r', { a: 1 }), '/r');
  assert.deepEqual(server.sent, [['GET', '/r', A], ['PATCH', '/r', A]]);
});

test('끊긴 뒤의 읽기는 오류 없이 기다렸다가 같은 사람이 돌아오면 이어진다', async (t) => {
  const { server, keeper, end, loginAs } = open(t);
  end();
  const refused = keeper.api.get('/r');
  assert.deepEqual(await settled(refused), ['pending']);
  assert.equal(keeper.standing(), LOGIN.ENDED);
  const later = keeper.api.get('/later');
  assert.deepEqual(await settled(later), ['pending']);
  assert.deepEqual(server.sent, [['GET', '/r', A]]);
  await loginAs(A2);
  keeper.back();
  assert.deepEqual(await Promise.all([refused, later]), ['/r', '/later']);
  assert.deepEqual(server.sent.slice(1), [['GET', '/r', A2], ['GET', '/later', A2]]);
});

test('저장은 401로 끝나고, 다시 로그인해도 저절로 보내지 않는다. 끊긴 동안 누른 것은 나가지 않는다', async (t) => {
  const { server, keeper, end, loginAs } = open(t);
  end();
  await assert.rejects(keeper.api.patch('/r', {}), { status: 401 });
  await assert.rejects(keeper.api.post('/r', {}), { status: 401, detail: LOGIN_ENDED_TEXT });
  assert.equal(server.sent.length, 1);
  await loginAs(A2);
  keeper.back();
  await settled(Promise.resolve());
  assert.equal(server.sent.length, 1);
  assert.equal(await keeper.api.patch('/r', {}), '/r');
});

test('사진 올리기(sendWhenBack)는 거절된 장도, 끊긴 동안 차례가 온 장도 돌아오면 보낸다', async (t) => {
  const { server, keeper, end, loginAs } = open(t);
  end();
  const upload = (path) => keeper.sendWhenBack(() => keeper.api.post(path, {}));
  const first = upload('/1');
  assert.deepEqual(await settled(first), ['pending']);
  const second = upload('/2');
  assert.deepEqual(await settled(second), ['pending']);
  assert.equal(server.sent.length, 1);
  await loginAs(A2);
  keeper.back();
  assert.deepEqual(await Promise.all([first, second]), ['/1', '/2']);
});

test('다시 로그인했는데도 401이거나 다른 까닭의 실패면 그 오류로 끝난다', async (t) => {
  const { keeper } = open(t);
  const fail = (status) => keeper.sendWhenBack(async () => { throw Object.assign(new Error('x'), { status }); });
  await assert.rejects(fail(401), { status: 401 });
  await assert.rejects(fail(500), { status: 500 });
});

test('다른 사람이 로그인하면 기다리던 것도 새로 부른 것도 그 사람의 토큰으로 나가지 않는다', async (t) => {
  const { server, session, keeper, end, loginAs } = open(t);
  end();
  const calls = [keeper.api.get('/r'), keeper.sendWhenBack(() => keeper.api.post('/photo', {}))];
  await Promise.all(calls.map(settled));
  const before = server.sent.length;
  await loginAs(B);
  assert.equal(session.token, B);
  assert.equal(keeper.standing(), LOGIN.OTHER);
  keeper.back();
  calls.push(keeper.api.get('/r'), keeper.api.patch('/r', {}), keeper.api.delete('/r'));
  for (const call of calls) assert.deepEqual(await settled(call), ['pending']);
  assert.equal(server.sent.length, before);
});

test('기다리던 읽기를 끊으면(signal) 그 까닭으로 끝나고 돌아와도 보내지 않는다', async (t) => {
  const { server, keeper, end, loginAs } = open(t);
  end();
  await keeper.api.patch('/r', {}).catch(() => {});
  const stop = new AbortController();
  const read = keeper.api.get('/r', { signal: stop.signal });
  await settled(read);
  stop.abort(new Error('지어낸 까닭'));
  await assert.rejects(read, { message: '지어낸 까닭' });
  await assert.rejects(keeper.api.get('/r', { signal: stop.signal }), { message: '지어낸 까닭' });
  await loginAs(A2);
  keeper.back();
  assert.equal(server.sent.length, 1);
});
