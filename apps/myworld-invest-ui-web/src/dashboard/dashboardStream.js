/**
 * @작성자 : zemnnni
 * @파일명 : dashboardStream
 * @작성일 : 2026-12-23
 * @설명 : 대시보드 실시간 스트림(SSE)을 fetch로 읽는다. 토큰은 Authorization 헤더로만 보내고 주소에는 싣지 않는다.
 *        EventSource가 해 주던 다시 붙기를 여기서 한다: 끊기면 점점 늘어나는 간격으로 다시 붙고, 붙을 때마다
 *        그때의 최신 토큰을 쓴다. 401이면 세션 갱신을 한 번 거쳐 다시 붙고, 그래도 401이면 멈춘다.
 */
import { SSE_INITIAL_STATE, parseSseChunk } from './sseParser.js';

export const RECONNECT_BASE_MS = 1000;
export const RECONNECT_MAX_MS = 30000;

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

async function readEvents(body, onEvent) {
    const reader = body.getReader();
    const decoder = new TextDecoder();
    let state = SSE_INITIAL_STATE;
    for (;;) {
        const { done, value } = await reader.read();
        if (done) return;
        const parsed = parseSseChunk(state, decoder.decode(value, { stream: true }));
        state = parsed.state;
        parsed.events.forEach(onEvent);
    }
}

/**
 * 스트림을 열고 signal이 끊길 때까지 유지한다. 돌려주는 Promise는 연결이 완전히 끝났을 때 풀린다.
 *
 * url                 — 스트림 주소(토큰 없음)
 * signal              — AbortSignal. 끊으면 연결과 다시 붙기를 모두 그만둔다
 * getAccessToken      — 지금 토큰을 돌려주는 함수. 붙을 때마다 부른다
 * refreshAccessToken  — 새 토큰(문자열) 또는 null을 돌려주는 비동기 함수(공용 세션의 갱신)
 * onOpen              — 연결됨
 * onEvent             — 이벤트 하나({ event, data })
 * onDisconnect        — 끊겼고 다시 붙을 예정
 * onStopped           — 더 붙지 않음(갱신 뒤에도 401, 또는 요청이 틀림)
 */
export async function openDashboardStream({
    url, signal, getAccessToken, refreshAccessToken,
    onOpen, onEvent, onDisconnect, onStopped,
    fetchImpl = fetch, setTimer = setTimeout,
}) {
    let attempt = 0;
    let refreshed = false;
    let nextToken = null;

    while (!signal.aborted) {
        const token = nextToken || getAccessToken();
        nextToken = null;
        let res = null;
        try {
            res = await fetchImpl(url, {
                headers: { Authorization: `Bearer ${token}`, Accept: 'text/event-stream' },
                cache: 'no-store',
                signal,
            });
        } catch { /* 네트워크 오류나 끊기. 아래에서 다시 붙을지 정한다 */ }
        if (signal.aborted) return;

        if (res && res.status === 401) {
            res.body?.cancel().catch(() => {});
            if (!refreshed) {
                refreshed = true;
                nextToken = await Promise.resolve(refreshAccessToken()).catch(() => null);
                if (signal.aborted) return;
                if (nextToken) continue;
            }
            onStopped();
            return;
        }

        if (res && res.ok && res.body) {
            refreshed = false;
            onOpen();
            try {
                await readEvents(res.body, (event) => {
                    attempt = 0;
                    onEvent(event);
                });
            } catch { /* 읽는 중 끊김 */ }
        } else if (res) {
            res.body?.cancel().catch(() => {});
            if (isFatalStatus(res.status)) {
                onStopped();
                return;
            }
        }
        if (signal.aborted) return;

        onDisconnect();
        await wait(reconnectDelayMs(attempt), signal, setTimer);
        attempt += 1;
    }
}
