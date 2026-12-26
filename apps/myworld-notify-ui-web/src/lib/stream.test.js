import { test } from 'node:test';
import assert from 'node:assert/strict';
import { SSE_MAX_EVENT_CHARS } from './sse.js';
import {
  CONNECT_TIMEOUT_MS, HEARTBEAT_MS, IDLE_GRACE_MS, IDLE_MS, RECONNECTED_TEXT, RECONNECT_MAX_MS, STREAM_STATUS,
  isFatalStatus, needsPolling, openNotifyStream, reconnectDelayMs, streamNotice, trackReconnect,
} from './stream.js';

const URL_ = 'http://gateway.test/api/v1/notify/stream';
const flush = () => new Promise((resolve) => setImmediate(resolve));
const encoder = new TextEncoder();

/* 손으로 돌리는 시계와 타이머 */
function fakeClock() {
  let time = 0;
  let seq = 0;
  const timers = new Map();
  return {
    now: () => time,
    setTimer: (fn, ms) => { seq += 1; timers.set(seq, { fn, at: time + ms }); return seq; },
    clearTimer: (id) => { timers.delete(id); },
    pending: () => timers.size,
    /* ms만큼 흘린다. 그사이 울릴 타이머를 시각 순서로 울린다 */
    async advance(ms) {
      const until = time + ms;
      for (;;) {
        await flush();
        const due = [...timers].filter(([, t]) => t.at <= until).sort((a, b) => a[1].at - b[1].at)[0];
        if (!due) break;
        timers.delete(due[0]);
        time = Math.max(time, due[1].at);
        due[1].fn();
      }
      time = Math.max(time, until);
      await flush();
    },
    /* 타이머를 울리지 않고 시각만 옮긴다: 숨긴 탭·잠든 PC처럼 타이머가 늦게 울리는 상황 */
    jump(ms) { time += ms; },
  };
}

/* 지어낸 서버. 요청마다 calls에 남기고, plan에 적힌 대로 답한다 */
function fakeServer(plan) {
  const calls = [];
  const fetchImpl = (url, init) => new Promise((resolve, reject) => {
    const step = plan[calls.length] ?? { hang: true };
    const call = { url, headers: init.headers, signal: init.signal, cache: init.cache, cancelled: false };
    calls.push(call);
    if (step.fail) { reject(new TypeError('fetch failed')); return; }
    if (step.hang) {
      init.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')));
      return;
    }
    if (step.status && step.status !== 200) {
      resolve({ status: step.status, ok: false, body: { cancel: async () => { call.cancelled = true; } } });
      return;
    }
    const body = new ReadableStream({
      start(controller) {
        call.send = (text) => controller.enqueue(encoder.encode(text));
        call.close = () => controller.close();
        call.drop = () => controller.error(new TypeError('network'));
        init.signal.addEventListener('abort', () => {
          try { controller.error(new DOMException('aborted', 'AbortError')); } catch { /* 이미 닫힘 */ }
        });
      },
    });
    resolve({ status: 200, ok: true, body });
  });
  return { calls, fetchImpl };
}

function start(plan, { token = 'fake-token', refresh = async () => null } = {}) {
  const clock = fakeClock();
  const server = fakeServer(plan);
  const controller = new AbortController();
  const statuses = [];
  const events = [];
  const refreshes = [];
  const done = openNotifyStream({
    url: URL_, signal: controller.signal,
    getAccessToken: () => token,
    refreshAccessToken: () => { refreshes.push(1); return refresh(); },
    onStatus: (s) => statuses.push(s),
    onEvent: (e) => events.push(e),
    fetchImpl: server.fetchImpl, setTimer: clock.setTimer, clearTimer: clock.clearTimer, now: clock.now,
  });
  return { clock, calls: server.calls, controller, statuses, events, refreshes, done };
}

const NOTIFICATION = (id) => `id: ${id}\nevent: notification\ndata: {"id":"${id}","service":"plan"}\n\n`;
const UNREAD = 'event: unread\ndata: {"unreadCount":0,"rooms":[]}\n\n';

