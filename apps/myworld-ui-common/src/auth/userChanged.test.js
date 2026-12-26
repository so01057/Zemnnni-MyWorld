import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { ApiError, createApiClient } from '../api/client.js';
import { getUserId, isDifferentUser } from './jwt.js';
import {
  USER_CHANGED_AT_KEY, USER_CHANGED_GUARD_MS, USER_CHANGED_NOTICE_KEY, createLeaveConfirmSkip, createRefresh, reopenForChangedUser,
  takeUserChangedNotice,
} from './session.js';

/* 서명 없는 지어낸 토큰. n으로 같은 사용자의 다른 토큰을 만든다 */
const token = (claims) => `head.${btoa(JSON.stringify(claims))}.sign`;
const userA = (n = 1) => token({ sub: 'made-up-a', n });
const userB = (n = 1) => token({ sub: 'made-up-b', n });

function fakeStorage() {
  const items = new Map();
  return {
    items,
    getItem: (key) => (items.has(key) ? items.get(key) : null),
    setItem: (key, value) => { items.set(key, String(value)); },
    removeItem: (key) => { items.delete(key); },
  };
}

const blockedStorage = {
  getItem() { throw new Error('SecurityError'); },
  setItem() { throw new Error('SecurityError'); },
  removeItem() { throw new Error('SecurityError'); },
};

function fakeWindow() {
  const win = new EventTarget();
  win.moves = [];
  win.location = { replace: (url) => { win.moves.push(url); } };
  return win;
}

/* useAuthSession과 같은 묶음: 세션 상태 하나와 API 클라이언트. 서버는 valid 토큰만 받아들인다 */
async function withSession({ current, silent, valid, reopens = true }, run) {
  const state = { token: current, userChanged: 0, silentCalls: 0, authFailed: 0, sent: [] };
  const refresh = createRefresh({
    requestToken: async () => { state.silentCalls += 1; return silent(state.silentCalls); },
    getToken: () => state.token,
    onToken: (next) => { state.token = next; },
    onUserChanged: () => { state.userChanged += 1; state.token = ''; return reopens; },
  });
  const api = createApiClient({
    getAccessToken: () => state.token,
    refreshAccessToken: refresh,
    onAuthFailed: () => { state.authFailed += 1; state.token = ''; },
  });
  const original = globalThis.fetch;
  globalThis.fetch = async (url, { method, headers }) => {
    const auth = (headers.Authorization ?? '').replace('Bearer ', '');
    state.sent.push({ url, method, auth });
    const ok = auth === valid;
    return {
      ok, status: ok ? 200 : 401, headers: { get: () => 'application/json' }, json: async () => (ok ? { data: url } : { code: 'X' }),
    };
  };
  try {
    await run({ state, api, refresh });
  } finally {
    globalThis.fetch = original;
  }
}

const is401 = (err) => err instanceof ApiError && err.status === 401;

test('같은 사용자의 갱신: 새 토큰으로 요청을 이어 가고 화면은 그대로다', async () => {
  await withSession({ current: userA(1), silent: () => userA(2), valid: userA(2) }, async ({ state, api }) => {
    assert.equal(await api.get('/list'), '/list');
    assert.equal(await api.post('/items', { title: 't' }), '/items');
    assert.equal(state.token, userA(2));
    assert.equal(state.userChanged, 0);
    assert.equal(state.silentCalls, 1);
    assert.deepEqual(state.sent.map((s) => s.method), ['GET', 'GET', 'POST']);
  });
});

/* 잠깐 기다려도 끝나지 않았으면 'pending' */
const settled = (promise) => Promise.race([
  promise.then(() => 'resolved', () => 'rejected'),
  new Promise((resolve) => { setTimeout(resolve, 20, 'pending'); }),
]);

