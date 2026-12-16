/**
 * @작성자 : zemnnni
 * @파일명 : DayDetailSheet
 * @작성일 : 2026-12-16
 * @설명 : 휴대폰에서 날짜를 누르면 아래에서 올라오는 그날 창. 날짜 머리, 사진 버튼, 대표사진 줄, 공휴일, 일정 목록, + 일정 추가.
 *        대화상자 의미(role=dialog, aria-modal, 날짜 머리 이름)를 주고, 열면 닫기 버튼으로 포커스를 옮기며,
 *        Escape·닫기·바탕 누르기로 닫는다. 열려 있는 동안 뒤 화면은 inert로 막는다.
 *
 * Props:
 *   date, dayKey   — 그날(Date)과 "YYYY-MM-DD"
 *   events, holidays, loading, photo, accessToken — 지금 달력이 가진 그날 데이터
 *   onClose        — 창 닫기. 포커스는 returnFocus가 정한 자리(누른 날짜 칸)로 간다
 *   returnFocus    — 창이 사라질 때 부른다. 부모가 날짜 칸에 포커스를 둔다
 *   onEventClick(ev), onCreate(date), onOpenPhotos(date)
 */
import { useEffect, useId, useLayoutEffect, useRef } from 'react';
import { AuthorizedImage } from './DayPhotoSheet.jsx';
import { isTopOverlay, useInertBackground } from './PlanModal.jsx';
import { eventTimeLabel } from './eventDisplay.js';
import { FOCUSABLE, trapTabIndex } from './modalFocus.js';
import { dayHeading, isBackdropPress, shouldCloseOnEscape } from './daySheet.js';

export default function DayDetailSheet({
  date, dayKey, events, holidays, loading, photo, accessToken, onClose, returnFocus, onEventClick, onCreate, onOpenPhotos,
}) {
  const titleId = useId();
  const overlayRef = useRef(null);
  const boxRef = useRef(null);
  const closeRef = useRef(null);
  const backdropPressed = useRef(false);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;
  const returnFocusRef = useRef(returnFocus);
  returnFocusRef.current = returnFocus;

  useInertBackground(overlayRef);

  /*
   * 열면 닫기 버튼으로, 사라지면 누른 날짜 칸으로 포커스를 옮긴다. layout 단계에서 돌려야
   * 일정 모달이 곧바로 뜰 때 그 모달이 날짜 칸을 "연 요소"로 기억한다(inert는 위 훅이 먼저 푼다)
   */
  useLayoutEffect(() => {
    closeRef.current?.focus();
    return () => returnFocusRef.current?.();
  }, []);

  /* capture 단계에서 받아 바깥 메뉴의 Escape가 같이 닫히지 않게 한다. 사진 시트가 위에 있으면 그쪽에 맡긴다 */
  useEffect(() => {
    const onKey = (e) => {
      if (!shouldCloseOnEscape(e, isTopOverlay(overlayRef.current))) return;
      e.stopPropagation();
      onCloseRef.current();
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, []);

  const trapTab = (e) => {
    if (e.key !== 'Tab' || !boxRef.current) return;
    const items = [...boxRef.current.querySelectorAll(FOCUSABLE)].filter((el) => el.getClientRects().length > 0);
    const next = trapTabIndex(items.length, items.indexOf(document.activeElement), e.shiftKey);
    if (next < 0) return;
    e.preventDefault();
    items[next].focus();
  };

  /*
   * 바탕 mousedown은 포커스가 BODY로 빠지지 않게 막고, 닫기는 같은 누름의 click에서 한다.
   * mousedown에서 바로 닫으면 휴대폰 탭의 뒤이은 click이 아래 날짜 칸에 떨어져 다른 날 창이 다시 뜬다
   */
  const onBackdropMouseDown = (e) => {
    backdropPressed.current = isBackdropPress(e.target, e.currentTarget);
    if (backdropPressed.current) e.preventDefault();
  };
  const onBackdropClick = (e) => {
    const pressed = backdropPressed.current;
    backdropPressed.current = false;
    if (pressed && isBackdropPress(e.target, e.currentTarget)) onClose();
  };

  return (
    <div className="modal-overlay day-sheet-overlay" ref={overlayRef} onMouseDown={onBackdropMouseDown} onClick={onBackdropClick}>
      <div className="day-sheet" role="dialog" aria-modal="true" aria-labelledby={titleId} tabIndex={-1} ref={boxRef} onKeyDown={trapTab}>
        <div className="day-sheet-header">
          <h2 className="day-sheet-date" id={titleId}>{dayHeading(date)}</h2>
          <span className="day-sheet-actions">
            <button type="button" className="btn-ghost day-sheet-btn" onClick={() => onOpenPhotos(date)}>사진</button>
            <button type="button" className="day-sheet-close" ref={closeRef} onClick={onClose} aria-label="닫기">✕</button>
          </span>
        </div>
        {photo?.coverUrl && (
          <button type="button" className="day-sheet-photo" onClick={() => onOpenPhotos(date)}>
            <AuthorizedImage className="day-sheet-photo-img" url={photo.coverUrl} accessToken={accessToken} alt="" />
            <span>사진 {photo.photoCount}장 보기</span>
          </button>
        )}
        {holidays.length > 0 && <p className="day-sheet-holiday">{holidays.map((h) => h.dateName).join(', ')}</p>}
        {events.length === 0 && !loading && <p className="day-sheet-empty">일정이 없어요.</p>}
        {events.length > 0 && (
          <ul className="day-events-list">
            {events.map((ev) => (
              <li key={ev.id}>
                <button type="button" className="day-event" onClick={() => onEventClick(ev)}>
                  <span className="day-event-dot" style={{ background: ev.color }} />
                  <span className="day-event-title">{ev.title}</span>
                  <span className="day-event-time">{eventTimeLabel(ev, dayKey)}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
        <button type="button" className="btn-secondary day-sheet-create" onClick={() => onCreate(date)}>+ 일정 추가</button>
      </div>
    </div>
  );
}