test('reconnectDelayMs: 1초에서 두 배씩 늘고 30초에서 멈춘다', () => {
  assert.deepEqual([0, 1, 2, 3, 4, 5, 6, 50].map(reconnectDelayMs), [1000, 2000, 4000, 8000, 16000, 30000, 30000, RECONNECT_MAX_MS]);
  assert.equal(reconnectDelayMs(-1), 1000);
});

test('isFatalStatus: 4xx는 멈추고 408·429·5xx는 다시 붙는다', () => {
  assert.deepEqual([400, 403, 404].map(isFatalStatus), [true, true, true]);
  assert.deepEqual([408, 429, 500, 503].map(isFatalStatus), [false, false, false, false]);
});

test('needsPolling: 연결이 살아 있거나 조용히 다시 붙는 동안만 다시 읽기를 멈춘다', () => {
  assert.deepEqual(
    [STREAM_STATUS.CONNECTING, STREAM_STATUS.LIVE, STREAM_STATUS.RESUMING, STREAM_STATUS.RECONNECTING, STREAM_STATUS.STOPPED].map(needsPolling),
    [true, false, false, true, true],
  );
});

test('streamNotice: 끊겼을 때만 보이고, 다시 붙기를 그만둔 뒤에는 "다시 연결하는 중"이 아니라 "끊겼어요"다', () => {
  assert.equal(streamNotice(STREAM_STATUS.CONNECTING), null);
  assert.equal(streamNotice(STREAM_STATUS.LIVE), null);
  assert.equal(streamNotice(STREAM_STATUS.RESUMING), null);
  const retrying = streamNotice(STREAM_STATUS.RECONNECTING);
  assert.ok(retrying.text.includes('다시 연결하는 중'));
  assert.equal(retrying.canRetry, false);
  const stopped = streamNotice(STREAM_STATUS.STOPPED);
  assert.ok(stopped.text.includes('끊겼어요'));
  assert.ok(!stopped.text.includes('다시 연결하는 중'));
  assert.equal(stopped.canRetry, true);
});

test('토큰은 Authorization 헤더로만 보내고 주소에는 싣지 않는다. 받은 이벤트를 차례로 넘긴다', async () => {
  const s = start([{}]);
  await flush();
  assert.equal(s.calls[0].url, URL_);
  assert.ok(!s.calls[0].url.includes('fake-token'));
  assert.deepEqual(s.calls[0].headers, { Authorization: 'Bearer fake-token', Accept: 'text/event-stream' });
  assert.equal(s.calls[0].cache, 'no-store');
  s.calls[0].send(UNREAD);
  s.calls[0].send(NOTIFICATION('01FAKEA'));
  await flush();
  assert.deepEqual(s.statuses, [STREAM_STATUS.CONNECTING, STREAM_STATUS.LIVE]);
  assert.deepEqual(s.events.map((e) => [e.event, e.id]), [['unread', ''], ['notification', '01FAKEA']]);
  s.controller.abort();
  await s.done;
});

test('다시 붙을 때 스트림으로 받은 마지막 이벤트 id를 Last-Event-ID로 보낸다. 받은 적이 없으면 넣지 않는다', async () => {
  const s = start([{}, {}, {}]);
  await flush();
  s.calls[0].send(UNREAD);
  await flush();
  s.calls[0].drop();
  await s.clock.advance(1000);
  assert.equal(s.calls.length, 2);
  assert.equal('Last-Event-ID' in s.calls[1].headers, false);
  s.calls[1].send(NOTIFICATION('01FAKEA') + NOTIFICATION('01FAKEB') + UNREAD);
  await flush();
  s.calls[1].drop();
  await s.clock.advance(1000);
  assert.equal(s.calls[2].headers['Last-Event-ID'], '01FAKEB');
  s.controller.abort();
  await s.done;
});

