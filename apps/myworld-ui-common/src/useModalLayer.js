/**
 * @작성자 : zemnnni
 * @파일명 : useModalLayer
 * @작성일 : 2026-12-17
 * @설명 : 모달 겉 틀(overlay)에 붙이는 훅. Dialog가 쓰고, Dialog로 그리지 않는 앱 시트(plan 그날 창·사진 창)도 같은 층 목록에 올린다.
 *        판단은 modalLayer(맨 위 층)·modalFocus(Escape, 바탕 누름)에 있다.
 */
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createBackdropPress, handleModalEscape } from './modalFocus.js';
import { modalLayers } from './modalLayer.js';
import { hostToastIn } from './toastElement.js';

/* overlay가 떠 있는 동안 맨 위 층으로 올리고, 같은 부모 아래 나머지(헤더, 달력, 앱 루트 등)를 inert로 막는다. 떠 있는 toast는 그 안의 대화상자로 옮긴다 */
export function useModalLayer(overlayRef) {
  useLayoutEffect(() => {
    const overlay = overlayRef.current;
    if (!overlay) return undefined;
    const releaseToast = hostToastIn(overlay.querySelector('[role="dialog"]') ?? overlay);
    modalLayers.open(overlay);
    return () => {
      releaseToast();
      modalLayers.close(overlay);
    };
  }, [overlayRef]);
}

export function isTopModalLayer(overlay) {
  return modalLayers.isTop(overlay);
}

/*
 * 바탕 누름(createBackdropPress). 누름과 뗌이 둘 다 바탕 자체에서 일어난 뒤의 click에서만 닫는다.
 * 바탕→카드, 카드→바탕 끌기는 닫지 않는다. 바탕 mousedown은 기본 동작을 막아 포커스가 BODY로 빠지지 않는다.
 * 맨 위 층이 아니거나 onClose가 없으면(처리 중) 닫지 않는다. overlay에 {...useBackdropPress(...)}로 펼친다.
 */
export function useBackdropPress(overlayRef, onClose) {
  const [press] = useState(createBackdropPress);
  return {
    onMouseDown: press.onMouseDown,
    onMouseUp: press.onMouseUp,
    onClick: (e) => press.onClick(e, isTopModalLayer(overlayRef.current) ? onClose : null),
  };
}

/*
 * 열려 있는 동안 window에서 Escape를 받아 맨 위 층이면 닫는다(handleModalEscape: 한글 조합 중이면 무시, 전파를 멈춰
 * 뒤 화면 메뉴가 같이 닫히지 않게 한다). getClose()가 null을 주면 닫지 않는다.
 * 기본은 capture 단계다. skipIf(e)가 참이면(창 안 팝업이 Escape를 먼저 쓸 때) 건드리지 않는다.
 */
export function useModalEscape(overlayRef, getClose, { capture = true, skipIf } = {}) {
  const getCloseRef = useRef(getClose);
  getCloseRef.current = getClose;
  const skipIfRef = useRef(skipIf);
  skipIfRef.current = skipIf;
  useEffect(() => {
    const onKey = (e) => {
      if (!isTopModalLayer(overlayRef.current) || skipIfRef.current?.(e)) return;
      handleModalEscape(e, getCloseRef.current());
    };
    window.addEventListener('keydown', onKey, capture);
    return () => window.removeEventListener('keydown', onKey, capture);
  }, [overlayRef, capture]);
}
