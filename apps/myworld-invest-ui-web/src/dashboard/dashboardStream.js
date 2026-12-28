/**
 * @작성자 : zemnnni
 * @파일명 : dashboardStream
 * @작성일 : 2026-12-23
 * @설명 : 대시보드 실시간 스트림(SSE)을 fetch로 읽는다. 토큰은 Authorization 헤더로만 보내고 주소에는 싣지 않는다.
 *        EventSource가 해 주던 다시 붙기를 여기서 한다: 끊기면 점점 늘어나는 간격으로 다시 붙고, 붙을 때마다
 *        그때의 최신 토큰을 쓴다. 401이면 세션 갱신을 한 번 거쳐 다시 붙고, 그래도 401이면 멈춘다.
 *        갱신이 오류를 던지면 로그인이 끝났는지 모르는 것이라 끊긴 것과 같게 다시 붙는다.
 *        열린 연결이 시간 제한 동안 한 바이트도 안 보내거나, 끝나지 않는 이벤트가 파서 상한을 넘으면
 *        스스로 끊고 같은 길로 다시 붙는다. 붙는 요청이 응답 머리를 CONNECT_TIMEOUT_MS 안에 받지 못해도 그렇다.
 *        표시 상태(연결됨·값이 늦음·재연결 중·끊김)는 onStatus 하나로만 알린다.
 */
import { SSE_INITIAL_STATE, parseSseChunk } from './sseParser.js';
import { IDLE_TICK_MS, IDLE_VERDICT, STREAM_SIGNAL, STREAM_STATUS, idleVerdict, nextStreamStatus } from './streamStatus.js';

export const RECONNECT_BASE_MS = 1000;
export const RECONNECT_MAX_MS = 30000;
/* 붙는 요청이 응답 머리를 이만큼 안에 받지 못하면 끊고 다음 재시도로 간다. 머리를 받은 뒤에는 무응답 시간 제한이 본다 */
export const CONNECT_TIMEOUT_MS = 30000;
/* 연결이 이보다 오래 이어지고 이벤트도 받았어야 재연결 간격을 처음으로 돌린다. 하나 주고 바로 닫는 서버를 1초마다 두드리지 않는다 */
export const STABLE_CONNECTION_MS = 10000;

const DASHBOARD_EVENT = 'dashboard';

/* 다시 붙기까지 기다리는 시간. 1초에서 시작해 두 배씩 늘고 30초에서 멈춘다 */
export function reconnectDelayMs(attempt) {
    const step = Math.max(0, Math.min(attempt, 30));
    return Math.min(RECONNECT_MAX_MS, RECONNECT_BASE_MS * 2 ** step);
}

/* 다시 시도해도 소용없는 응답인가. 4xx는 요청이 틀린 것이라 멈추고, 잠깐 그럴 수 있는 408·429는 다시 붙는다 */
function isFatalStatus(status) {
    return status >= 400 && status < 500 && status !== 408 && status !== 429;
}

function wait(ms, signal, setTimer) {
    return new Promise((resolve) => {
        if (signal.aborted) { resolve(); return; }
        const done = () => { signal.removeEventListener('abort', done); resolve(); };
        signal.addEventListener('abort', done);
        setTimer(done, ms);
    });
}

/* 본문을 읽어 이벤트를 넘긴다. 서버가 닫거나, 무응답 시간 제한이 지나거나, 파서 상한을 넘으면 돌아온다 */
async function readEvents(body, { onEvent, onOverflow, onLate, onFresh, idleTimeoutMs, lateAfterMs, setTick, clearTick, now }) {
    const reader = body.getReader();
    const decoder = new TextDecoder();
    let state = SSE_INITIAL_STATE;
    let lastByteAt = now();
    let lastTickAt = lastByteAt;
    let lastDashboardAt = lastByteAt;
    let tick = null;

    const check = () => {
        const at = now();
        const verdict = idleVerdict({ now: at, lastByteAt, lastTickAt, timeoutMs: idleTimeoutMs, tickMs: IDLE_TICK_MS });
        lastTickAt = at;
        if (verdict === IDLE_VERDICT.CUT) {
            tick = null;
            reader.cancel().catch(() => {});
            return;
        }
        if (verdict === IDLE_VERDICT.REARM) {
            lastByteAt = at;
            lastDashboardAt = at;
        } else if (at - lastDashboardAt >= lateAfterMs()) onLate();
        tick = setTick(check, IDLE_TICK_MS);
    };
    if (idleTimeoutMs > 0) tick = setTick(check, IDLE_TICK_MS);

    try {
        for (;;) {
            const { done, value } = await reader.read();
            if (done) return;
            lastByteAt = now();
            const parsed = parseSseChunk(state, decoder.decode(value, { stream: true }));
            state = parsed.state;
            parsed.events.forEach((event) => {
                if (event.event === DASHBOARD_EVENT) {
                    lastDashboardAt = now();
                    onFresh();
                }
                onEvent(event);
            });
            if (parsed.overflow) {
                onOverflow();
                reader.cancel().catch(() => {});
                return;
            }
        }
    } finally {
        if (tick !== null) clearTick(tick);
    }
}

