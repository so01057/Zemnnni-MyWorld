/**
 * @작성자 : zemnnni
 * @파일명 : ViewerMenu
 * @작성일 : 2026-12-26
 * @설명 : 크게 보기(사진, 기프티콘) 오른쪽 위의 ⋯ 메뉴.
 *
 * Props:
 *   label  단추의 이름('사진 메뉴')
 *   items  [{ label, onPick, danger, disabled }]
 */
import { useEffect, useRef, useState } from 'react';
import { handleMenuEscape } from './menuEscape.js';

export default function ViewerMenu({ label, items }) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef(null);
  const triggerRef = useRef(null);
  const closeToTrigger = () => { triggerRef.current?.focus(); setOpen(false); };

  useEffect(() => {
    if (!open) return undefined;
    rootRef.current?.querySelector('.photo-viewer-menu-list button')?.focus();
    const onOutside = (e) => { if (!rootRef.current?.contains(e.target)) setOpen(false); };
    document.addEventListener('mousedown', onOutside);
    return () => document.removeEventListener('mousedown', onOutside);
  }, [open]);

  return (
    /* 메뉴가 쓴 Escape는 여기서 막는다. 크게 보기의 Escape는 버블 단계라 이 표시를 보고 닫지 않는다 */
    <div className="photo-viewer-menu" ref={rootRef} onKeyDown={(e) => { if (open) handleMenuEscape(e, closeToTrigger); }}>
      <button type="button" className="photo-viewer-btn" ref={triggerRef} aria-label={label} aria-expanded={open} onClick={() => (open ? closeToTrigger() : setOpen(true))}>
        <span aria-hidden="true">⋯</span>
      </button>
      {open && (
        <div className="photo-viewer-menu-list">
          {items.map((item) => (
            <button key={item.label} type="button" className={item.danger ? 'danger' : undefined} aria-disabled={item.disabled} onClick={() => { closeToTrigger(); item.onPick(); }}>{item.label}</button>
          ))}
        </div>
      )}
    </div>
  );
}
