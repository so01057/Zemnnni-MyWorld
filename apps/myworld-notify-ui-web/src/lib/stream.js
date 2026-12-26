/**
 * @파일명 : stream
 * @설명 : 실시간 연결(GET /api/v1/notify/stream, docs/reference/services/notify.md "실시간 연결(SSE)")을 fetch로 읽는다.
 *        토큰은 Authorization 헤더로만 보내고 주소에는 싣지 않는다. EventSource가 해 주던 일을 여기서 한다:
 *        끊기면 늘어나는 간격으로 다시 붙고, 스트림으로 받은 마지막 이벤트 id를 Last-Event-ID로 보낸다.
 *        화면(React)을 모르는 순수 모듈이라 fetch·타이머·시계를 바꿔 끼워 시험한다(stream.test.js).
 *        데스크톱 앱과 대화도 이 모듈을 그대로 쓴다.
 */
import { SSE_INITIAL_STATE, parseSseChunk } from './sse.js';

export const STREAM_PATH = '/api/v1/notify/stream';

/* 서버가 주석 줄(: ping)을 보내는 주기(NOTIFY_STREAM_HEARTBEAT_MS 기본값) */
export const HEARTBEAT_MS = 25000;
/* 이만큼 바이트가 하나도 없으면 죽은 연결로 의심한다(heartbeat 세 번) */
export const IDLE_MS = HEARTBEAT_MS * 3;
/* 의심한 뒤 끊기 전에 한 번 더 기다리는 시간. 숨긴 탭이나 잠들었던 PC는 타이머가 한꺼번에 늦게 울리고,
   그때 받아 둔 바이트는 아직 읽기 전일 수 있다. 그 바이트가 읽힐 틈을 준다 */
export const IDLE_GRACE_MS = 5000;

/* 붙는 요청이 응답 머리를 이만큼 안에 받지 못하면 끊고 다음 재시도로 간다. 본문을 읽는 동안의 제한은 위 IDLE_MS다 */
export const CONNECT_TIMEOUT_MS = 30000;

export const RECONNECT_BASE_MS = 1000;
export const RECONNECT_MAX_MS = 30000;

/*
 * 연결 상태.
 * connecting   처음 붙는 중
 * live         붙어 있음
 * resuming     서버가 정상으로 끊어(최대 연결 시간) 조용히 다시 붙는 중. 화면에는 오류로 보이지 않는다
 * reconnecting 끊겼고 다시 붙는 중
 * stopped      다시 붙기를 그만둠(로그인이 끝남, 갱신한 뒤에도 401, 또는 요청이 틀림)
 */
export const STREAM_STATUS = Object.freeze({
  CONNECTING: 'connecting', LIVE: 'live', RESUMING: 'resuming', RECONNECTING: 'reconnecting', STOPPED: 'stopped',
});

/* 다시 붙기까지 기다리는 시간. 1초에서 시작해 두 배씩 늘고 30초에서 멈춘다 */
export function reconnectDelayMs(attempt) {
  const step = Math.max(0, Math.min(attempt, 30));
  return Math.min(RECONNECT_MAX_MS, RECONNECT_BASE_MS * 2 ** step);
}

/* 다시 해도 소용없는 응답인가. 4xx는 요청이 틀린 것이라 멈추고, 잠깐 그럴 수 있는 408·429(연결 수 상한)는 다시 붙는다 */
export function isFatalStatus(status) {
  return status >= 400 && status < 500 && status !== 408 && status !== 429;
}

/* 30초 주기 다시 읽기를 돌릴 상태인가: 연결이 살아 있거나 조용히 다시 붙는 동안은 돌리지 않는다 */
export function needsPolling(status) {
  return status !== STREAM_STATUS.LIVE && status !== STREAM_STATUS.RESUMING;
}