/**
 * 스트림을 열고 signal이 끊길 때까지 유지한다. 돌려주는 Promise는 연결이 완전히 끝났을 때 풀린다.
 *
 * url                 — 스트림 주소(토큰 없음)
 * signal              — AbortSignal. 끊으면 연결과 다시 붙기를 모두 그만둔다
 * getAccessToken      — 지금 토큰을 돌려주는 함수. 붙을 때마다 부른다
 * refreshAccessToken  — 새 토큰(문자열) 또는 null(로그인이 끝남)을 돌려주는 비동기 함수(공용 세션의 갱신).
 *                       확인하지 못했으면 오류를 던진다
 * onStatus            — 표시 상태(STREAM_STATUS)가 바뀔 때마다. 시작하면 재연결 중, 열리면 연결됨,
 *                       열린 채 event:dashboard가 lateAfterMs() 동안 없으면 값이 늦음(받으면 연결됨),
 *                       더 붙지 않게 되면(아래 onStopped, signal 끊김) 끊김. 끊김 뒤에는 부르지 않는다
 * onEvent             — 이벤트 하나({ event, data })
 * onDisconnect        — 끊겼고 다시 붙을 예정
 * onStopped           — 더 붙지 않음(로그인이 끝남, 갱신 뒤에도 401, 또는 요청이 틀림)
 * idleTimeoutMs       — 열린 연결에 이 시간 동안 바이트가 안 오면 끊고 다시 붙는다. 0이면 살피지 않는다(값이 늦는지도)
 * lateAfterMs         — event:dashboard가 이만큼 없으면 늦은 것으로 볼 시간을 돌려주는 함수. 살필 때마다 부른다
 */
export async function openDashboardStream({
    url, signal, getAccessToken, refreshAccessToken,
    onStatus = () => {}, onEvent, onDisconnect, onStopped,
    idleTimeoutMs = 0, lateAfterMs = () => Infinity,
    fetchImpl = fetch, setTimer = setTimeout,
    setTick = setTimeout, clearTick = clearTimeout, now = Date.now, warn = console.warn,
}) {
    let attempt = 0;
    let refreshed = false;
    let nextToken = null;
    let warned = false;

    /* 표시 상태는 여기서만 바꾼다 */
    let status = STREAM_STATUS.RECONNECTING;
    const move = (streamSignal) => {
        const next = nextStreamStatus(status, streamSignal);
        if (next === status) return;
        status = next;
        onStatus(next);
    };
    const stop = () => move(STREAM_SIGNAL.STOP);
    const onOverflow = () => {
        if (warned) return;
        warned = true;
        warn('[dashboardStream] 끝나지 않는 이벤트가 파서 상한을 넘어 연결을 다시 엽니다');
    };

    onStatus(status);
    /* 화면이 끊으면(다른 화면, 주기 변경, 로그아웃) 그 자리에서 끊김이 된다 */
    signal.addEventListener('abort', stop);
    if (signal.aborted) stop();

    try {
        while (!signal.aborted) {
            const token = nextToken || getAccessToken();
            nextToken = null;
            let res = null;
            const connection = new AbortController();
            const hangUp = () => connection.abort();
            signal.addEventListener('abort', hangUp);
            const connectTimer = setTick(hangUp, CONNECT_TIMEOUT_MS);
            try {
                res = await fetchImpl(url, {
                    headers: { Authorization: `Bearer ${token}`, Accept: 'text/event-stream' },
                    cache: 'no-store',
                    signal: connection.signal,
                });
            } catch { /* 네트워크 오류나 끊기, 응답 머리 시간 제한. 아래에서 다시 붙을지 정한다 */ }
            clearTick(connectTimer);
            if (signal.aborted) return;

            if (res && res.status === 401) {
                res.body?.cancel().catch(() => {});
                let unverified = false;
                if (!refreshed) {
                    try {
                        nextToken = await refreshAccessToken();
                    } catch { unverified = true; }
                    if (signal.aborted) return;
                    if (nextToken) {
                        refreshed = true;
                        signal.removeEventListener('abort', hangUp);
                        continue;
                    }
                }
                if (!unverified) {
                    stop();
                    onStopped();
                    return;
                }
            } else if (res && res.ok && res.body) {
                refreshed = false;
                move(STREAM_SIGNAL.OPEN);
                const openedAt = now();
                let gotEvent = false;
                try {
                    await readEvents(res.body, {
                        onEvent: (event) => {
                            gotEvent = true;
                            onEvent(event);
                        },
                        onLate: () => move(STREAM_SIGNAL.LATE),
                        onFresh: () => move(STREAM_SIGNAL.FRESH),
                        onOverflow, idleTimeoutMs, lateAfterMs, setTick, clearTick, now,
                    });
                } catch { /* 읽는 중 끊김 */ }
                if (gotEvent && now() - openedAt > STABLE_CONNECTION_MS) attempt = 0;
            } else if (res) {
                res.body?.cancel().catch(() => {});
                if (isFatalStatus(res.status)) {
                    stop();
                    onStopped();
                    return;
                }
            }
            if (signal.aborted) return;
            signal.removeEventListener('abort', hangUp);

            move(STREAM_SIGNAL.LOST);
            onDisconnect();
            await wait(reconnectDelayMs(attempt), signal, setTimer);
            attempt += 1;
        }
    } finally {
        signal.removeEventListener('abort', stop);
    }
}