test('붙지 못하면 늘어나는 간격으로 다시 붙고, 이벤트를 받으면 간격이 처음으로 돌아간다', async () => {
  const s = start([{ fail: true }, { status: 503 }, { fail: true }, {}, {}]);
  await flush();
  assert.deepEqual(s.statuses, [STREAM_STATUS.CONNECTING, STREAM_STATUS.RECONNECTING]);
  await s.clock.advance(999);
  assert.equal(s.calls.length, 1);
  await s.clock.advance(1);
  assert.equal(s.calls.length, 2);
  assert.equal(s.calls[1].cancelled, true);
  await s.clock.advance(1999);
  assert.equal(s.calls.length, 2);
  await s.clock.advance(1);
  assert.equal(s.calls.length, 3);
  await s.clock.advance(4000);
  assert.equal(s.calls.length, 4);
  assert.equal(s.statuses.at(-1), STREAM_STATUS.LIVE);
  s.calls[3].send(UNREAD);
  await flush();
  s.calls[3].drop();
  await flush();
  assert.equal(s.statuses.at(-1), STREAM_STATUS.RECONNECTING);
  await s.clock.advance(1000);
  assert.equal(s.calls.length, 5);
  s.controller.abort();
  await s.done;
});

test('서버가 최대 연결 시간으로 끊으면 오류로 보이지 않고 조용히 다시 붙는다', async () => {
  const s = start([{}, {}, {}]);
  await flush();
  s.calls[0].send(UNREAD + NOTIFICATION('01FAKEA'));
  await flush();
  s.calls[0].close();
  await flush();
  assert.deepEqual(s.statuses, [STREAM_STATUS.CONNECTING, STREAM_STATUS.LIVE, STREAM_STATUS.RESUMING]);
  await s.clock.advance(1000);
  assert.equal(s.calls.length, 2);
  assert.equal(s.calls[1].headers['Last-Event-ID'], '01FAKEA');
  /* 몇 번을 되풀이해도 간격이 늘지 않고 "다시 연결하는 중"이 되지 않는다 */
  s.calls[1].send(UNREAD);
  await flush();
  s.calls[1].close();
  await s.clock.advance(1000);
  assert.equal(s.calls.length, 3);
  assert.ok(!s.statuses.includes(STREAM_STATUS.RECONNECTING));
  s.controller.abort();
  await s.done;
});

test('아무것도 못 받고 닫힌 연결은 실패로 센다: 붙자마자 닫는 서버를 쉼 없이 두드리지 않는다', async () => {
  const s = start([{}, {}, {}]);
  await flush();
  s.calls[0].close();
  await flush();
  assert.equal(s.statuses.at(-1), STREAM_STATUS.RECONNECTING);
  await s.clock.advance(1000);
  s.calls[1].close();
  await s.clock.advance(1999);
  assert.equal(s.calls.length, 2);
  await s.clock.advance(1);
  assert.equal(s.calls.length, 3);
  s.controller.abort();
  await s.done;
});

test('401이면 세션 갱신을 한 번 거쳐 새 토큰으로 바로 다시 붙는다', async () => {
  const s = start([{ status: 401 }, {}], { refresh: async () => 'fresh-token' });
  await flush();
  assert.equal(s.refreshes.length, 1);
  assert.equal(s.calls.length, 2);
  assert.equal(s.calls[1].headers.Authorization, 'Bearer fresh-token');
  assert.deepEqual(s.statuses, [STREAM_STATUS.CONNECTING, STREAM_STATUS.LIVE]);
  s.controller.abort();
  await s.done;
});

test('갱신한 뒤에도 401이면 멈춘다: 더 붙지 않고 상태는 stopped다', async () => {
  const s = start([{ status: 401 }, { status: 401 }], { refresh: async () => 'fresh-token' });
  await s.done;
  assert.equal(s.refreshes.length, 1);
  assert.equal(s.calls.length, 2);
  assert.equal(s.statuses.at(-1), STREAM_STATUS.STOPPED);
  await s.clock.advance(120000);
  assert.equal(s.calls.length, 2);
  assert.equal(s.clock.pending(), 0);
});

