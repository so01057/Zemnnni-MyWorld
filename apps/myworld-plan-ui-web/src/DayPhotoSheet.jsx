/**
 * @작성자 : zemnnni
 * @파일명 : DayPhotoSheet
 * @작성일 : 2026-12-15
 * @설명 : 날짜 사진 시트(보기 전용) - 보이는 캘린더별 썸네일 격자, 대표 표시, 올린 사람, 원본 크게 보기
 */
import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { gatewayImageUrl, uploaderName } from './dayPhotos.js';
import { useAuthorizedImage } from './useAuthorizedImage.js';

const WEEKDAY_LABELS = ['일', '월', '화', '수', '목', '금', '토'];
const pad2 = (n) => String(n).padStart(2, '0');
const FOCUSABLE = 'button:not([disabled]), [href], [tabindex]:not([tabindex="-1"])';

/* 헤더가 필요한 사진. 받는 중이거나 실패하면 같은 크기의 회색 자리만 보인다 */
export function AuthorizedImage({ url, accessToken, alt, className }) {
  const { src } = useAuthorizedImage(url, accessToken);
  if (!src) return <span className={`photo-placeholder ${className ?? ''}`} aria-hidden="true" />;
  return <img className={className} src={src} alt={alt} draggable={false} />;
}

/*
 * calendars: 보이는 캘린더를 /calendars 순서대로({ id, calendarName, color }).
 * 캘린더마다 그날 사진 목록과 상세(members)를 받는다. 실패한 캘린더는 건너뛴다.
 */
export function DayPhotoSheet({ date, calendars, api, accessToken, gatewayUrl, onClose }) {
  const [groups, setGroups] = useState(null);
  const [viewing, setViewing] = useState(null); /* { photo, uploader } */
  const boxRef = useRef(null);
  const closeRef = useRef(null);
  const backRef = useRef(null);
  const thumbRefs = useRef(new Map());
  const lastViewedId = useRef(null);
  const dayKey = `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())}`;
  const calendarIdsKey = calendars.map((c) => c.id).join(',');

  useEffect(() => {
    let active = true;
    setGroups(null);
    Promise.all(calendars.map(async (cal) => {
      const photos = await api(`/calendars/${cal.id}/days/${dayKey}/photos`).catch(() => null);
      if (!photos || photos.length === 0) return null;
      const detail = await api(`/calendars/${cal.id}`).catch(() => null);
      return { calendar: cal, photos, members: detail?.members ?? [] };
    })).then((list) => { if (active) setGroups(list.filter(Boolean)); });
    return () => { active = false; };
    /* calendars 배열은 렌더마다 새로 만들어지므로 id 목록으로 비교한다 */
  }, [api, dayKey, calendarIdsKey]);

  useEffect(() => {
    const onKey = (e) => {
      if (e.key !== 'Escape') return;
      if (viewing) setViewing(null); else onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [viewing, onClose]);

  /* 열 때 시트 안(닫기)으로 포커스를 옮기고, 닫히면 시트를 연 버튼으로 돌려준다 */
  useEffect(() => {
    const opener = document.activeElement;
    closeRef.current?.focus();
    return () => {
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus();
    };
  }, []);

  /* 원본 보기로 바뀌면 ← 목록으로, 목록으로 돌아오면 보던 썸네일로 */
  useLayoutEffect(() => {
    if (viewing) {
      backRef.current?.focus();
    } else if (lastViewedId.current) {
      (thumbRefs.current.get(lastViewedId.current) ?? closeRef.current)?.focus();
      lastViewedId.current = null;
    }
  }, [viewing]);

  /* 시트가 떠 있는 동안 Tab이 배경 달력으로 빠지지 않게 시트 안에서 돈다 */
  const trapTab = (e) => {
    if (e.key !== 'Tab' || !boxRef.current) return;
    const items = [...boxRef.current.querySelectorAll(FOCUSABLE)];
    if (items.length === 0) return;
    const first = items[0];
    const last = items[items.length - 1];
    if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
  };

  const openPhoto = (photo, uploader) => {
    lastViewedId.current = photo.id;
    setViewing({ photo, uploader });
  };

  const title = `${date.getMonth() + 1}월 ${date.getDate()}일 (${WEEKDAY_LABELS[date.getDay()]}) 사진`;

  return (
    <div className="modal-overlay" onClick={onClose}>
      <div className="modal-box modal-box-wide day-photo-sheet" role="dialog" aria-modal="true" aria-label={title} ref={boxRef} onKeyDown={trapTab} onClick={(e) => e.stopPropagation()}>
        {viewing ? (
          <div className="day-photo-viewer">
            <div className="day-photo-sheet-header">
              <button type="button" className="btn-ghost" ref={backRef} onClick={() => setViewing(null)}>← 목록</button>
              <button type="button" className="btn-ghost" onClick={onClose} aria-label="닫기">닫기</button>
            </div>
            <AuthorizedImage
              className="day-photo-original"
              url={gatewayImageUrl(gatewayUrl, viewing.photo.imageUrl)}
              accessToken={accessToken}
              alt={`${title} 원본`}
            />
            <p className="day-photo-caption">{viewing.uploader}{viewing.photo.coverYn === 'Y' ? ' · 대표' : ''}</p>
          </div>
        ) : (
          <>
            <div className="day-photo-sheet-header">
              <p className="modal-title">{title}</p>
              <button type="button" className="btn-ghost" ref={closeRef} onClick={onClose} aria-label="닫기">닫기</button>
            </div>
            {groups === null ? (
              <p className="day-photo-empty">사진 불러오는 중...</p>
            ) : groups.length === 0 ? (
              <p className="day-photo-empty">이 날 사진이 없어요.</p>
            ) : (
              groups.map(({ calendar, photos, members }) => (
                <section key={calendar.id} className="day-photo-group" aria-label={`${calendar.calendarName} 사진 ${photos.length}장`}>
                  <h3 className="day-photo-group-title">
                    <span className="day-photo-group-dot" style={{ background: calendar.color }} />
                    {calendar.calendarName}
                    <span className="day-photo-group-count">{photos.length}장</span>
                  </h3>
                  <ul className="day-photo-grid">
                    {photos.map((p) => {
                      const uploader = uploaderName(members, p.uploaderId);
                      return (
                        <li key={p.id}>
                          <button
                            type="button"
                            className="day-photo-thumb"
                            ref={(el) => { if (el) thumbRefs.current.set(p.id, el); else thumbRefs.current.delete(p.id); }}
                            onClick={() => openPhoto(p, uploader)}
                            aria-label={`${uploader}님 사진${p.coverYn === 'Y' ? ', 대표' : ''} 크게 보기`}
                          >
                            <AuthorizedImage
                              className="day-photo-thumb-img"
                              url={gatewayImageUrl(gatewayUrl, p.thumbnailUrl)}
                              accessToken={accessToken}
                              alt=""
                            />
                            {p.coverYn === 'Y' && <span className="day-photo-cover-badge">대표</span>}
                          </button>
                          <span className="day-photo-uploader">{uploader}</span>
                        </li>
                      );
                    })}
                  </ul>
                </section>
              ))
            )}
          </>
        )}
      </div>
    </div>
  );
}
