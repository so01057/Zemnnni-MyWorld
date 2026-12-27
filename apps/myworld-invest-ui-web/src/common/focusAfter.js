/**
 * @작성자 : zemnnni
 * @파일명 : focusAfter
 * @작성일 : 2026-12-25
 * @설명 : 누른 버튼이 사라진 뒤 포커스를 둘 자리를 정한다. 화면 없이 돌 수 있게 요소 찾기는 함수로 받는다.
 *        만든 함수는 그릴 때마다 부르고, 참을 돌려주면 끝난 것이다(usePendingFocus가 그렇게 부른다).
 */
import { useEffect, useRef } from 'react';

/* 찾는 자리(find)가 화면에 나타나면 그리로 옮긴다. 아직 없으면 기다린다 */
export function focusWhenShown(find) {
  return () => {
    const target = find();
    if (!target) return false;
    target.focus();
    return true;
  };
}

/*
 * 지운 줄(findRow)이 화면에서 없어진 뒤 포커스를 맡긴다.
 *   - 줄이 아직 있으면 기다린다(false).
 *   - 줄이 없어졌는데 포커스가 이미 다른 자리에 있으면 건드리지 않는다.
 *   - 포커스가 갈 곳을 잃었으면(body, 사라진 요소) fallback으로 옮긴다.
 * doc은 테스트에서 바꿔 끼운다.
 */
export function focusAfterRemoval(findRow, findFallback, doc = globalThis.document) {
  return () => {
    if (findRow()) return false;
    const active = doc?.activeElement ?? null;
    const lost = !active || active === doc?.body || active.isConnected === false;
    if (lost) findFallback()?.focus();
    return true;
  };
}

/*
 * 창을 닫았는데 연 버튼이 사라져 포커스가 갈 곳을 잃었으면 본문 제목(없으면 본문 자체)에 둔다.
 * 포커스가 살아 있는 자리에 있으면 건드리지 않는다.
 */
export function focusContentIfLost(main, doc = globalThis.document) {
  const active = doc?.activeElement ?? null;
  if (active && active !== doc?.body && active.isConnected !== false) return;
  const heading = main?.querySelector('h1, h2');
  if (heading) {
    heading.setAttribute('tabindex', '-1');
    heading.focus();
    return;
  }
  /* 본문으로 갈 때는 화면을 움직이지 않는다(내려가면 첫 줄이 고정 헤더 밑으로 들어간다) */
  main?.focus({ preventScroll: true });
}

/*
 * 두 창을 닫은 뒤 포커스가 돌아간 자리(연 버튼)를 지켜본다. 닫는 순간에 이미 없으면 바로, 닫은 뒤 화면이 바뀌며
 * 사라지면(키 목록이 늦게 와 안내 화면이 대시보드로 바뀐 때) 그때 focusContentIfLost로 옮긴다.
 * 그 자리가 남아 있는데 사용자가 다른 곳으로 옮겼으면 끝낸다.
 */
export function followOpener(findMain, doc = globalThis.document) {
  focusContentIfLost(findMain(), doc);
  let spot = doc?.activeElement ?? null;
  return () => {
    if (!spot) return true;
    if (spot.isConnected !== false) return doc?.activeElement !== spot;
    focusContentIfLost(findMain(), doc);
    spot = doc?.activeElement ?? null;
    return false;
  };
}

/* 다음 그리기 뒤에 할 포커스 옮기기를 맡아 둔다. 돌려준 함수에 위의 함수를 넘긴다 */
export function usePendingFocus() {
  const pending = useRef(null);
  useEffect(() => {
    if (pending.current?.()) pending.current = null;
  });
  return (move) => { pending.current = move; };
}
