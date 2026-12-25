/**
 * @파일명 : useAutoRefresh
 * @설명 : 목록 읽기. 켜질 때 한 번 바로 읽는다. polling이 true인 동안(실시간 연결이 끊겨 있는 동안)만
 *        30초마다, 그리고 창에 포커스가 돌아오거나 탭이 다시 보일 때 다시 읽는다. 탭이 가려져 있는 동안의 30초 주기는 건너뛴다.
 *        연결이 살아 있는 동안은 새 알림이 스트림으로 오므로 다시 읽지 않는다(lib/stream.js needsPolling).
 */
import { useEffect, useRef } from 'react';

export const REFRESH_MS = 30000;

export function useAutoRefresh(refresh, { enabled = true, polling = true } = {}) {
  const latest = useRef(refresh);
  latest.current = refresh;

  useEffect(() => {
    if (enabled) latest.current();
  }, [enabled]);

  useEffect(() => {
    if (!enabled || !polling) return undefined;
    const run = () => latest.current();
    const visible = () => document.visibilityState === 'visible';
    const onVisible = () => { if (visible()) run(); };
    const timer = window.setInterval(onVisible, REFRESH_MS);
    window.addEventListener('focus', run);
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      window.clearInterval(timer);
      window.removeEventListener('focus', run);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, [enabled, polling]);
}
