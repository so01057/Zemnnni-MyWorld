/**
 * @작성자 : zemnnni
 * @파일명 : PlanModal
 * @작성일 : 2026-12-16
 * @설명 : plan 모달의 겉 틀. 대화상자 의미(role=dialog, aria-modal, 제목 이름)를 주고, 머리 줄 오른쪽에 ✕ 닫기를 두며,
 *        열면 안으로 포커스를 옮기고 닫으면 연 버튼으로 돌려주며, Tab은 안에서 돌고 Escape·바탕 누름으로 닫는다.
 *        열려 있는 동안 뒤 화면은 inert로 막는다. 포커스 판단은 @myworld/ui-common의 modalFocus 도우미를 쓴다.
 *
 * Props:
 *   title    — 제목(문자열 또는 노드). 대화상자의 이름이 된다
 *   onClose  — 닫기(✕, 바탕 누름, Escape). 취소 버튼과 같은 동작
 *   wide     — 넓은 상자(modal-box-wide)
 */
import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import {
  FOCUSABLE, handleBackdropMouseDown, handleModalEscape, inertSiblings, initialFocusIndex, returnFocusTarget, trapTabIndex,
} from '@myworld/ui-common';
import { isBackdropPress } from './daySheet.js';

/*
 * 열린 모달 겉 틀(overlay) 목록. 맨 위 하나만 Escape·바탕 누름을 받고, 그 형제들(뒤 화면)을 inert·aria-hidden으로 막는다.
 * 그날 창 위에 사진 창이 뜨면 그날 창도 뒤 화면이 된다. 맨 위가 바뀔 때마다 앞서 막은 것을 풀고 새 맨 위 기준으로 다시 막는다.
 */
const openOverlays = [];
let releaseInert = null;

function applyInert() {
  releaseInert?.();
  releaseInert = null;
  const top = openOverlays[openOverlays.length - 1];
  if (!top?.parentElement) return;
  releaseInert = inertSiblings([...top.parentElement.children], top);
}

/* overlay가 떠 있는 동안 같은 부모 아래 나머지(헤더, 달력 등)를 inert로 만든다. DayPhotoSheet·DayDetailSheet도 쓴다 */
export function useInertBackground(overlayRef) {
  useLayoutEffect(() => {
    const overlay = overlayRef.current;
    if (!overlay) return undefined;
    openOverlays.push(overlay);
    applyInert();
    return () => {
      const at = openOverlays.indexOf(overlay);
      if (at >= 0) openOverlays.splice(at, 1);
      applyInert();
    };
  }, [overlayRef]);
}

export function isTopOverlay(overlay) {
  return openOverlays[openOverlays.length - 1] === overlay;
}

/* 대화상자 안에서 지금 보이는 포커스 대상(숨긴 파일 입력 등은 뺀다) */
export function focusableIn(box) {
  return [...box.querySelectorAll(FOCUSABLE)].filter((el) => el.getClientRects().length > 0);
}

/* Tab·Shift+Tab을 box 안에서 돌린다. 포커스 대상이 없으면 box 자체에 둔다 */
export function trapTabIn(box, e) {
  if (e.key !== 'Tab' || !box) return;
  const items = focusableIn(box);
  if (items.length === 0) { e.preventDefault(); box.focus(); return; }
  const next = trapTabIndex(items.length, items.indexOf(document.activeElement), e.shiftKey);
  if (next < 0) return;
  e.preventDefault();
  items[next].focus();
}

/*
 * 바탕 누름. mousedown은 바탕 자체를 누른 경우 기본 동작을 막아 포커스가 BODY로 빠지지 않게 하고(handleBackdropMouseDown),
 * 닫기는 같은 누름의 click에서 한다. mousedown에서 바로 닫으면 휴대폰 탭의 뒤이은 click이 아래 요소(날짜 칸 등)에 떨어진다.
 * 창 안을 누르고 바탕에서 떼는 끌기는 닫지 않는다. 맨 위 창이 아니면 무시한다.
 */