for (const method of ['get', 'post']) {
  test(`사용자가 바뀜(${method.toUpperCase()}): 요청은 한 번만 나가고, 새로 불러오기를 한 번 부르며, 오류로 끝나지 않는다`, async () => {
    await withSession({ current: userA(), silent: () => userB(), valid: userB() }, async ({ state, api, refresh }) => {
      assert.equal(await settled(api[method]('/x')), 'pending');
      assert.deepEqual(state.sent.map((s) => s.auth), [userA()]);
      assert.equal(state.token, '');
      assert.equal(state.userChanged, 1);
      assert.equal(await settled(refresh()), 'pending');
      assert.equal(await settled(api[method]('/y')), 'pending');
      assert.ok(state.sent.every((s) => s.auth !== userB()));
      assert.equal(state.silentCalls, 1);
      assert.equal(state.userChanged, 1);
      assert.equal(state.authFailed, 0);
    });
  });

  test(`사용자가 바뀌었지만 새로 불러오기가 막힘(${method.toUpperCase()}): 요청은 한 번만 나가고 401로 끝난다`, async () => {
    await withSession({ current: userA(), silent: () => userB(), valid: userB(), reopens: false }, async ({ state, api, refresh }) => {
      await assert.rejects(api[method]('/x'), is401);
      assert.deepEqual(state.sent.map((s) => s.auth), [userA()]);
      assert.equal(await refresh(), null);
      assert.equal(state.token, '');
      assert.equal(state.silentCalls, 1);
      assert.equal(state.userChanged, 1);
    });
  });
}

test('사용자가 바뀜: 동시에 401을 받은 요청과 갱신이 여럿이어도 다시 보내지 않고 한 번만 새로 불러온다', async () => {
  await withSession({ current: userA(), silent: () => userB(), valid: userB() }, async ({ state, api, refresh }) => {
    const results = await Promise.all([
      api.get('/1'), api.post('/2', {}), api.delete('/3'), api.get('/4'), refresh(), refresh(),
    ].map(settled));
    assert.deepEqual(results, Array(6).fill('pending'));
    assert.equal(state.sent.length, 4);
    assert.equal(state.userChanged, 1);
    assert.equal(state.token, '');
  });
});

test('갱신을 기다리는 동안 토큰이 비워져도 보내기 전의 토큰과 견준다', async () => {
  await withSession({ current: userA(), silent: () => userB(), valid: userB() }, async ({ state, refresh }) => {
    const running = refresh();
    state.token = '';
    assert.equal(await settled(running), 'pending');
    assert.equal(state.userChanged, 1);
    assert.equal(state.token, '');
  });
});

test('앞 토큰이 없거나 sub를 읽지 못하면 바뀐 것으로 보지 않는다', async () => {
  for (const [previous, next] of [
    ['', userB()], ['not-a-token', userB()], [token({ role: 'USER' }), userB()], [userA(), token({ role: 'USER' })], [userA(), 'not-a-token'],
  ]) {
    await withSession({ current: previous, silent: () => next, valid: next }, async ({ state, api }) => {
      assert.equal(await api.get('/x'), '/x');
      assert.equal(state.userChanged, 0);
      assert.equal(state.token, next);
    });
  }
});

test('갱신에 실패하면(null) 바뀐 것이 아니라 로그인이 끝난 것이다', async () => {
  await withSession({ current: userA(), silent: () => null, valid: userA(2) }, async ({ state, api }) => {
    await assert.rejects(api.get('/x'), is401);
    assert.equal(state.userChanged, 0);
    assert.equal(state.authFailed, 1);
    assert.equal(state.token, '');
  });
});

test('클라이언트는 요청을 보낸 토큰과 새 토큰의 사용자가 다르면 다시 보내지 않고 세션도 건드리지 않는다', async () => {
  let sent = 0;
  let authFailed = 0;
  const original = globalThis.fetch;
  globalThis.fetch = async () => { sent += 1; return { ok: false, status: 401, headers: { get: () => null } }; };
  try {
    const api = createApiClient({
      getAccessToken: () => userA(), refreshAccessToken: async () => userB(), onAuthFailed: () => { authFailed += 1; },
    });
    await assert.rejects(api.post('/x', {}), is401);
  } finally {
    globalThis.fetch = original;
  }
  assert.equal(sent, 1);
  assert.equal(authFailed, 0);
});

