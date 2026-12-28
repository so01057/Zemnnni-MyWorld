/**
 * @작성자 : zemnnni
 * @파일명 : useEscape
 * @작성일 : 2026-12-28
 * @설명 : 떠 있는 동안 Escape를 받는다. 위에 다른 창이 있으면(enabled가 false) 받지 않는다. 창과 그 뒤 화면이 저마다
 *        document에서 Escape를 들으면 한 번에 둘 다 닫히므로, 뒤 화면은 enabled로 물러난다.
 */
import { useEffect } from 'react';

export function useEscape(onEscape, enabled = true) {
  useEffect(() => {
    if (!enabled) return undefined;
    const handler = (e) => { if (e.key === 'Escape') onEscape(); };
    document.addEventListener('keydown', handler);
    return () => document.removeEventListener('keydown', handler);
  }, [onEscape, enabled]);
}
