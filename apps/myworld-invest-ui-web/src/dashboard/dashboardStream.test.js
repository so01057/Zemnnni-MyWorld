import { test } from 'node:test';
import assert from 'node:assert/strict';
import { CONNECT_TIMEOUT_MS, RECONNECT_MAX_MS, STABLE_CONNECTION_MS, openDashboardStream, reconnectDelayMs } from './dashboardStream.js';
import { SSE_MAX_PENDING_CHARS } from './sseParser.js';
import { IDLE_TICK_MS, streamIdleTimeoutMs, streamLateAfterMs } from './streamStatus.js';

const URL_NO_TOKEN = 'http://gateway.test/api/v1/invest/dashboard/stream?interval=5';
const encoder = new TextEncoder();

/* 조각들을 내보내고 닫히는 스트림 응답. 조각은 문자열이나 바이트 */
function streamResponse(chunks) {
    const body = new ReadableStream({
        start(controller) {
            chunks.forEach((chunk) => controller.enqueue(typeof chunk === 'string' ? encoder.encode(chunk) : chunk));
            controller.close();
        },
    });
    return new Response(body, { status: 200, headers: { 'Content-Type': 'text/event-stream' } });
}

const status = (code) => new Response('', { status: code });

/* 응답을 차례로 돌려주는 가짜 fetch. 다 쓰면 연결을 끊어(abort) 반복을 끝낸다. 기다림은 기록만 하고 바로 넘어간다 */
function harness(responses, { tokens = ['token-1'], refresh = async () => null } = {}) {
    const controller = new AbortController();
    const calls = [];
    const log = [];
    const statuses = [];
    const delays = [];
    let tokenIndex = 0;
    const fetchImpl = async (url, init) => {
        calls.push({ url, authorization: init.headers.Authorization, signal: init.signal });
        const next = responses.shift();
        if (next === undefined) {
            controller.abort();
            throw new DOMException('aborted', 'AbortError');
        }
        if (next instanceof Error) throw next;
        return typeof next === 'function' ? next() : next;
    };
    const run = openDashboardStream({
        url: URL_NO_TOKEN,
        signal: controller.signal,
        getAccessToken: () => tokens[Math.min(tokenIndex++, tokens.length - 1)],
        refreshAccessToken: refresh,
        onStatus: (s) => { statuses.push(s); if (s === 'connected') log.push('open'); },
        onEvent: (e) => log.push(`${e.event}:${e.data}`),
        onDisconnect: () => log.push('disconnect'),
        onStopped: () => log.push('stopped'),
        fetchImpl,
        setTimer: (fn, ms) => { delays.push(ms); fn(); },
        setTick: () => 0,
        clearTick: () => {},
    });
    return { run, calls, log, statuses, delays, controller };
}

test('다시 붙는 간격은 두 배씩 늘고 상한에서 멈춘다', () => {
    assert.deepEqual([0, 1, 2, 3, 4, 5, 6, 50].map(reconnectDelayMs), [1000, 2000, 4000, 8000, 16000, 30000, 30000, RECONNECT_MAX_MS]);
});

test('토큰은 Authorization 헤더로만 가고 주소에는 없다', async () => {
    const h = harness([streamResponse(['event:dashboard\ndata:{"a":1}\n\n'])]);
    await h.run;
    assert.equal(h.calls[0].url, URL_NO_TOKEN);
    assert.doesNotMatch(h.calls[0].url, /access_token|token-1/);
    assert.equal(h.calls[0].authorization, 'Bearer token-1');
});

test('dashboard와 서버가 보낸 error 이벤트를 차례로 넘기고 연결은 유지한다', async () => {
    const h = harness([streamResponse(['event:dashboard\ndata:{"a":1}\n\nevent:error\ndata:{"message":"m"}\n\n', 'event:dashboard\ndata:{"a":2}\n\n'])]);
    await h.run;
    assert.deepEqual(h.log, ['open', 'dashboard:{"a":1}', 'error:{"message":"m"}', 'dashboard:{"a":2}', 'disconnect']);
    assert.equal(h.calls.length, 2);
});

