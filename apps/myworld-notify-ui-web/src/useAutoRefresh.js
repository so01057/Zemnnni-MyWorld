/**
 * @파일명 : useAutoRefresh
 * @설명 : 새 알림 받기. 실시간 연결이 생기기 전까지 30초마다, 그리고 창에 포커스가 돌아오거나 탭이 다시 보일 때 다시 읽는다.
 *        켜질 때 한 번 바로 부른다. 탭이 가려져 있는 동안의 30초 주기는 건너뛴다.
 */
import { useEffect, useRef } from 'react';

export const REFRESH_MS = 30000;

export function useAutoRefresh(refresh, enabled = true) {
  const latest = useRef(refresh);
  latest.current = refresh;

  useEffect(() => {
    if (!enabled) return undefined;
    const run = () => latest.current();
    const visible = () => document.visibilityState === 'visible';
    const onTick = () => { if (visible()) run(); };
    const onVisible = () => { if (visible()) run(); };
    run();
    const timer = window.setInterval(onTick, REFRESH_MS);
    window.addEventListener('focus', run);
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      window.clearInterval(timer);
      window.removeEventListener('focus', run);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, [enabled]);
}