test('로그인이 끝났으면(갱신이 빈 값으로 끝남) 멈춘다', async () => {
  const empty = start([{ status: 401 }]);
  await empty.done;
  assert.deepEqual([empty.calls.length, empty.statuses.at(-1)], [1, STREAM_STATUS.STOPPED]);
});

test('gateway가 1분 꺼졌다 켜지고 그사이 로그인을 확인하지 못해도 멈추지 않고 스스로 다시 붙는다', async () => {
  let up = true;
  const s = start(
    [{}, { fail: true }, { status: 502 }, { status: 401 }, { status: 401 }, { fail: true }, { status: 401 }, {}],
    { refresh: async () => { if (!up) throw new Error('made-up'); return 'fresh-token'; } },
  );
  await flush();
  s.calls[0].send(UNREAD);
  await flush();
  up = false;
  s.calls[0].drop();
  await s.clock.advance(60000);
  assert.equal(s.statuses.at(-1), STREAM_STATUS.RECONNECTING);
  assert.equal(s.refreshes.length, 2);
  up = true;
  await s.clock.advance(30000);
  assert.equal(s.statuses.at(-1), STREAM_STATUS.LIVE);
  assert.ok(!s.statuses.includes(STREAM_STATUS.STOPPED));
  assert.equal(s.calls.at(-1).headers.Authorization, 'Bearer fresh-token');
  s.controller.abort();
  await s.done;
});

test('한 번 붙은 뒤의 401은 다시 갱신을 거친다', async () => {
  const s = start([{ status: 401 }, {}, { status: 401 }, {}], { refresh: async () => 'fresh-token' });
  await flush();
  s.calls[1].send(UNREAD);
  await flush();
  s.calls[1].close();
  await s.clock.advance(1000);
  assert.equal(s.refreshes.length, 2);
  assert.equal(s.calls.length, 4);
  assert.equal(s.statuses.at(-1), STREAM_STATUS.LIVE);
  s.controller.abort();
  await s.done;
});

test('요청이 틀렸다는 응답(400)이면 멈추고, 연결 수 상한(429)이면 다시 붙는다', async () => {
  const fatal = start([{ status: 400 }]);
  await fatal.done;
  assert.deepEqual([fatal.calls.length, fatal.statuses.at(-1)], [1, STREAM_STATUS.STOPPED]);
  const busy = start([{ status: 429 }, {}]);
  await flush();
  assert.equal(busy.statuses.at(-1), STREAM_STATUS.RECONNECTING);
  await busy.clock.advance(1000);
  assert.equal(busy.statuses.at(-1), STREAM_STATUS.LIVE);
  busy.controller.abort();
  await busy.done;
});

test('로그아웃(signal 끊기)하면 연결을 바로 끊고 다시 붙지 않는다', async () => {
  const s = start([{}]);
  await flush();
  s.calls[0].send(UNREAD);
  await flush();
  s.controller.abort();
  await s.done;
  assert.equal(s.calls[0].signal.aborted, true);
  const seen = s.statuses.length;
  await s.clock.advance(120000);
  assert.equal(s.calls.length, 1);
  assert.equal(s.statuses.length, seen);
  assert.equal(s.clock.pending(), 0);
});

test('다시 붙기를 기다리는 중에 로그아웃해도 바로 끝난다', async () => {
  const s = start([{ fail: true }]);
  await flush();
  s.controller.abort();
  await s.done;
  await s.clock.advance(60000);
  assert.equal(s.calls.length, 1);
  assert.equal(s.clock.pending(), 0);
});

