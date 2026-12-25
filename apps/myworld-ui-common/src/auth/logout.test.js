import { mock, test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { LOGOUT_FAILED_MESSAGE, LOGOUT_TIMEOUT_MS, createLogout, logoutRetryDelayMs, serverLogout } from './session.js';

function logoutServer(...replies) {
  const calls = [];
  const waits = [];
  const fetchImpl = async (url, init) => {
    calls.push({ url, init });
    const reply = replies.shift();
    if (reply instanceof Error) throw reply;
    return {
      ok: reply.status >= 200 && reply.status < 300,
      status: reply.status,
      headers: { get: (name) => (name === 'Retry-After' ? reply.retryAfter ?? null : null) },
    };
  };
  const wait = async (ms) => { waits.push(ms); };
  return { calls, waits, options: { fetchImpl, wait } };
}

/* useAuthSession의 logout과 같은 묶음: 됐을 때만 로컬 상태(토큰)를 지우고, 안 됐으면 안내를 띄운다 */
function logoutFlow(server) {
  const state = { token: 'made-up-token', notices: [] };
  const logout = createLogout({
    request: () => serverLogout('https://gw.example.test', state.token, server.options),
    onDone: () => { state.token = ''; },
    onFailed: () => { state.notices.push(LOGOUT_FAILED_MESSAGE); },
  });
  return { state, logout };
}

test('로그아웃 200: 로컬 상태를 지우고 안내는 없다', async () => {
  const server = logoutServer({ status: 200 });
  const { state, logout } = logoutFlow(server);
  assert.equal(await logout(), true);
  assert.equal(state.token, '');
  assert.deepEqual(state.notices, []);
  assert.equal(server.calls.length, 1);
  assert.equal(server.calls[0].url, 'https://gw.example.test/api/v1/auth/logout');
  assert.equal(server.calls[0].init.method, 'POST');
  assert.equal(server.calls[0].init.credentials, 'include');
  assert.equal(server.calls[0].init.headers.Authorization, 'Bearer made-up-token');
});

test('로그아웃 401(이미 로그아웃됨, 쿠키 없음): 성공으로 보고 로컬 상태를 지운다', async () => {
  const server = logoutServer({ status: 401 });
  const { state, logout } = logoutFlow(server);
  assert.equal(await logout(), true);
  assert.equal(state.token, '');
  assert.deepEqual(state.notices, []);
  assert.equal(server.calls.length, 1);
});

test('로그아웃 503 뒤 200: 한 번 다시 보내 성공하고 안내는 없다', async () => {
  const server = logoutServer({ status: 503, retryAfter: '2' }, { status: 200 });
  const { state, logout } = logoutFlow(server);
  assert.equal(await logout(), true);
  assert.equal(state.token, '');
  assert.deepEqual(state.notices, []);
  assert.equal(server.calls.length, 2);
  assert.deepEqual(server.waits, [2000]);
});

test('로그아웃 503 두 번: 더 보내지 않고, 로컬 상태를 두고 안내를 띄운다', async () => {
  const server = logoutServer({ status: 503 }, { status: 503 }, { status: 200 });
  const { state, logout } = logoutFlow(server);
  assert.equal(await logout(), false);
  assert.equal(state.token, 'made-up-token');
  assert.deepEqual(state.notices, ['로그아웃하지 못했어요. 다시 시도해 주세요.']);
  assert.equal(server.calls.length, 2);
  assert.deepEqual(server.waits, [1000]);
});

test('로그아웃 네트워크 오류: 다시 보내지 않고, 로컬 상태를 두고 안내를 띄운다', async () => {
  const server = logoutServer(new TypeError('Failed to fetch'));
  const { state, logout } = logoutFlow(server);
  assert.equal(await logout(), false);
  assert.equal(state.token, 'made-up-token');
  assert.equal(state.notices.length, 1);
  assert.equal(server.calls.length, 1);
  assert.deepEqual(server.waits, []);
});

test('로그아웃 503 뒤 네트워크 오류, 500: 실패다', async () => {
  const afterRetry = logoutFlow(logoutServer({ status: 503 }, new TypeError('Failed to fetch')));
  assert.equal(await afterRetry.logout(), false);
  assert.equal(afterRetry.state.token, 'made-up-token');
  const serverError = logoutFlow(logoutServer({ status: 500 }));
  assert.equal(await serverError.logout(), false);
  assert.equal(serverError.state.notices.length, 1);
});

test('로그아웃 응답이 20초 동안 없으면 요청을 끊고, 로컬 상태를 두고 안내를 띄우며 다시 누를 수 있다', async () => {
  mock.timers.enable({ apis: ['setTimeout'] });
  try {
    const signals = [];
    const fetchImpl = (url, { signal }) => new Promise((resolve, reject) => {
      signals.push(signal);
      signal.addEventListener('abort', () => reject(signal.reason));
    });
    const { state, logout } = logoutFlow({ options: { fetchImpl } });
    const running = logout();
    await Promise.resolve();
    assert.equal(LOGOUT_TIMEOUT_MS, 20000);
    mock.timers.tick(LOGOUT_TIMEOUT_MS - 1);
    assert.equal(signals[0].aborted, false);
    mock.timers.tick(1);
    assert.equal(signals[0].aborted, true);
    assert.equal(await running, false);
    assert.equal(state.token, 'made-up-token');
    assert.deepEqual(state.notices, [LOGOUT_FAILED_MESSAGE]);
    assert.equal(signals.length, 1);
    const again = logout();
    assert.notEqual(again, running);
    await Promise.resolve();
    assert.equal(signals.length, 2);
    mock.timers.tick(LOGOUT_TIMEOUT_MS);
    assert.equal(await again, false);
  } finally {
    mock.timers.reset();
  }
});

test('로그아웃 요청 중에 다시 눌러도 한 번만 보내고, 끝난 뒤에는 다시 보낼 수 있다', async () => {
  const server = logoutServer({ status: 503 }, { status: 503 }, { status: 200 });
  const { state, logout } = logoutFlow(server);
  const first = logout();
  const second = logout();
  assert.equal(first, second);
  assert.equal(await first, false);
  assert.equal(server.calls.length, 2);
  assert.equal(state.notices.length, 1);
  assert.equal(await logout(), true);
  assert.equal(server.calls.length, 3);
  assert.equal(state.token, '');
});

test('Retry-After는 초로 읽고, 없거나 숫자가 아니면 1초, 길어도 5초다', () => {
  assert.equal(logoutRetryDelayMs('2'), 2000);
  assert.equal(logoutRetryDelayMs('0'), 0);
  assert.equal(logoutRetryDelayMs(null), 1000);
  assert.equal(logoutRetryDelayMs(''), 1000);
  assert.equal(logoutRetryDelayMs('Wed, 21 Oct 2026 07:28:00 GMT'), 1000);
  assert.equal(logoutRetryDelayMs('-3'), 1000);
  assert.equal(logoutRetryDelayMs('120'), 5000);
});

test('useAuthSession의 logout은 실패하면 토큰을 지우지 않고 공통 안내를 띄운다', () => {
  const source = readFileSync(new URL('./useAuthSession.js', import.meta.url), 'utf8');
  const body = /const logout = useMemo\(\(\) => createLogout\(\{([\s\S]*?)\}\)/.exec(source)[1];
  assert.match(body, /request: \(\) => serverLogout\(gatewayUrl, tokenRef\.current\)/);
  assert.match(body, /onDone: expire/);
  assert.match(body, /onFailed: \(\) => showNotice\(LOGOUT_FAILED_MESSAGE\)/);
});

test('더보기 메뉴 동작은 onClick이 돌려준 Promise가 끝날 때까지 disabled다', () => {
  const source = readFileSync(new URL('../Header.jsx', import.meta.url), 'utf8');
  assert.match(source, /disabled=\{action\.disabled \|\| pendingActions\.includes\(action\.key \?\? action\.label\)\}/);
  assert.match(source, /result\.then\(settle, settle\)/);
});

test('공통 안내는 role="alert"로 그리고 닫기 버튼은 44px 이상이며 색은 토큰만 쓴다', () => {
  const script = readFileSync(new URL('../noticeElement.js', import.meta.url), 'utf8');
  assert.match(script, /setAttribute\('role', 'alert'\)/);
  assert.match(script, /textContent = message/);
  const css = readFileSync(new URL('../notice.css', import.meta.url), 'utf8');
  const close = /\.mw-notice-close \{([^}]*)\}/.exec(css)[1];
  assert.match(close, /min-width:\s*44px/);
  assert.match(close, /min-height:\s*44px/);
  assert.doesNotMatch(css, /#[0-9a-fA-F]{3,8}\b/);
});
