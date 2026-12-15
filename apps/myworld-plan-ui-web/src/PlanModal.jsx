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
import { FOCUSABLE, initialFocusIndex, returnFocusTarget, trapTabIndex } from './modalFocus.js';

/*
 * 열린 모달 겉 틀(overlay) 목록. 맨 위 하나만 Escape를 받고, 그 형제들(뒤 화면)을 inert로 막는다.
 * inert만으로는 Playwright getByRole 같은 접근성 조회가 뒤 요소를 계속 찾으므로 aria-hidden도 함께 붙인다.
 * 원래 aria-hidden 값을 기억해 두었다가 풀 때 그대로 되돌린다.
 */
const openOverlays = [];
const inertMarked = new Map();

function applyInert() {
  inertMarked.forEach((ariaHidden, el) => {
    el.removeAttribute('inert');
    if (ariaHidden === null) el.removeAttribute('aria-hidden');
    else el.setAttribute('aria-hidden', ariaHidden);
  });
  inertMarked.clear();
  const top = openOverlays[openOverlays.length - 1];
  if (!top?.parentElement) return;
  for (const sibling of top.parentElement.children) {
    if (sibling === top || sibling.hasAttribute('inert')) continue;
    inertMarked.set(sibling, sibling.getAttribute('aria-hidden'));
    sibling.setAttribute('inert', '');
    sibling.setAttribute('aria-hidden', 'true');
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

export function isTopOverlay(overlay) {
  return openOverlays[openOverlays.length - 1] === overlay;
}

function focusableIn(box) {
  return [...box.querySelectorAll(FOCUSABLE)].filter((el) => el.getClientRects().length > 0);
}

export default function PlanModal({ title, onClose, wide = false, children }) {
  const titleId = useId();
  const overlayRef = useRef(null);
  const boxRef = useRef(null);
  /*
   * autoFocus가 포커스를 옮기기 전, 첫 렌더 때 포커스를 가진 요소가 모달을 연 버튼이다.
   * 메뉴 항목에서 열었다면 그 항목은 메뉴와 함께 사라지므로, 메뉴를 연 버튼(data-menu-trigger)도 기억해 둔다.
   */
  const [{ opener, menuTrigger }] = useState(() => {
    const active = document.activeElement;
    const menuRoot = active?.closest?.('[data-menu-root]');
    return { opener: active, menuTrigger: menuRoot?.querySelector('[data-menu-trigger]') ?? null };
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
      const target = returnFocusTarget(opener, menuTrigger);
      if (target instanceof HTMLElement) target.focus();
    };
  }, [opener, menuTrigger]);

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