test('여러 바이트 글자가 조각 사이에서 잘려도 깨지지 않는다', async () => {
    const bytes = encoder.encode('event:error\ndata:{"message":"불러오지 못했습니다"}\n\n');
    const cut = 30;
    const h = harness([streamResponse([bytes.slice(0, cut), bytes.slice(cut)])]);
    await h.run;
    assert.equal(h.log[1], 'error:{"message":"불러오지 못했습니다"}');
});

test('끊기면 늘어나는 간격으로 다시 붙고 그때의 최신 토큰을 쓴다', async () => {
    const h = harness(
        [new TypeError('network'), status(502), status(503), streamResponse(['event:dashboard\ndata:1\n\n']), new TypeError('network')],
        { tokens: ['token-1', 'token-2', 'token-3', 'token-4', 'token-5', 'token-6'] },
    );
    await h.run;
    assert.deepEqual(h.log, ['disconnect', 'disconnect', 'disconnect', 'open', 'dashboard:1', 'disconnect', 'disconnect']);
    /* 이벤트를 하나 받았어도 금방 닫힌 연결은 간격을 처음으로 돌리지 않는다 */
    assert.deepEqual(h.delays, [1000, 2000, 4000, 8000, 16000]);
    assert.deepEqual(h.calls.map(c => c.authorization).slice(0, 4), ['Bearer token-1', 'Bearer token-2', 'Bearer token-3', 'Bearer token-4']);
});

test('401이면 세션을 한 번 갱신하고 새 토큰으로 바로 다시 붙는다', async () => {
    let refreshCount = 0;
    const h = harness(
        [status(401), streamResponse(['event:dashboard\ndata:1\n\n'])],
        { refresh: async () => { refreshCount += 1; return 'token-new'; } },
    );
    await h.run;
    assert.equal(refreshCount, 1);
    assert.deepEqual(h.calls.map(c => c.authorization).slice(0, 2), ['Bearer token-1', 'Bearer token-new']);
    assert.deepEqual(h.log.slice(0, 2), ['open', 'dashboard:1']);
    assert.deepEqual(h.delays, [1000]);
});

test('갱신한 뒤에도 401이면 멈추고 다시 붙지 않는다', async () => {
    let refreshCount = 0;
    const h = harness(
        [status(401), status(401), streamResponse(['event:dashboard\ndata:1\n\n'])],
        { refresh: async () => { refreshCount += 1; return 'token-new'; } },
    );
    await h.run;
    assert.equal(refreshCount, 1);
    assert.equal(h.calls.length, 2);
    assert.deepEqual(h.log, ['stopped']);
    assert.deepEqual(h.delays, []);
});

test('로그인이 끝났으면(갱신이 토큰 없이 끝남) 멈춘다', async () => {
    const none = harness([status(401), streamResponse([])], { refresh: async () => null });
    await none.run;
    assert.deepEqual(none.log, ['stopped']);
    assert.equal(none.calls.length, 1);
});

test('로그인을 확인하지 못하면(갱신이 오류로 끝남) 끊긴 것과 같게 다시 붙고, 그 뒤의 401에서 다시 갱신한다', async () => {
    let refreshCount = 0;
    const h = harness(
        [
            streamResponse(['event:dashboard\ndata:1\n\n']), status(401), status(401), new TypeError('network'), status(401),
            streamResponse(['event:dashboard\ndata:2\n\n']),
        ],
        { refresh: async () => { refreshCount += 1; if (refreshCount < 3) throw new Error('made-up'); return 'token-new'; } },
    );
    await h.run;
    assert.deepEqual(h.log, ['open', 'dashboard:1', 'disconnect', 'disconnect', 'disconnect', 'disconnect', 'open', 'dashboard:2', 'disconnect']);
    assert.deepEqual(h.delays, [1000, 2000, 4000, 8000, 16000]);
    assert.equal(h.calls[5].authorization, 'Bearer token-new');
    /* 끊김(더 붙지 않음)은 화면이 끊은 마지막에만 나온다 */
    assert.deepEqual(h.statuses, ['reconnecting', 'connected', 'reconnecting', 'connected', 'reconnecting', 'disconnected']);
});

