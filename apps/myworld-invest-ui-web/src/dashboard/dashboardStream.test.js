import { test } from 'node:test';
import assert from 'node:assert/strict';
import { RECONNECT_MAX_MS, openDashboardStream, reconnectDelayMs } from './dashboardStream.js';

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
        onOpen: () => log.push('open'),
        onEvent: (e) => log.push(`${e.event}:${e.data}`),
        onDisconnect: () => log.push('disconnect'),
        onStopped: () => log.push('stopped'),
        fetchImpl,
        setTimer: (fn, ms) => { delays.push(ms); fn(); },
    });
    return { run, calls, log, delays, controller };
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
    assert.equal(h.calls[0].signal, h.controller.signal);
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
    /* 이벤트를 받으면 간격이 처음으로 돌아간다 */
    assert.deepEqual(h.delays, [1000, 2000, 4000, 1000, 2000]);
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

test('갱신이 실패하면(토큰 없음·예외) 멈춘다', async () => {
    const none = harness([status(401), streamResponse([])], { refresh: async () => null });
    await none.run;
    assert.deepEqual(none.log, ['stopped']);
    assert.equal(none.calls.length, 1);

    const thrown = harness([status(401), streamResponse([])], { refresh: async () => { throw new Error('x'); } });
    await thrown.run;
    assert.deepEqual(thrown.log, ['stopped']);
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
        onOpen: () => log.push('open'),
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
        onOpen: () => {},
        onEvent: () => {},
        onDisconnect: () => controller.abort(),
        onStopped: () => assert.fail('멈춤이 아니다'),
        fetchImpl: async () => { fetchCount += 1; throw new TypeError('network'); },
        setTimer: () => {},
    });
    await run;
    assert.equal(fetchCount, 1);
});
