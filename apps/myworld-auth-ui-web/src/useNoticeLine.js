/**
 * @파일명 : useNoticeLine
 * @설명 : 오류 줄·안내 줄 하나의 상태와 그것을 바꾸는 함수들. 규칙은 notice.js의 lineReducer에 있다.
 */
import { useReducer } from 'react';
import { EMPTY_LINE, lineReducer } from './notice.js';

export function useNoticeLine(initial) {
  const [line, dispatch] = useReducer(lineReducer, { ...EMPTY_LINE, ...initial });
  return {
    line,
    set: (message, tone) => dispatch({ type: 'set', message, tone }),
    announce: (message, tone) => dispatch({ type: 'announce', message, tone }),
  };
}