test('한 번 붙은 뒤의 401은 다시 한 번 갱신할 수 있다', async () => {
    let refreshCount = 0;
    const h = harness(
        [status(401), streamResponse(['event:dashboard\ndata:1\n\n']), status(401), streamResponse(['event:dashboard\ndata:2\n\n'])],
        { refresh: async () => { refreshCount += 1; return `token-new-${refreshCount}`; } },
    );
    await h.run;
    assert.equal(refreshCount, 2);
    assert.deepEqual(h.log.filter(l => l.startsWith('dashboard')), ['dashboard:1', 'dashboard:2']);
});

test('요청이 틀렸다는 응답(400·403·404)이면 멈춘다', async () => {
    for (const code of [400, 403, 404]) {
        const h = harness([status(code), streamResponse([])]);
        await h.run;
        assert.deepEqual(h.log, ['stopped'], `status=${code}`);
        assert.equal(h.calls.length, 1);
    }
});

test('끊으면(abort) 읽기와 다시 붙기를 그만두고 아무것도 더 알리지 않는다', async () => {
    const controller = new AbortController();
    const log = [];
    let fetchCount = 0;
    const fetchImpl = async (url, init) => {
        fetchCount += 1;
        const body = new ReadableStream({
            start(c) {
                c.enqueue(encoder.encode('event:dashboard\ndata:1\n\n'));
                init.signal.addEventListener('abort', () => c.error(new DOMException('aborted', 'AbortError')));
            },
        });
        return new Response(body, { status: 200 });
    };
    const run = openDashboardStream({
        url: URL_NO_TOKEN,
        signal: controller.signal,
        getAccessToken: () => 'token-1',
        refreshAccessToken: async () => null,
        onStatus: (s) => { if (s === 'connected') log.push('open'); },
        onEvent: (e) => { log.push(e.event); controller.abort(); },
        onDisconnect: () => log.push('disconnect'),
        onStopped: () => log.push('stopped'),
        fetchImpl,
        setTimer: () => assert.fail('끊긴 뒤에는 기다리지 않는다'),
    });
    await run;
    assert.deepEqual(log, ['open', 'dashboard']);
    assert.equal(fetchCount, 1);
});

test('기다리는 중에 끊으면 바로 끝난다', async () => {
    const controller = new AbortController();
    let fetchCount = 0;
    const run = openDashboardStream({
        url: URL_NO_TOKEN,
        signal: controller.signal,
        getAccessToken: () => 'token-1',
        refreshAccessToken: async () => null,
        onEvent: () => {},
        onDisconnect: () => controller.abort(),
        onStopped: () => assert.fail('멈춤이 아니다'),
        fetchImpl: async () => { fetchCount += 1; throw new TypeError('network'); },
        setTimer: () => {},
    });
    await run;
    assert.equal(fetchCount, 1);
});

/* ── 표시 상태: 연결됨·재연결 중·끊김 ── */

test('붙는 동안은 재연결 중, 열리면 연결됨, 끊겨서 다시 붙는 동안은 재연결 중이다', async () => {
    const h = harness([new TypeError('network'), streamResponse(['event:dashboard\ndata:1\n\n'])]);
    await h.run;
    assert.deepEqual(h.statuses.slice(0, 3), ['reconnecting', 'connected', 'reconnecting']);
});

test('갱신한 뒤에도 401이라 멈추면 표시는 재연결 중이 아니라 끊김이다', async () => {
    const h = harness([status(401), status(401)], { refresh: async () => 'token-new' });
    await h.run;
    assert.deepEqual(h.statuses, ['reconnecting', 'disconnected']);
});

test('갱신이 실패해 멈추면 끊김이다', async () => {
    const h = harness([status(401)], { refresh: async () => null });
    await h.run;
    assert.deepEqual(h.statuses, ['reconnecting', 'disconnected']);
});

test('붙어 있다가 403으로 멈추면 끊김이다', async () => {
    const h = harness([streamResponse(['event:dashboard\ndata:1\n\n']), status(403), streamResponse([])]);
    await h.run;
    assert.deepEqual(h.statuses, ['reconnecting', 'connected', 'reconnecting', 'disconnected']);
    assert.equal(h.calls.length, 2);
});

