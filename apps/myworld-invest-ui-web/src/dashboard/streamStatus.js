/**
 * @작성자 : zemnnni
 * @파일명 : streamStatus
 * @작성일 : 2026-12-23
 * @설명 : 대시보드 실시간 연결의 표시 상태와 무응답 판정. 둘 다 순수 함수다.
 *        상태는 연결됨·재연결 중·끊김 셋뿐이고, 바뀌는 길은 nextStreamStatus 하나다.
 */

export const STREAM_STATUS = Object.freeze({
    CONNECTED: 'connected',
    RECONNECTING: 'reconnecting',
    DISCONNECTED: 'disconnected',
});

/* 연결에 일어나는 일. OPEN: 응답이 열림, LOST: 끊겼고 다시 붙을 예정, STOP: 더 붙지 않음(401·403 등, 화면이 끊음, 로그아웃) */
export const STREAM_SIGNAL = Object.freeze({ OPEN: 'open', LOST: 'lost', STOP: 'stop' });

/**
 * @설명 : 지금 상태와 일어난 일로 다음 상태를 정한다. 끊김은 마지막 상태라 그 뒤에 온 일은 무시한다
 *         (끊은 뒤 늦게 도착한 응답이 표시를 되살리지 않게).
 */
export function nextStreamStatus(current, signal) {
    if (current === STREAM_STATUS.DISCONNECTED) return STREAM_STATUS.DISCONNECTED;
    if (signal === STREAM_SIGNAL.OPEN) return STREAM_STATUS.CONNECTED;
    if (signal === STREAM_SIGNAL.LOST) return STREAM_STATUS.RECONNECTING;
    if (signal === STREAM_SIGNAL.STOP) return STREAM_STATUS.DISCONNECTED;
    return current;
}

/* 서버가 받는 interval 범위(초). myworld-invest internal/dashboard/handler.go의 Interval과 같다 */
const SERVER_INTERVAL_MIN_S = 5;
const SERVER_INTERVAL_MAX_S = 300;

/* 서버는 따로 heartbeat를 보내지 않고 interval마다 이벤트를 하나 보낸다. 그 간격의 3배 동안 조용하면 죽은 연결로 본다 */
export const IDLE_INTERVAL_MULTIPLIER = 3;
/* 한 회차가 증권사 응답을 기다리느라 늦을 수 있어, 짧은 interval에서도 이만큼은 기다린다 */
export const IDLE_MIN_MS = 30000;
/* 무응답을 살피는 간격 */
export const IDLE_TICK_MS = 5000;

/* 갱신 주기(초)로 무응답 시간 제한(ms)을 정한다 */
export function streamIdleTimeoutMs(intervalSeconds) {
    const requested = Number(intervalSeconds);
    const seconds = Math.max(SERVER_INTERVAL_MIN_S, Math.min(SERVER_INTERVAL_MAX_S, Number.isFinite(requested) ? requested : SERVER_INTERVAL_MIN_S));
    return Math.max(IDLE_MIN_MS, seconds * 1000 * IDLE_INTERVAL_MULTIPLIER);
}

export const IDLE_VERDICT = Object.freeze({ OK: 'ok', REARM: 'rearm', CUT: 'cut' });

/**
 * @설명 : 살피는 시각(now)에 연결을 끊을지 정한다.
 *         - 살핌 자체가 예정보다 한 간격 넘게 늦었으면(REARM) 탭이 숨겨져 타이머가 밀렸거나 기기가 잠들었던 것이다.
 *           그동안 온 바이트를 아직 못 읽었을 수 있으니 끊지 않고 지금부터 다시 잰다.
 *         - 제때 살폈는데 마지막 바이트 뒤로 시간 제한이 지났으면 끊는다(CUT).
 */
export function idleVerdict({ now, lastByteAt, lastTickAt, timeoutMs, tickMs }) {
    if (now - lastTickAt > tickMs * 2) return IDLE_VERDICT.REARM;
    if (now - lastByteAt >= timeoutMs) return IDLE_VERDICT.CUT;
    return IDLE_VERDICT.OK;
}