test('무응답 시간 제한: heartbeat 세 번 동안 바이트가 없으면 끊고 다시 붙는다', async () => {
  assert.equal(IDLE_MS, HEARTBEAT_MS * 3);
  const s = start([{}, {}]);
  await flush();
  s.calls[0].send(UNREAD);
  await s.clock.advance(IDLE_MS + IDLE_GRACE_MS - 1);
  assert.equal(s.calls[0].signal.aborted, false);
  await s.clock.advance(1);
  assert.equal(s.calls[0].signal.aborted, true);
  assert.equal(s.statuses.at(-1), STREAM_STATUS.RECONNECTING);
  await s.clock.advance(1000);
  assert.equal(s.calls.length, 2);
  s.controller.abort();
  await s.done;
});

test('무응답 시간 제한: heartbeat가 오는 연결은 이벤트가 없어도 끊지 않는다', async () => {
  const s = start([{}]);
  await flush();
  for (let i = 0; i < 40; i += 1) {
    s.calls[0].send(': ping\n\n');
    await s.clock.advance(HEARTBEAT_MS);
  }
  assert.equal(s.calls[0].signal.aborted, false);
  assert.deepEqual(s.statuses, [STREAM_STATUS.CONNECTING, STREAM_STATUS.LIVE]);
  s.controller.abort();
  await s.done;
});

test('무응답 시간 제한: 숨긴 탭에서 타이머가 늦게 울려도, 받아 둔 바이트가 읽히면 멀쩡한 연결을 끊지 않는다', async () => {
  const s = start([{}]);
  await flush();
  s.calls[0].send(UNREAD);
  await flush();
  /* 탭이 얼어 있던 10분: 타이머도 읽기도 돌지 못했다. 깨어나면 밀린 타이머가 먼저 울린다 */
  s.clock.jump(600000);
  await s.clock.advance(0);
  assert.equal(s.calls[0].signal.aborted, false);
  /* 유예 시간 안에 그동안 온 heartbeat가 읽힌다 */
  s.calls[0].send(': ping\n\n');
  await s.clock.advance(IDLE_GRACE_MS);
  assert.equal(s.calls[0].signal.aborted, false);
  await s.clock.advance(IDLE_MS - IDLE_GRACE_MS - 1);
  assert.equal(s.calls[0].signal.aborted, false);
  assert.deepEqual(s.statuses, [STREAM_STATUS.CONNECTING, STREAM_STATUS.LIVE]);
  s.controller.abort();
  await s.done;
});

test('무응답 시간 제한: 깨어난 뒤에도 바이트가 없으면 유예 시간 뒤에 끊는다', async () => {
  const s = start([{}, {}]);
  await flush();
  s.clock.jump(600000);
  await s.clock.advance(IDLE_GRACE_MS - 1);
  assert.equal(s.calls[0].signal.aborted, false);
  await s.clock.advance(1);
  assert.equal(s.calls[0].signal.aborted, true);
  s.controller.abort();
  await s.done;
});

test('버퍼 상한: 끝나지 않는 이벤트가 상한을 넘으면 그 연결을 끊고 다시 붙는다. 넘친 것은 이벤트로 나오지 않는다', async () => {
  const s = start([{}, {}]);
  await flush();
  s.calls[0].send(UNREAD);
  s.calls[0].send(`data: ${'x'.repeat(SSE_MAX_EVENT_CHARS)}`);
  s.calls[0].send('x\n\n');
  await flush();
  assert.equal(s.calls[0].signal.aborted, true);
  assert.deepEqual(s.events.map((e) => e.event), ['unread']);
  assert.equal(s.statuses.at(-1), STREAM_STATUS.RECONNECTING);
  await s.clock.advance(1000);
  assert.equal(s.calls.length, 2);
  s.calls[1].send(NOTIFICATION('01FAKEA'));
  await flush();
  assert.deepEqual(s.events.map((e) => e.event), ['unread', 'notification']);
  s.controller.abort();
  await s.done;
});

test('끊긴 연결의 타이머는 남기지 않는다', async () => {
  const s = start([{}, { hang: true }]);
  await flush();
  s.calls[0].send(UNREAD);
  await flush();
  s.calls[0].close();
  await s.clock.advance(1000);
  /* 남은 것은 새로 붙는 요청의 응답 머리 시간 제한 하나뿐이다 */
  assert.equal(s.calls.length, 2);
  assert.equal(s.clock.pending(), 1);
  s.controller.abort();
  await s.done;
  assert.equal(s.clock.pending(), 0);
});

