/**
 * @작성자 : zemnnni
 * @파일명 : useBackClose
 * @작성일 : 2026-12-26
 * @설명 : 떠 있는 동안 브라우저의 뒤로 가기를 받아 창을 닫는 훅. 규칙은 backLayers.js에 있다.
 *        onBack()은 창을 닫는다. 닫지 않고 둘 것이면(먼저 물어볼 때, 처리 중일 때) false를 돌려준다.
 *        active가 false면 받지 않는다. 창이 훅을 부르는 컴포넌트보다 늦게 뜰 때 쓴다.
 */
import { useEffect, useRef } from 'react';
import { createBackLayers } from './backLayers.js';

const backLayers = createBackLayers(window);

/* 창이 떠 있다가 다른 페이지로 떠날 때(로그인 화면으로 보내기, 계정이 바뀌어 새로 열기) 먼저 부른다 */
export const abandonBackEntry = () => backLayers.abandon();

export function useBackClose(onBack, active = true) {
  const latest = useRef(onBack);
  latest.current = onBack;
  useEffect(() => (active ? backLayers.open(() => latest.current()) : undefined), [active]);
}