test('화면이 끊으면(abort) 그 자리에서 끊김이 되고 그 뒤에는 상태를 더 알리지 않는다', async () => {
    const controller = new AbortController();
    const statuses = [];
    let release = null;
    const fetchImpl = async (url, init) => {
        const body = new ReadableStream({
            start(c) {
                c.enqueue(encoder.encode('event:dashboard\ndata:1\n\n'));
                release = () => c.error(new DOMException('aborted', 'AbortError'));
                init.signal.addEventListener('abort', release);
            },
        });
        return new Response(body, { status: 200 });
    };
    let seen = null;
    const received = new Promise((resolve) => { seen = resolve; });
    const run = openDashboardStream({
        url: URL_NO_TOKEN,
        signal: controller.signal,
        getAccessToken: () => 'token-1',
        refreshAccessToken: async () => null,
        onStatus: (s) => statuses.push(s),
        onEvent: seen,
        onDisconnect: () => assert.fail('끊은 뒤에는 다시 붙지 않는다'),
        onStopped: () => assert.fail('멈춤 알림이 아니다'),
        fetchImpl,
        setTick: () => 0,
        clearTick: () => {},
    });
    await received;
    assert.deepEqual(statuses, ['reconnecting', 'connected']);
    controller.abort();
    /* 반복이 끝나기를 기다리지 않아도 이미 끊김이다 */
    assert.deepEqual(statuses, ['reconnecting', 'connected', 'disconnected']);
    await run;
    assert.deepEqual(statuses, ['reconnecting', 'connected', 'disconnected']);
});

test('다시 붙기를 기다리는 중에 끊어도 끊김이다', async () => {
    const controller = new AbortController();
    const statuses = [];
    await openDashboardStream({
        url: URL_NO_TOKEN,
        signal: controller.signal,
        getAccessToken: () => 'token-1',
        refreshAccessToken: async () => null,
        onStatus: (s) => statuses.push(s),
        onEvent: () => {},
        onDisconnect: () => controller.abort(),
        onStopped: () => {},
        fetchImpl: async () => { throw new TypeError('network'); },
        setTimer: () => {},
    });
    assert.deepEqual(statuses, ['reconnecting', 'disconnected']);
});

/* ── 무응답 시간 제한 ── */

/* 열리기만 하고 아무것도 보내지 않는 응답. 읽기를 취소하면 cancelled가 true가 된다 */
function silentResponse(first = []) {
    const probe = { cancelled: false };
    const body = new ReadableStream({
        start(c) { first.forEach((chunk) => c.enqueue(encoder.encode(chunk))); },
        cancel() { probe.cancelled = true; },
    });
    return { probe, response: new Response(body, { status: 200 }) };
}

/* 손으로 돌리는 시계와 살핌 타이머 */
function clock() {
    let nowMs = 1_000_000;
    let pending = null;
    return {
        now: () => nowMs,
        setTick: (fn) => { pending = fn; return 1; },
        clearTick: () => { pending = null; },
        hasTick: () => pending !== null,
        /* ms만큼 지난 뒤 살핌 한 번 */
        async tick(ms = IDLE_TICK_MS) {
            nowMs += ms;
            const fn = pending;
            pending = null;
            fn();
            await new Promise((resolve) => setImmediate(resolve));
        },
    };
}

function idleHarness(responses, time, { idleTimeoutMs = 30000 } = {}) {
    const controller = new AbortController();
    const log = [];
    let fetchCount = 0;
    const run = openDashboardStream({
        url: URL_NO_TOKEN,
        signal: controller.signal,
        getAccessToken: () => 'token-1',
        refreshAccessToken: async () => null,
        onStatus: (s) => log.push(s),
        onEvent: (e) => log.push(`${e.event}:${e.data}`),
        onDisconnect: () => log.push('disconnect'),
        onStopped: () => log.push('stopped'),
        idleTimeoutMs,
        fetchImpl: async () => {
            fetchCount += 1;
            const next = responses.shift();
            if (next === undefined) { controller.abort(); throw new DOMException('aborted', 'AbortError'); }
            return next;
        },
        setTimer: (fn) => fn(),
        setTick: time.setTick,
        clearTick: time.clearTick,
        now: time.now,
    });
    return { run, log, controller, fetchCount: () => fetchCount };
}

const settle = () => new Promise((resolve) => setImmediate(resolve));

