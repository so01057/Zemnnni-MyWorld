/**
 * @파일명 : useNotifyStream
 * @설명 : 실시간 연결(lib/stream.js)을 로그인해 있는 동안 하나 열어 둔다. 로그아웃하면(enabled가 false) 바로 끊는다.
 *        창이 숨겨져도 끊지 않는다. 받은 이벤트는 subscribe로 건 함수들에 메시지로 넘긴다:
 *        { type: 'open' }(붙었다: 목록을 다시 읽을 때) | lib/live.js parseStreamEvent가 만든 notification·unread·reset.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { parseStreamEvent } from './lib/live.js';
import { STREAM_PATH, STREAM_STATUS, openNotifyStream } from './lib/stream.js';

export function useNotifyStream({ gatewayUrl, enabled, accessToken, refresh }) {
  const [status, setStatus] = useState(STREAM_STATUS.CONNECTING);
  /* "다시 연결"을 누르면 올려 연결을 새로 연다 */
  const [round, setRound] = useState(0);
  const listeners = useRef(new Set());
  const token = useRef(accessToken);
  token.current = accessToken;
  const latestRefresh = useRef(refresh);
  latestRefresh.current = refresh;

  const subscribe = useCallback((listener) => {
    listeners.current.add(listener);
    return () => { listeners.current.delete(listener); };
  }, []);

  useEffect(() => {
    if (!enabled) return undefined;
    const controller = new AbortController();
    const emit = (message) => { [...listeners.current].forEach((listener) => listener(message)); };
    openNotifyStream({
      url: `${gatewayUrl}${STREAM_PATH}`,
      signal: controller.signal,
      getAccessToken: () => token.current,
      refreshAccessToken: () => latestRefresh.current(),
      onStatus: (next) => {
        if (controller.signal.aborted) return;
        setStatus(next);
        /* 붙은 뒤에 목록을 읽어야 그 사이 알림을 놓치지 않는다 */
        if (next === STREAM_STATUS.LIVE) emit({ type: 'open' });
      },
      onEvent: (event) => {
        const message = parseStreamEvent(event);
        if (message) emit(message);
      },
    });
    return () => { controller.abort(); };
  }, [gatewayUrl, enabled, round]);

  const restart = useCallback(() => setRound((n) => n + 1), []);

  return { status, subscribe, restart };
}