export function useBackdropPress(overlayRef, onClose) {
  const pressed = useRef(false);
  const onMouseDown = (e) => {
    pressed.current = isTopOverlay(overlayRef.current) && handleBackdropMouseDown(e);
  };
  const onClick = (e) => {
    const wasPressed = pressed.current;
    pressed.current = false;
    if (wasPressed && isBackdropPress(e.target, e.currentTarget)) onClose();
  };
  return { onMouseDown, onClick };
}

/*
 * 열려 있는 동안 window capture 단계에서 Escape를 받아 맨 위 창이면 닫는다(handleModalEscape: 한글 조합 중이면 무시, 전파를 멈춰
 * 뒤 화면 메뉴가 같이 닫히지 않게 한다). getClose()가 null을 주면 닫지 않는다.
 * skipIf(e)가 참이면(창 안 팝업이 Escape를 먼저 쓸 때) 건드리지 않는다.
 */
export function useModalEscape(overlayRef, getClose, { capture = true, skipIf } = {}) {
  const getCloseRef = useRef(getClose);
  getCloseRef.current = getClose;
  const skipIfRef = useRef(skipIf);
  skipIfRef.current = skipIf;
  useEffect(() => {
    const onKey = (e) => {
      if (!isTopOverlay(overlayRef.current) || skipIfRef.current?.(e)) return;
      handleModalEscape(e, getCloseRef.current());
    };
    window.addEventListener('keydown', onKey, capture);
    return () => window.removeEventListener('keydown', onKey, capture);
  }, [overlayRef, capture]);
}

export default function PlanModal({ title, onClose, wide = false, children }) {
  const titleId = useId();
  const overlayRef = useRef(null);
  const boxRef = useRef(null);
  /*
   * autoFocus가 포커스를 옮기기 전, 첫 렌더 때 포커스를 가진 요소가 모달을 연 버튼이다.
   * 메뉴 항목에서 열었다면 그 항목은 메뉴와 함께 사라지므로, 메뉴 묶음(data-menu-root)도 기억해 두었다가
   * 그 안의 첫 포커스 대상(메뉴를 연 버튼)으로 돌아간다.
   */
  const [openerChain] = useState(() => {
    const active = document.activeElement;
    return [active, active?.closest?.('[data-menu-root]') ?? null];
  });
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useInertBackground(overlayRef);

  useEffect(() => {
    const box = boxRef.current;
    if (box && !box.contains(document.activeElement)) {
      const items = focusableIn(box);
      const at = initialFocusIndex(items);
      (at >= 0 ? items[at] : box).focus();
    }
    return () => {
      const target = returnFocusTarget(openerChain);
      if (target instanceof HTMLElement) target.focus();
    };
  }, [openerChain]);

  /*
   * 달력 팝업·툴팁이 먼저 Escape를 받아 막으면(defaultPrevented) 모달은 닫지 않는다. 그래서 이 창만은 capture가 아니라
   * 버블 단계(팝업이 처리한 뒤)에서 받는다
   */
  useModalEscape(overlayRef, () => onCloseRef.current, { capture: false, skipIf: (e) => e.defaultPrevented });
  const backdrop = useBackdropPress(overlayRef, onClose);

  return (
    <div className="modal-overlay" ref={overlayRef} onMouseDown={backdrop.onMouseDown} onClick={backdrop.onClick}>
      <div
        className={wide ? 'modal-box modal-box-wide' : 'modal-box'}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
        ref={boxRef}
        onKeyDown={(e) => trapTabIn(boxRef.current, e)}
      >
        <div className="modal-header">
          <p className="modal-title" id={titleId}>{title}</p>
          <button type="button" className="modal-close" onClick={onClose} aria-label="닫기">✕</button>
        </div>
        {children}
      </div>
    </div>
  );
}