test('열린 연결이 시간 제한 동안 한 바이트도 안 보내면 끊고 다시 붙는다', async () => {
    const time = clock();
    const silent = silentResponse(['event:dashboard\ndata:1\n\n']);
    const h = idleHarness([silent.response], time);
    await settle();
    assert.deepEqual(h.log, ['reconnecting', 'connected', 'dashboard:1']);

    /* 25초까지는 그대로 둔다 */
    for (let i = 0; i < 5; i += 1) await time.tick();
    assert.equal(silent.probe.cancelled, false);
    assert.equal(h.fetchCount(), 1);

    /* 30초째 살핌에서 끊고 재연결 길로 간다 */
    await time.tick();
    await h.run;
    assert.equal(silent.probe.cancelled, true);
    assert.equal(h.fetchCount(), 2);
    assert.deepEqual(h.log.slice(3, 5), ['reconnecting', 'disconnect']);
    assert.equal(time.hasTick(), false);
});

test('바이트가 오면(주석 줄이라도) 시간을 다시 잰다', async () => {
    const time = clock();
    let push = null;
    let fail = null;
    const probe = { cancelled: false };
    const body = new ReadableStream({
        start(c) { push = (t) => c.enqueue(encoder.encode(t)); fail = () => c.error(new DOMException('aborted', 'AbortError')); },
        cancel() { probe.cancelled = true; },
    });
    const h = idleHarness([new Response(body, { status: 200 })], time);
    await settle();
    for (let round = 0; round < 4; round += 1) {
        for (let i = 0; i < 5; i += 1) await time.tick();
        push(': keep\n');
        await settle();
    }
    assert.equal(probe.cancelled, false);
    assert.equal(h.fetchCount(), 1);
    h.controller.abort();
    fail();
    await h.run;
});

test('탭이 숨겨져 살핌이 늦게 돌면 멀쩡한 연결을 끊지 않고 그때부터 다시 잰다', async () => {
    const time = clock();
    const silent = silentResponse();
    const h = idleHarness([silent.response], time);
    await settle();

    /* 타이머가 10분 밀렸다 돌아왔다. 시간 제한은 훌쩍 넘었지만 끊지 않는다 */
    await time.tick(10 * 60 * 1000);
    assert.equal(silent.probe.cancelled, false);

    /* 돌아온 뒤로 25초는 그대로, 30초가 차면 끊는다 */
    for (let i = 0; i < 5; i += 1) await time.tick();
    assert.equal(silent.probe.cancelled, false);
    await time.tick();
    await h.run;
    assert.equal(silent.probe.cancelled, true);
    assert.equal(h.fetchCount(), 2);
});

test('연결이 끝나면 살핌 타이머를 치운다', async () => {
    const time = clock();
    const h = idleHarness([streamResponse(['event:dashboard\ndata:1\n\n'])], time);
    await h.run;
    assert.equal(time.hasTick(), false);
});

/* ── 파서 버퍼 상한 ── */

test('줄바꿈 없이 상한을 넘게 오면 버리고 끊은 뒤 다시 붙고, 내용 없이 한 번만 경고한다', async () => {
    const warnings = [];
    const controller = new AbortController();
    const log = [];
    let fetchCount = 0;
    const probes = [];
    const flood = () => {
        const probe = { cancelled: false, pulls: 0 };
        probes.push(probe);
        const piece = encoder.encode('data:' + 'x'.repeat(256 * 1024));
        const body = new ReadableStream({
            pull(c) { probe.pulls += 1; c.enqueue(piece); },
            cancel() { probe.cancelled = true; },
        }, { highWaterMark: 0 });
        return new Response(body, { status: 200 });
    };
    await openDashboardStream({
        url: URL_NO_TOKEN,
        signal: controller.signal,
        getAccessToken: () => 'token-1',
        refreshAccessToken: async () => null,
        onStatus: (s) => log.push(s),
        onEvent: () => assert.fail('끝나지 않은 이벤트는 넘기지 않는다'),
        onDisconnect: () => log.push('disconnect'),
        onStopped: () => assert.fail('멈춤이 아니다'),
        fetchImpl: async () => {
            fetchCount += 1;
            if (fetchCount > 2) { controller.abort(); throw new DOMException('aborted', 'AbortError'); }
            return flood();
        },
        setTimer: (fn) => fn(),
        setTick: () => 0,
        clearTick: () => {},
        warn: (...args) => warnings.push(args),
    });
    assert.equal(fetchCount, 3);
    assert.deepEqual(probes.map(p => p.cancelled), [true, true]);
    /* 상한(1MiB)을 넘는 조각까지만 읽고 멈춘다 */
    probes.forEach((p) => assert.ok(p.pulls * 256 * 1024 <= SSE_MAX_PENDING_CHARS + 2 * 256 * 1024, `pulls=${p.pulls}`));
    assert.deepEqual(log.slice(0, 5), ['reconnecting', 'connected', 'reconnecting', 'disconnect', 'connected']);
    assert.equal(warnings.length, 1);
    assert.equal(warnings[0].length, 1);
    assert.doesNotMatch(warnings[0][0], /xxxx/);
});

