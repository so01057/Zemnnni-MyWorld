/**
 * @작성자 : zemnnni
 * @파일명 : useKeepResultFocus
 * @작성일 : 2026-12-27
 * @설명 : 떠 있는 동안 결과 안내의 포커스를 지키는 훅. 규칙은 resultFocus.js에 있다. 대화상자의 여백까지 받으려고 window에 건다.
 */
import { useEffect } from 'react';
import { keepsResultFocus } from './resultFocus.js';

export function useKeepResultFocus(resultRef) {
  useEffect(() => {
    const keep = (e) => { if (keepsResultFocus(e.target, document.activeElement, resultRef.current)) e.preventDefault(); };
    window.addEventListener('mousedown', keep, true);
    return () => window.removeEventListener('mousedown', keep, true);
  }, [resultRef]);
}