/* 화면에 보일 연결 상태. 끊겼을 때만 보인다. 다시 붙기를 그만둔 뒤에는 "다시 연결하는 중"이 아니라 "끊김"이다 */
export function streamNotice(status) {
  if (status === STREAM_STATUS.RECONNECTING) return { text: '실시간 연결이 끊겨 다시 연결하는 중이에요. 그동안은 30초마다 확인해요.', canRetry: false };
  if (status === STREAM_STATUS.STOPPED) return { text: '실시간 연결이 끊겼어요. 30초마다 확인해요.', canRetry: true };
  return null;
}

/* 끊겨 보이는 상태인가(streamNotice가 글을 보이는 상태) */
const isDown = (status) => status === STREAM_STATUS.RECONNECTING || status === STREAM_STATUS.STOPPED;

/*
 * 끊겼다가 다시 붙었을 때 한 번 알릴지 가린다. down은 지금까지 끊겨 보였는지, status는 새 상태. { down, announce }.
 * 끊겨 보인 적이 있고 이제 붙었을 때만 announce가 true다. 처음 붙은 것과 조용히 다시 붙은 것(resuming)은 알리지 않는다.
 * "다시 연결"을 눌러 connecting을 거쳐 붙은 것은 알린다(끊겨 보이던 것이 이어진다).
 */
export function trackReconnect(down, status) {
  if (status === STREAM_STATUS.LIVE) return { down: false, announce: down };
  return { down: down || isDown(status), announce: false };
}

export const RECONNECTED_TEXT = '다시 연결됐어요.';

function wait(ms, signal, setTimer, clearTimer) {
  return new Promise((resolve) => {
    if (signal.aborted) { resolve(); return; }
    let timer = null;
    const done = () => {
      signal.removeEventListener('abort', done);
      clearTimer(timer);
      resolve();
    };
    signal.addEventListener('abort', done);
    timer = setTimer(done, ms);
  });
}

/*
 * 본문을 끝까지 읽는다. 끝난 까닭을 돌려준다:
 * closed 서버가 끊음 / idle 무응답 시간 제한 / overflow 이벤트 하나가 상한을 넘음 / error 읽는 중 끊김
 */
async function readEvents(body, conn, { onEvent, setTimer, clearTimer, now }) {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let state = SSE_INITIAL_STATE;
  let lastByteAt = now();
  let suspect = false;
  let reason = null;
  let timer = null;

  const hangUp = (why) => {
    reason = why;
    reader.cancel().catch(() => {});
    conn.abort();
  };
  const check = () => {
    const quietFor = now() - lastByteAt;
    if (quietFor < IDLE_MS) {
      suspect = false;
      timer = setTimer(check, IDLE_MS - quietFor);
    } else if (!suspect) {
      suspect = true;
      timer = setTimer(check, IDLE_GRACE_MS);
    } else {
      hangUp('idle');
    }
  };
  timer = setTimer(check, IDLE_MS);

  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (reason) return reason;
      if (done) return 'closed';
      lastByteAt = now();
      const parsed = parseSseChunk(state, decoder.decode(value, { stream: true }));
      state = parsed.state;
      parsed.events.forEach(onEvent);
      if (parsed.overflow) {
        hangUp('overflow');
        return reason;
      }
    }
  } catch {
    return reason ?? 'error';
  } finally {
    clearTimer(timer);
  }
}

/**
 * 스트림을 열고 signal이 끊길 때까지 유지한다. 돌려주는 Promise는 연결이 완전히 끝났을 때 풀린다.
 * 창이 숨겨져도 연결을 끊지 않는다(데스크톱 앱이 알림을 띄워야 한다). 끊는 것은 signal뿐이다(로그아웃, 화면 닫기).
 *
 * url                 스트림 주소(토큰 없음)
 * signal              AbortSignal. 끊으면 연결과 다시 붙기를 모두 그만둔다
 * getAccessToken      지금 토큰을 돌려주는 함수. 붙을 때마다 부른다
 * refreshAccessToken  새 토큰(문자열) 또는 빈 값(로그인이 끝남)을 돌려주는 비동기 함수. 401이면 한 번만 부른다.
 *                     확인하지 못했으면 오류를 던지고, 그때는 끊긴 것과 같게 다시 붙는다
 * onStatus            연결 상태(STREAM_STATUS)가 바뀔 때
 * onEvent             이벤트 하나({ event, id, data })
 */