/* ── 가짜 시계: 응답 머리 시간 제한, 재연결 간격, 값이 늦음 ── */

/* 모든 타이머와 시각이 한 시계를 쓴다. answers는 요청마다의 답이다: 'hang'이면 머리가 오지 않고, 그 밖은 열린 연결이 된다 */
function timeline(answers, { interval = 5, marketState = null } = {}) {
    let time = 0;
    let seq = 0;
    const timers = new Map();
    const setTimer = (fn, ms) => { seq += 1; timers.set(seq, { fn, at: time + ms }); return seq; };
    const clearTimer = (id) => timers.delete(id);
    const controller = new AbortController();
    const connections = [];
    const statuses = [];
    const run = openDashboardStream({
        url: URL_NO_TOKEN,
        signal: controller.signal,
        getAccessToken: () => 'token-1',
        refreshAccessToken: async () => null,
        onStatus: (s) => statuses.push(s),
        onEvent: () => {},
        onDisconnect: () => {},
        onStopped: () => assert.fail('멈춤이 아니다'),
        idleTimeoutMs: streamIdleTimeoutMs(interval),
        lateAfterMs: () => streamLateAfterMs(interval, marketState),
        fetchImpl: (url, { signal }) => {
            const connection = { at: time, signal };
            connections.push(connection);
            const answer = answers.shift();
            return new Promise((resolve, reject) => {
                signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')));
                if (answer === 'hang') return;
                const body = new ReadableStream({
                    start(c) {
                        connection.send = (text) => c.enqueue(encoder.encode(text));
                        connection.close = () => c.close();
                        signal.addEventListener('abort', () => { try { c.error(new DOMException('aborted', 'AbortError')); } catch { /* 이미 닫힘 */ } });
                    },
                });
                resolve(new Response(body, { status: 200 }));
                answer?.(connection);
            });
        },
        setTimer, setTick: setTimer, clearTick: clearTimer, now: () => time,
    });
    /* ms만큼 흘린다. 그사이 울릴 타이머를 시각 순서로 울린다 */
    const pass = async (ms) => {
        const until = time + ms;
        for (;;) {
            await settle();
            const due = [...timers].filter(([, t]) => t.at <= until).sort((a, b) => a[1].at - b[1].at)[0];
            if (!due) break;
            timers.delete(due[0]);
            time = Math.max(time, due[1].at);
            due[1].fn();
        }
        time = until;
        await settle();
    };
    return {
        connections, statuses, pass,
        starts: () => connections.map((c) => c.at),
        /* 연결 하나를 ms 동안 이어 간다. 15초마다 주석 줄이 오고 beat가 더 할 일을 한다 */
        async keep(connection, ms, beat = () => {}) {
            for (let done = 0; done < ms; done += 5000) {
                if (done % 15000 === 0) connection.send(':\n\n');
                beat(connection);
                await pass(5000);
            }
        },
        async end() { controller.abort(); await run; assert.equal(controller.signal.aborted, true); },
    };
}

const DASHBOARD = 'event:dashboard\ndata:{}\n\n';
const QUOTE = 'event:quote\ndata:{}\n\n';

