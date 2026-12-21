/**
 * @작성자 : zemnnni
 * @파일명 : Dialog
 * @작성일 : 2026-12-17
 * @설명 : 공통 모달 대화상자. web-ui.md의 모달 규칙을 modalFocus·modalLayer 도우미로 지킨다:
 *        body에 포털로 그리고 뒤 화면은 inert·aria-hidden, 열면 안으로 포커스(첫 입력칸, 없으면 첫 포커스 대상),
 *        Tab은 안에서 돌고, Escape·바탕 누름(누름과 뗌이 둘 다 바탕일 때)으로 닫으면 연 자리로 포커스가 돌아간다.
 *        겹쳐 열리면 맨 위 창만 Escape·바탕 누름에 반응한다. 처리 중(busy)에는 닫지 않고 포커스를 대화상자 자체에 둔다.
 *
 * Props:
 *   title          — 제목(문자열 또는 노드). 대화상자의 이름이 된다
 *   onClose        — 닫기(✕, 바탕 누름, Escape). 취소 버튼은 앱이 actions·children에 둔다
 *   busy           — 처리 중. 참이면 ✕·바탕 누름·Escape로 닫지 않는다(closeUnlessBusy). 취소 버튼도 앱이 같이 막는다
 *   describedBy    — 대화상자의 설명이 되는 본문 요소의 id. 주면 role=dialog에 aria-describedby로 붙어 열 때 제목과 본문을 함께 읽는다
 *                    (확인 창처럼 본문이 짧은 경고일 때). 없으면 붙이지 않는다
 *   actions        — 맨 아래 버튼 줄(오른쪽 정렬). 폼 안에 버튼을 둘 때는 주지 않고 children에 그린다
 *   wide           — 넓은 상자(--mw-dialog-wide-width)
 *   closeButton    — 머리 줄 오른쪽에 ✕ 닫기
 *   portal         — 기본 true(body에 그림). false면 그 자리에 그리고 같은 부모의 형제만 막는다
 *                    (앱 루트에 둔 CSS 변수, 예: 포인트 색을 물려받아야 할 때)
 *   escapeCapture  — 기본 true(capture 단계에서 Escape를 먼저 받아 뒤 화면 메뉴로 넘기지 않는다).
 *                    false면 버블 단계에서 받고, 창 안 팝업(달력 등)이 먼저 쓴 Escape(defaultPrevented)로는 닫지 않는다
 */
import { useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { initialFocusIndex, focusableIn, returnFocusTarget, trapTabIn } from './modalFocus.js';
import { dialogAriaProps } from './dialogAria.js';
import { closeUnlessBusy } from './modalLayer.js';
import { useBackdropPress, useModalEscape, useModalLayer } from './useModalLayer.js';
import './themeTokens.css';
import './dialog.css';

const skipUsedEscape = { capture: false, skipIf: (e) => e.defaultPrevented };

export default function Dialog({
  title, onClose, busy = false, actions, describedBy, wide = false, closeButton = false, portal = true, escapeCapture = true, children,
}) {
  const titleId = useId();
  const overlayRef = useRef(null);
  const boxRef = useRef(null);
  /*
   * 자식의 autoFocus가 포커스를 옮기기 전, 첫 렌더 때 포커스를 가진 요소가 창을 연 자리다.
   * 메뉴 항목에서 열었다면 그 항목은 메뉴와 함께 사라지므로, 메뉴 묶음(data-menu-root)도 기억해 두었다가
   * 그 안의 첫 포커스 대상(메뉴를 연 버튼)으로 돌아간다.
   */
  const [openerChain] = useState(() => {
    const active = document.activeElement;
    return [active, active?.closest?.('[data-menu-root]') ?? null];
  });
  const close = closeUnlessBusy(onClose, busy);
  const closeRef = useRef(close);
  closeRef.current = close;

  useModalLayer(overlayRef);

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

  /* 처리 중에 누른 버튼이 disabled가 되어 포커스가 빠지면 대화상자 자체에 맡긴다 */
  useEffect(() => {
    const box = boxRef.current;
    if (busy && box && !box.contains(document.activeElement)) box.focus();
  }, [busy]);

  useModalEscape(overlayRef, () => closeRef.current, escapeCapture ? undefined : skipUsedEscape);
  const backdrop = useBackdropPress(overlayRef, close);

  const heading = <h2 className="myworld-dialog-title" id={titleId}>{title}</h2>;
  const dialog = (
    <div className="myworld-dialog-overlay" data-modal-layer="" ref={overlayRef} {...backdrop}>
      <div
        className={wide ? 'myworld-dialog myworld-dialog-wide' : 'myworld-dialog'}
        role="dialog"
        aria-modal="true"
        {...dialogAriaProps(titleId, describedBy)}
        tabIndex={-1}
        ref={boxRef}
        onKeyDown={(e) => trapTabIn(boxRef.current, e)}
      >
        {closeButton ? (
          <div className="myworld-dialog-header">
            {heading}
            <button type="button" className="myworld-dialog-close" aria-disabled={busy} onClick={() => close?.()} aria-label="닫기">✕</button>
          </div>
        ) : heading}
        {children}
        {/* 누른 버튼의 "저장 중…"이 포커스가 옮겨져 읽히지 않을 수 있어 숨은 status로 알린다 */}
        <p className="myworld-dialog-status" role="status">{busy ? '처리 중…' : ''}</p>
        {actions && <div className="myworld-dialog-actions">{actions}</div>}
      </div>
    </div>
  );
  return portal ? createPortal(dialog, document.body) : dialog;
}
