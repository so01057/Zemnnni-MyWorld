/**
 * @파일명 : usePageVisible
 * @설명 : 이 탭이 보이는지(document.visibilityState). 숨은 탭에서는 다시 읽기(폴링)를 멈추고, 다시 보이면 이어 간다(#254 검증 NOTES).
 *        onShown(숨어 있던 ms)은 다시 보일 때 부른다(기다린 시간에서 숨은 시간을 빼는 데 쓴다).
 */
import { useEffect, useRef, useState } from 'react';

const visibleNow = () => typeof document === 'undefined' || document.visibilityState !== 'hidden';

export function usePageVisible(onShown) {
  const [visible, setVisible] = useState(visibleNow);
  const shown = useRef(onShown);
  shown.current = onShown;
  useEffect(() => {
    let hiddenAt = visibleNow() ? null : Date.now();
    const change = () => {
      const now = visibleNow();
      if (!now) hiddenAt = Date.now();
      else if (hiddenAt !== null) {
        const away = Date.now() - hiddenAt;
        hiddenAt = null;
        shown.current?.(away);
      }
      setVisible(now);
    };
    document.addEventListener('visibilitychange', change);
    return () => document.removeEventListener('visibilitychange', change);
  }, []);
  return visible;
}