test('응답 머리가 30초 안에 오지 않으면 끊고, 실패로 세어 늘어나는 간격으로 다시 붙는다', async () => {
    assert.equal(CONNECT_TIMEOUT_MS, 30000);
    const t = timeline(['hang', 'hang', (c) => c.send(DASHBOARD)]);
    await t.pass(29999);
    assert.equal(t.connections[0].signal.aborted, false);
    await t.pass(1);
    assert.equal(t.connections[0].signal.aborted, true);
    /* 30초 + 1초 뒤 두 번째, 그 요청도 30초 뒤 끊기고 2초 뒤 세 번째 */
    await t.pass(33000);
    assert.deepEqual(t.starts(), [0, 31000, 63000]);
    assert.deepEqual(t.statuses, ['reconnecting', 'connected']);
    /* 머리를 받은 뒤에는 이 제한이 걸리지 않는다 */
    await t.keep(t.connections[2], 60000);
    assert.equal(t.connections[2].signal.aborted, false);
    await t.end();
});

test('하나 주고 바로 닫는 서버에는 1·2·4…30초로 늘어나는 간격으로 붙는다', async () => {
    const t = timeline(Array.from({ length: 9 }, () => (c) => { c.send(DASHBOARD); c.close(); }));
    await t.pass(121000);
    const starts = t.starts();
    assert.deepEqual(starts.slice(1).map((at, i) => at - starts[i]), [1000, 2000, 4000, 8000, 16000, 30000, 30000, 30000]);
    await t.end();
});

test('10초 넘게 이어지며 이벤트를 준 연결이 닫히면 1초 뒤에 다시 붙는다', async () => {
    assert.equal(STABLE_CONNECTION_MS, 10000);
    const brief = (c) => { c.send(DASHBOARD); c.close(); };
    const t = timeline([brief, brief, (c) => c.send(DASHBOARD), (c) => c.send(':\n\n'), brief]);
    await t.pass(3000);
    const long = t.connections[2];
    await t.keep(long, 30 * 60 * 1000, (c) => c.send(DASHBOARD));
    long.close();
    await t.pass(1000);
    assert.equal(t.connections.length, 4);
    assert.equal(t.connections[3].at - long.at, 30 * 60 * 1000 + 1000);
    /* 이벤트 없이 주석 줄만 온 연결은 오래 이어졌어도 간격을 돌리지 않는다 */
    await t.keep(t.connections[3], 20000);
    t.connections[3].close();
    await t.pass(1999);
    assert.equal(t.connections.length, 4);
    await t.pass(1);
    assert.equal(t.connections.length, 5);
    await t.end();
});

test('연결은 살아 있는데 대시보드만 60초 동안 안 오면 값이 늦음이 되고, 받으면 돌아온다', async () => {
    const t = timeline([(c) => c.send(DASHBOARD)]);
    const [connection] = t.connections;
    /* 시세는 와도 대시보드가 아니다 */
    await t.keep(connection, 55000, (c) => c.send(QUOTE));
    assert.deepEqual(t.statuses, ['reconnecting', 'connected']);
    await t.keep(connection, 5000);
    assert.deepEqual(t.statuses, ['reconnecting', 'connected', 'late']);
    await t.keep(connection, 60000);
    assert.equal(connection.signal.aborted, false);
    assert.equal(t.connections.length, 1);
    connection.send(DASHBOARD);
    await t.pass(0);
    assert.deepEqual(t.statuses, ['reconnecting', 'connected', 'late', 'connected']);
    await t.end();
});

test('대시보드가 제때 오면 시세가 하나도 없어도(장이 닫힘) 늦은 것이 아니다', async () => {
    const t = timeline([(c) => c.send(DASHBOARD)]);
    await t.keep(t.connections[0], 5 * 60 * 1000, (c) => c.send(DASHBOARD));
    assert.deepEqual(t.statuses, ['reconnecting', 'connected']);
    await t.end();

    /* 두 시장이 모두 닫히면 서버가 회차를 60초 넘게 늦춘다. 그 간격은 늦은 것이 아니다 */
    const closed = { KR: { state: 'CLOSED' }, US: { state: 'CLOSED' } };
    const night = timeline([(c) => c.send(DASHBOARD)], { marketState: closed });
    for (let round = 0; round < 3; round += 1) {
        await night.keep(night.connections[0], 65000);
        night.connections[0].send(DASHBOARD);
    }
    assert.deepEqual(night.statuses, ['reconnecting', 'connected']);
    await night.keep(night.connections[0], 180000);
    assert.equal(night.statuses.at(-1), 'late');
    await night.end();
});