export async function openNotifyStream({
  url, signal, getAccessToken, refreshAccessToken, onStatus, onEvent,
  fetchImpl = fetch, setTimer = setTimeout, clearTimer = clearTimeout, now = Date.now,
}) {
  let attempt = 0;
  let refreshed = false;
  let nextToken = null;
  /* 스트림으로 받은 마지막 이벤트 id(id는 notification에만 있다). 목록에서 본 id는 넣지 않는다 */
  let lastEventId = '';

  onStatus(STREAM_STATUS.CONNECTING);
  while (!signal.aborted) {
    const token = nextToken || getAccessToken();
    nextToken = null;
    const conn = new AbortController();
    const abortConn = () => conn.abort();
    signal.addEventListener('abort', abortConn);

    let res = null;
    let ended = 'error';
    let gotEvent = false;
    /* 응답 머리를 기다리는 시간 제한. 받지 못하면 요청을 끊어 아래의 다시 붙기로 간다(네트워크 오류와 같게 센다) */
    const connectTimer = setTimer(abortConn, CONNECT_TIMEOUT_MS);
    try {
      res = await fetchImpl(url, {
        headers: {
          Authorization: `Bearer ${token}`,
          Accept: 'text/event-stream',
          ...(lastEventId ? { 'Last-Event-ID': lastEventId } : {}),
        },
        cache: 'no-store',
        signal: conn.signal,
      });
    } catch { /* 네트워크 오류나 끊기, 응답 머리 시간 제한. 아래에서 다시 붙을지 정한다 */ }
    clearTimer(connectTimer);

    if (!signal.aborted && res && res.status === 401) {
      res.body?.cancel().catch(() => {});
      signal.removeEventListener('abort', abortConn);
      let unverified = false;
      if (!refreshed) {
        try {
          nextToken = await refreshAccessToken();
        } catch { unverified = true; }
        if (signal.aborted) return;
        if (nextToken) { refreshed = true; continue; }
      }
      if (!unverified) {
        onStatus(STREAM_STATUS.STOPPED);
        return;
      }
    } else if (!signal.aborted && res && res.ok && res.body) {
      refreshed = false;
      onStatus(STREAM_STATUS.LIVE);
      ended = await readEvents(res.body, conn, {
        setTimer, clearTimer, now,
        onEvent: (event) => {
          gotEvent = true;
          if (event.id) lastEventId = event.id;
          if (!signal.aborted) onEvent(event);
        },
      });
    } else if (res) {
      res.body?.cancel().catch(() => {});
      if (!signal.aborted && isFatalStatus(res.status)) {
        signal.removeEventListener('abort', abortConn);
        onStatus(STREAM_STATUS.STOPPED);
        return;
      }
    }
    signal.removeEventListener('abort', abortConn);
    if (signal.aborted) return;

    /* 이벤트를 받던 연결을 서버가 끊은 것(최대 연결 시간)은 오류가 아니다. 조용히, 처음 간격으로 다시 붙는다.
       아무것도 못 받고 닫힌 연결은 실패로 세어, 붙자마자 닫는 서버를 쉼 없이 두드리지 않는다 */
    const quiet = ended === 'closed' && gotEvent;
    if (gotEvent) attempt = 0;
    onStatus(quiet ? STREAM_STATUS.RESUMING : STREAM_STATUS.RECONNECTING);
    await wait(reconnectDelayMs(attempt), signal, setTimer, clearTimer);
    if (!quiet) attempt += 1;
  }
}