test('getUserId는 sub를 문자열로 읽고, isDifferentUser는 둘 다 읽혔을 때만 견준다', () => {
  assert.equal(getUserId(token({ sub: 7 })), '7');
  assert.equal(getUserId(token({ sub: null })), '');
  assert.equal(getUserId(''), '');
  assert.equal(isDifferentUser(token({ sub: 7 }), token({ sub: '7' })), false);
  assert.equal(isDifferentUser(userA(), userB()), true);
  assert.equal(isDifferentUser(userA(), null), false);
});

test('새로 불러오기: 첫 화면으로 가고, 10초 안의 두 번째는 막고, 지나면 다시 한다', () => {
  const storage = fakeStorage();
  const win = fakeWindow();
  const start = 1_000_000;
  assert.equal(reopenForChangedUser({ storage, win, now: start }), true);
  assert.deepEqual(win.moves, ['/']);
  assert.equal(reopenForChangedUser({ storage, win, now: start + USER_CHANGED_GUARD_MS - 1 }), false);
  assert.deepEqual(win.moves, ['/']);
  assert.equal(reopenForChangedUser({ storage, win, now: start + USER_CHANGED_GUARD_MS }), true);
  assert.deepEqual(win.moves, ['/', '/']);
});

test('저장소에는 시각과 표시만 남고, 알림은 한 번만 읽힌다', () => {
  const storage = fakeStorage();
  assert.equal(takeUserChangedNotice(storage), false);
  reopenForChangedUser({ storage, win: fakeWindow(), now: 1234 });
  assert.deepEqual([...storage.items.entries()], [[USER_CHANGED_AT_KEY, '1234'], [USER_CHANGED_NOTICE_KEY, '1']]);
  assert.equal(takeUserChangedNotice(storage), true);
  assert.equal(takeUserChangedNotice(storage), false);
});

test('저장소를 쓸 수 없으면 알림만 없고 새로 불러온다', () => {
  for (const storage of [blockedStorage, null]) {
    const win = fakeWindow();
    assert.equal(reopenForChangedUser({ storage, win }), true);
    assert.deepEqual(win.moves, ['/']);
    assert.equal(takeUserChangedNotice(storage), false);
  }
});

test('떠나기 확인은 새로 불러올 때만 건너뛴다', () => {
  const win = fakeWindow();
  const skipConfirm = createLeaveConfirmSkip(win);
  let asked = 0;
  win.addEventListener('beforeunload', () => { asked += 1; });
  win.dispatchEvent(new Event('beforeunload', { cancelable: true }));
  assert.equal(asked, 1);
  reopenForChangedUser({ storage: fakeStorage(), win, skipConfirm });
  win.dispatchEvent(new Event('beforeunload', { cancelable: true }));
  assert.equal(asked, 1);
});

test('뒤로 가기로 되살아난 페이지는 첫 화면을 다시 연다', () => {
  const win = fakeWindow();
  reopenForChangedUser({ storage: fakeStorage(), win });
  win.dispatchEvent(new Event('pageshow'));
  assert.deepEqual(win.moves, ['/']);
  win.dispatchEvent(Object.assign(new Event('pageshow'), { persisted: true }));
  assert.deepEqual(win.moves, ['/', '/']);
});

test('useAuthSession은 바뀌면 checking으로 화면을 거두고, 막혔으면 로그인 안내로 두며, 어느 쪽이든 토큰을 비운다', () => {
  const source = readFileSync(new URL('./useAuthSession.js', import.meta.url), 'utf8').replace(/\r\n/g, '\n');
  const body = /onUserChanged: \(\) => \{([\s\S]*?)\n {4}\},/.exec(source)[1];
  const [reopened, blocked] = body.split('} else {');
  assert.match(reopened, /const reopening = reopenForChangedUser\(\);\s*if \(reopening\) \{\s*setChecking\(true\);/);
  assert.match(blocked, /replaceState\(\{\}, '', '\/'\);\s*setLoginStalled\(true\);\s*setChecking\(false\);\s*\}\s*expire\(\);\s*return reopening;/);
  assert.match(source, /if \(takeUserChangedNotice\(\)\) showNotice\(USER_CHANGED_MESSAGE\)/);
  assert.match(source, /refreshAccessToken: refresh,/);
});
