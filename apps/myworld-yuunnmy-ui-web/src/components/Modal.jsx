/**
 * @파일명 : Modal
 * @설명 : 확인 창(사진 지우기, 초안 확정). web-ui.md의 모달 규칙을 ui-common modalFocus 도우미로 따른다:
 *        body에 포털로 그리고 뒤 화면은 inert·aria-hidden, 열면 안으로 포커스(첫 입력칸, 없으면 첫 버튼),
 *        Tab은 안에서 돌고, Escape·바탕 누름(누름과 뗌이 둘 다 바탕일 때)·취소로 닫으면 연 자리로 돌아간다.
 *        처리 중(busy)에는 닫지 않고 포커스를 대화상자 자체에 둔다.
 */
import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import {
  FOCUSABLE, createBackdropPress, handleModalEscape, inertSiblings, initialFocusIndex, returnFocusTarget, trapTabIndex,
} from '@myworld/ui-common';

const visible = (box) => [...box.querySelectorAll(FOCUSABLE)].filter((el) => el.getClientRects().length > 0);

export function Modal({ title, onClose, busy = false, children, actions }) {
  const titleId = useId();
  const overlayRef = useRef(null);
  const boxRef = useRef(null);
  const [opener] = useState(() => document.activeElement);
  const [press] = useState(createBackdropPress);
  const close = busy ? null : onClose;
  const closeRef = useRef(close);
  closeRef.current = close;

  useLayoutEffect(() => {
    const overlay = overlayRef.current;
    return inertSiblings([...document.body.children], overlay);
  }, []);

  useEffect(() => {
    const box = boxRef.current;
    const items = visible(box);
    const at = initialFocusIndex(items);
    (at >= 0 ? items[at] : box).focus();
    return () => {
      const target = returnFocusTarget([opener]);
      if (target instanceof HTMLElement) target.focus();
    };
  }, [opener]);

  useEffect(() => {
    const onKey = (e) => handleModalEscape(e, closeRef.current);
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, []);

  /* 처리 중에는 누른 버튼이 disabled가 되어 포커스가 빠지므로 대화상자 자체에 맡긴다 */
  useEffect(() => {
    if (busy && boxRef.current && !boxRef.current.contains(document.activeElement)) boxRef.current.focus();
  }, [busy]);

  const onKeyDown = (e) => {
    if (e.key !== 'Tab') return;
    const items = visible(boxRef.current);
    if (items.length === 0) { e.preventDefault(); return; }
    const next = trapTabIndex(items.length, items.indexOf(document.activeElement), e.shiftKey);
    if (next < 0) return;
    e.preventDefault();
    items[next].focus();
  };

  return createPortal(
    <div
      className="modal-overlay"
      data-modal-layer=""
      ref={overlayRef}
      onMouseDown={press.onMouseDown}
      onMouseUp={press.onMouseUp}
      onClick={(e) => press.onClick(e, close)}
    >
      <div className="modal-box" role="dialog" aria-modal="true" aria-labelledby={titleId} tabIndex={-1} ref={boxRef} onKeyDown={onKeyDown}>
        <h2 className="modal-title" id={titleId}>{title}</h2>
        <div className="modal-body">{children}</div>
        {busy && <p className="visually-hidden" role="status">처리 중…</p>}
        <div className="modal-actions">{actions}</div>
      </div>
    </div>,
    document.body,
  );
}
