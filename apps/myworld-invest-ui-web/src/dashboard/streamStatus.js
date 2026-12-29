/**
 * @작성자 : zemnnni
 * @파일명 : streamStatus
 * @작성일 : 2026-12-23
 * @설명 : 대시보드 실시간 연결의 표시 상태와 무응답 판정. 둘 다 순수 함수다.
 *        상태는 연결됨·값이 늦음·재연결 중·끊김 넷뿐이고, 바뀌는 길은 nextStreamStatus 하나다.
 *        화면 읽기 프로그램에 알릴 글은 nextStreamAnnouncement가 상태가 바뀔 때만 정한다.
 */

export const STREAM_STATUS = Object.freeze({
    CONNECTED: 'connected',
    LATE: 'late',
    RECONNECTING: 'reconnecting',
    DISCONNECTED: 'disconnected',
});

/* 연결에 일어나는 일. OPEN: 응답이 열림, LATE: 열려 있지만 대시보드가 오래 안 옴, FRESH: 대시보드를 받음,
   LOST: 끊겼고 다시 붙을 예정, STOP: 더 붙지 않음(401·403 등, 화면이 끊음, 로그아웃) */
export const STREAM_SIGNAL = Object.freeze({ OPEN: 'open', LATE: 'late', FRESH: 'fresh', LOST: 'lost', STOP: 'stop' });

/**
 * @설명 : 지금 상태와 일어난 일로 다음 상태를 정한다. 끊김은 마지막 상태라 그 뒤에 온 일은 무시한다
 *         (끊은 뒤 늦게 도착한 응답이 표시를 되살리지 않게).
 */
export function nextStreamStatus(current, signal) {
    if (current === STREAM_STATUS.DISCONNECTED) return STREAM_STATUS.DISCONNECTED;
    if (signal === STREAM_SIGNAL.OPEN) return STREAM_STATUS.CONNECTED;
    if (signal === STREAM_SIGNAL.LATE && current === STREAM_STATUS.CONNECTED) return STREAM_STATUS.LATE;
    if (signal === STREAM_SIGNAL.FRESH && current === STREAM_STATUS.LATE) return STREAM_STATUS.CONNECTED;
    if (signal === STREAM_SIGNAL.LOST) return STREAM_STATUS.RECONNECTING;
    if (signal === STREAM_SIGNAL.STOP) return STREAM_STATUS.DISCONNECTED;
    return current;
}

/* 연결은 살아 있지만 값이 멈췄다. 머리말과 폰의 안내, 알림 칸이 같은 글을 쓴다 */
export const LATE_TEXT = '값이 늦어지고 있어요';

const two = (n) => String(n).padStart(2, '0');

/**
 * @설명 : 늦음 글에 적을 시각. updatedText는 마지막으로 대시보드를 받은 시각의 글이다. 시세가 얹힌 동안(quoted)은 현재가가 그보다 새것이라,
 *         그 시각이 잔고를 읽은 때임을 함께 적는다. 머리말이 넓어지지 않게 이때는 시:분만 적는다.
 */
export function lateTimeText(lastUpdated, updatedText, quoted) {
    return quoted && lastUpdated ? `잔고 ${two(lastUpdated.getHours())}:${two(lastUpdated.getMinutes())}` : updatedText;
}

export const STREAM_ANNOUNCEMENT = Object.freeze({
    DISCONNECTED: '실시간 연결이 끊겼어요',
    RECONNECTING: '실시간으로 다시 연결하는 중이에요',
    RECONNECTED: '다시 연결됐어요',
    LATE: LATE_TEXT,
    FRESH: '값을 다시 받고 있어요',
});

/**
 * @설명 : 늘 있는 알림 칸(role="status")에 넣을 글을 정한다. message는 지금 칸에 있는 글이다.
 *         상태가 그대로면 글도 그대로라 되풀이해 읽히지 않는다. 처음 붙는 동안과 처음 연결됐을 때는 알리지 않고,
 *         연결이 끊긴 일과 그 뒤에 이어지는 일(다시 연결하는 중, 다시 연결됨), 값이 늦어진 일과 다시 온 일만 알린다.
 */
