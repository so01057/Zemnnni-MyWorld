/**
 * @작성자 : zemnnni
 * @파일명 : PlanModal
 * @작성일 : 2026-12-16
 * @설명 : plan 모달의 겉 틀. 대화상자 의미(role=dialog, aria-modal, 제목 이름)를 주고, 열면 안으로 포커스를 옮기고
 *        닫으면 연 버튼으로 돌려주며, Tab은 안에서 돌고 Escape로 닫는다. 열려 있는 동안 뒤 화면은 inert로 막는다.
 *
 * Props:
 *   title    — 제목(문자열 또는 노드). 대화상자의 이름이 된다
 *   onClose  — 닫기(바깥 클릭, Escape)
 *   wide     — 넓은 상자(modal-box-wide)
 */
import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import { FOCUSABLE, initialFocusIndex, trapTabIndex } from './modalFocus.js';

/* 열린 모달 겉 틀(overlay) 목록. 맨 위 하나만 Escape를 받고, 그 형제들(뒤 화면)을 inert로 막는다 */
const openOverlays = [];
const inertMarked = new Set();

function applyInert() {
  inertMarked.forEach((el) => el.removeAttribute('inert'));
  inertMarked.clear();
  const top = openOverlays[openOverlays.length - 1];
  if (!top?.parentElement) return;
  for (const sibling of top.parentElement.children) {
    if (sibling === top || sibling.hasAttribute('inert')) continue;
    sibling.setAttribute('inert', '');
    inertMarked.add(sibling);
  }
}

/* overlay가 떠 있는 동안 같은 부모 아래 나머지(헤더, 달력 등)를 inert로 만든다. DayPhotoSheet도 쓴다 */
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

function isTopOverlay(overlay) {
  return openOverlays[openOverlays.length - 1] === overlay;
}

function focusableIn(box) {
  return [...box.querySelectorAll(FOCUSABLE)].filter((el) => el.getClientRects().length > 0);
}

export default function PlanModal({ title, onClose, wide = false, children }) {
  const titleId = useId();
  const overlayRef = useRef(null);
  const boxRef = useRef(null);
  /* autoFocus가 포커스를 옮기기 전, 첫 렌더 때 포커스를 가진 요소가 모달을 연 버튼이다 */
  const [opener] = useState(() => document.activeElement);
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
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus();
    };
  }, [opener]);

  /* 달력 팝업·툴팁이 먼저 Escape를 받아 막으면(defaultPrevented) 모달은 닫지 않는다 */
  useEffect(() => {
    const onKey = (e) => {
      if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing) return;
      if (!isTopOverlay(overlayRef.current)) return;
      onCloseRef.current();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  const trapTab = (e) => {
    if (e.key !== 'Tab' || !boxRef.current) return;
    const items = focusableIn(boxRef.current);
    if (items.length === 0) { e.preventDefault(); boxRef.current.focus(); return; }
    const next = trapTabIndex(items.length, items.indexOf(document.activeElement), e.shiftKey);
    if (next < 0) return;
    e.preventDefault();
    items[next].focus();
  };

  return (
    <div className="modal-overlay" ref={overlayRef} onClick={onClose}>
      <div
        className={wide ? 'modal-box modal-box-wide' : 'modal-box'}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
        ref={boxRef}
        onKeyDown={trapTab}
        onClick={(e) => e.stopPropagation()}
      >
        <p className="modal-title" id={titleId}>{title}</p>
        {children}
      </div>
    </div>
  );
}