test('연결 시간 제한: 응답 머리를 30초 안에 받지 못하면 끊고 다음 재시도로 간다', async () => {
  assert.equal(CONNECT_TIMEOUT_MS, 30000);
  const s = start([{ hang: true }, { hang: true }, {}]);
  await flush();
  assert.deepEqual(s.statuses, [STREAM_STATUS.CONNECTING]);
  await s.clock.advance(CONNECT_TIMEOUT_MS - 1);
  assert.equal(s.calls[0].signal.aborted, false);
  await s.clock.advance(1);
  assert.equal(s.calls[0].signal.aborted, true);
  assert.equal(s.statuses.at(-1), STREAM_STATUS.RECONNECTING);
  /* 실패로 세어 간격이 늘어난다: 1초 뒤 두 번째, 그 요청도 30초 뒤 끊기고 2초 뒤 세 번째 */
  await s.clock.advance(1000);
  assert.equal(s.calls.length, 2);
  await s.clock.advance(CONNECT_TIMEOUT_MS);
  assert.equal(s.calls[1].signal.aborted, true);
  await s.clock.advance(1999);
  assert.equal(s.calls.length, 2);
  await s.clock.advance(1);
  assert.equal(s.calls.length, 3);
  assert.equal(s.statuses.at(-1), STREAM_STATUS.LIVE);
  s.controller.abort();
  await s.done;
});

test('연결 시간 제한: 응답 머리를 받은 뒤에는 걸리지 않는다(본문은 무응답 시간 제한이 본다)', async () => {
  const s = start([{}]);
  await flush();
  s.calls[0].send(UNREAD);
  await s.clock.advance(CONNECT_TIMEOUT_MS + 1000);
  assert.equal(s.calls[0].signal.aborted, false);
  assert.deepEqual(s.statuses, [STREAM_STATUS.CONNECTING, STREAM_STATUS.LIVE]);
  s.controller.abort();
  await s.done;
  assert.equal(s.clock.pending(), 0);
});

test('연결 시간 제한: 응답 머리를 기다리는 중에 로그아웃하면 바로 끝나고 타이머를 남기지 않는다', async () => {
  const s = start([{ hang: true }]);
  await flush();
  s.controller.abort();
  await s.done;
  await s.clock.advance(120000);
  assert.equal(s.calls.length, 1);
  assert.equal(s.clock.pending(), 0);
});

test('trackReconnect: 끊겨 보였다가 붙었을 때만 한 번 알린다', () => {
  const run = (statuses) => {
    let down = false;
    return statuses.map((status) => {
      const next = trackReconnect(down, status);
      down = next.down;
      return next.announce;
    });
  };
  const { CONNECTING, LIVE, RESUMING, RECONNECTING, STOPPED } = STREAM_STATUS;
  /* 처음 붙은 것과 조용히 다시 붙은 것은 알리지 않는다 */
  assert.deepEqual(run([CONNECTING, LIVE, RESUMING, LIVE]), [false, false, false, false]);
  /* 끊겼다가 붙으면 한 번, 그 뒤 조용히 다시 붙을 때는 또 알리지 않는다 */
  assert.deepEqual(run([CONNECTING, LIVE, RECONNECTING, RECONNECTING, LIVE, RESUMING, LIVE]), [false, false, false, false, true, false, false]);
  /* "다시 연결"을 눌러 connecting을 거쳐 붙은 것도 알린다 */
  assert.deepEqual(run([STOPPED, CONNECTING, LIVE]), [false, false, true]);
  /* 처음부터 붙지 못하다가 붙은 것도 끊겨 보였으므로 알린다 */
  assert.deepEqual(run([CONNECTING, RECONNECTING, LIVE]), [false, false, true]);
  assert.equal(RECONNECTED_TEXT, '다시 연결됐어요.');
});