export function nextStreamAnnouncement(message, previous, next) {
    if (previous === next) return message;
    if (next === STREAM_STATUS.DISCONNECTED) return STREAM_ANNOUNCEMENT.DISCONNECTED;
    if (next === STREAM_STATUS.RECONNECTING) {
        return previous === STREAM_STATUS.CONNECTED || previous === STREAM_STATUS.LATE || message ? STREAM_ANNOUNCEMENT.RECONNECTING : '';
    }
    if (next === STREAM_STATUS.LATE) return STREAM_ANNOUNCEMENT.LATE;
    if (next === STREAM_STATUS.CONNECTED && previous === STREAM_STATUS.LATE) return STREAM_ANNOUNCEMENT.FRESH;
    if (next === STREAM_STATUS.CONNECTED) return message ? STREAM_ANNOUNCEMENT.RECONNECTED : '';
    return message;
}

/* 서버가 받는 interval 범위(초). myworld-invest internal/dashboard/handler.go의 Interval과 같다 */
const SERVER_INTERVAL_MIN_S = 5;
const SERVER_INTERVAL_MAX_S = 300;

/* 서버는 interval마다 이벤트를 하나 보내고, 그 사이에도 15초마다 주석 줄을 보낸다(internal/dashboard의 StreamBeat).
   주석 줄도 바이트이므로 interval의 3배 동안 그마저 없으면 죽은 연결로 본다 */
export const IDLE_INTERVAL_MULTIPLIER = 3;
/* 한 회차가 증권사 응답을 기다리느라 늦을 수 있어, 짧은 interval에서도 이만큼은 기다린다 */
export const IDLE_MIN_MS = 30000;
/* 무응답을 살피는 간격 */
export const IDLE_TICK_MS = 5000;

/* 서버가 실제로 쓰는 주기(초) */
function serverInterval(intervalSeconds) {
    const requested = Number(intervalSeconds);
    return Math.max(SERVER_INTERVAL_MIN_S, Math.min(SERVER_INTERVAL_MAX_S, Number.isFinite(requested) ? requested : SERVER_INTERVAL_MIN_S));
}

/* 갱신 주기(초)로 무응답 시간 제한(ms)을 정한다 */
export function streamIdleTimeoutMs(intervalSeconds) {
    return Math.max(IDLE_MIN_MS, serverInterval(intervalSeconds) * 1000 * IDLE_INTERVAL_MULTIPLIER);
}

/* 대시보드가 이만큼은 안 와야 늦은 것으로 본다 */
export const LATE_MIN_MS = 60000;
/* 두 시장이 모두 닫혀 있으면 서버는 회차를 이보다 자주 보내지 않는다(internal/dashboard의 closedEvery) */
const CLOSED_INTERVAL_S = 60;
const MARKET_CLOSED = 'CLOSED';
const MARKET_OPEN = 'OPEN';
const MARKET_OF = Object.freeze({ KRW: 'KR', USD: 'US' });

/**
 * @설명 : 대시보드가 얼마 동안 안 오면 늦은 것인가(ms). 갱신 주기의 3배, 적어도 60초다. marketState는 마지막 대시보드의 것이다.
 *         두 시장이 모두 닫힌 동안은 서버가 늦춘 주기로 센다. 시세(event:quote)가 없는 것은 늦은 것이 아니다.
 */
export function streamLateAfterMs(intervalSeconds, marketState) {
    const closed = marketState?.KR?.state === MARKET_CLOSED && marketState?.US?.state === MARKET_CLOSED;
    const seconds = Math.max(serverInterval(intervalSeconds), closed ? CLOSED_INTERVAL_S : 0);
    return Math.max(LATE_MIN_MS, seconds * 1000 * IDLE_INTERVAL_MULTIPLIER);
}

/* 가진 종목이 있는 시장 가운데 하나라도 열려 있는가. marketState가 없거나 모르는 값이면 열린 것으로 보지 않는다 */
export function heldMarketOpen(dashboard) {
    return (dashboard?.positions ?? []).some((p) => dashboard.marketState?.[MARKET_OF[p.currency]]?.state === MARKET_OPEN);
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
