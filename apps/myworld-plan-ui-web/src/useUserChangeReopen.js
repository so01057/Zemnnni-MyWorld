/**
 * @작성자 : zemnnni
 * @파일명 : useUserChangeReopen
 * @작성일 : 2026-12-30
 * @설명 : 계정이 바뀌어 공통 세션 훅이 첫 화면을 새로 여는 동안(토큰이 있다가 비고 checking이 true) 할 일.
 *        창이 사라지며 부르는 history.go()가 그 이동을 취소하지 않게 쌓은 칸을 포기하고,
 *        그래도 새 화면이 뜨지 않으면 한 번만 더 연다. 새 화면이 뜨면 이 페이지의 타이머도 함께 사라진다.
 */
import { useEffect, useRef } from 'react';
import { abandonBackEntry } from './useBackClose.js';

export const REOPEN_AGAIN_MS = 5000;

export function useUserChangeReopen({ accessToken, checking }) {
  const hadToken = useRef(false);
  if (accessToken) hadToken.current = true;
  const reopening = hadToken.current && !accessToken && checking;

  useEffect(() => {
    if (!reopening) return undefined;
    /* 창의 정리와 같은 때에 돌고, 칸을 되돌리는 일은 setTimeout 뒤라 늦지 않다 */
    abandonBackEntry();
    const timer = window.setTimeout(() => window.location.replace('/'), REOPEN_AGAIN_MS);
    return () => window.clearTimeout(timer);
  }, [reopening]);
}
