/**
 * @작성자 : zemnnni
 * @파일명 : AlbumView
 * @작성일 : 2026-12-26
 * @설명 : 앨범 탭. 캘린더 하나의 사진을 월별 격자로 훑고, 크게 보고, 올리고, 여러 장을 골라 지운다. 탭을 열 때마다 새로 읽는다.
 *        읽기·지우기는 useAlbum, 판단은 album.js, 크게 보기는 PhotoViewer, 올리기 창은 AlbumUpload가 맡는다.
 *
 * Props:
 *   calendars, visibleIds     /calendars 순서의 캘린더와 달력에 보이는 캘린더
 *   loading, failed, onRetry  캘린더 목록을 받는 중인지, 못 받았는지
 *   onChanged()               사진을 올리거나 지운 뒤. 부모가 월 칸 대표를 다시 받는다
 *   onGoToDay(calendarId, 'YYYY-MM-DD')
 */
import { memo, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { AuthorizedImage, Dialog, ScrollFade, closeUnlessBusy, getSafeLocalStorage, prefersReducedMotion } from '@myworld/ui-common';
import {
  MAX_SELECTED, albumUploader, deleteNotice, groupByMonth, lostNotice, monthTitle, nextAfterDelete, photoCaption, photoName, photoPath,
  readLastCalendar, rememberCalendar, shownCalendarId, toggleSelected,
} from './album.js';
import AlbumUpload, { readRows } from './AlbumUpload.jsx';
import AlbumWarning from './AlbumWarning.jsx';
import { PHOTO_ACCEPT, gatewayImageUrl } from './dayPhotos.js';
import { focusLost } from './eventFocus.js';
import PhotoViewer from './PhotoViewer.jsx';
import { useAlbum } from './useAlbum.js';
import { useBackClose } from './useBackClose.js';

const LONG_PRESS_MS = 450;
const LONG_PRESS_MOVE = 10;
/* 화면 위아래로 이만큼 가까워지면 썸네일을 받고, 멀어지면 놓는다. 사진이 많아도 그려 둔 그림이 쌓이지 않는다 */
const NEAR_MARGIN = '600px 0px';
/* 창 크기가 바뀌는 순간에는 보이는 칸도 잠깐 멀어졌다고 온다. 이만큼 계속 멀 때만 놓아 그림이 한꺼번에 깜빡이지 않게 한다 */
const RELEASE_MS = 1000;
const CHECK_PATH = 'M5 12.5l4.5 4.5L19 7.5';

/* 칸마다 관찰자를 만들지 않고 하나를 함께 쓴다 */
const nearCallbacks = new WeakMap();
let nearObserver = null;
function watchNear(el, onChange) {
  nearObserver ??= new IntersectionObserver((entries) => {
    for (const entry of entries) nearCallbacks.get(entry.target)?.(entry.isIntersecting);
  }, { rootMargin: NEAR_MARGIN });
  nearCallbacks.set(el, onChange);
  nearObserver.observe(el);
  return () => { nearObserver.unobserve(el); nearCallbacks.delete(el); };
}

/* 길게 누르기(터치). 손가락이 움직이면 스크롤로 보고 그만둔다. 길게 눌렀으면 뒤이은 click을 한 번 무시한다 */
function useLongPress(onLongPress) {
  const timer = useRef(null);
  const start = useRef(null);
  const fired = useRef(false);
  const cancel = () => clearTimeout(timer.current);
  useEffect(() => cancel, []);
  return {
    consumeClick: () => { const was = fired.current; fired.current = false; return was; },
    handlers: {
      onPointerDown: (e) => {
        fired.current = false;
        cancel();
        if (e.pointerType !== 'touch') return;
        start.current = { x: e.clientX, y: e.clientY };
        timer.current = setTimeout(() => { fired.current = true; onLongPress(); }, LONG_PRESS_MS);
      },
      onPointerMove: (e) => {
        if (start.current && Math.hypot(e.clientX - start.current.x, e.clientY - start.current.y) > LONG_PRESS_MOVE) cancel();
      },
      /* click이 뒤따르지 않아도 다음 키보드 누르기를 삼키지 않게 표시를 곧 지운다 */
      onPointerUp: () => { cancel(); setTimeout(() => { fired.current = false; }, 100); },
      onPointerCancel: cancel,
      /* 휴대폰의 사진 저장 메뉴가 고르기를 가리지 않게 한다. 마우스 오른쪽 메뉴는 그대로 둔다 */
      onContextMenu: (e) => { if (e.nativeEvent.pointerType === 'touch' || fired.current) e.preventDefault(); },
    },
  };
}

const AlbumCell = memo(function AlbumCell({ photo, dayLabel, name, url, accessToken, selecting, selected, onOpen, onToggle, onFocus }) {
  const ref = useRef(null);
  const [near, setNear] = useState(false);
  useEffect(() => {
    let timer;
    const stop = watchNear(ref.current, (isNear) => {
      clearTimeout(timer);
      if (isNear) setNear(true); else timer = setTimeout(() => setNear(false), RELEASE_MS);
    });
    return () => { clearTimeout(timer); stop(); };
  }, []);
  const press = useLongPress(() => onToggle(photo.id));
  const onClick = () => {
    if (press.consumeClick()) return;
    if (selecting) onToggle(photo.id); else onOpen(photo.id);
  };
  return (
    <li className={`album-cell${selected ? ' selected' : ''}`} ref={ref}>
      <button
        type="button"
        className="album-photo"
        data-photo-id={photo.id}
        aria-label={name}
        {...(selecting ? { role: 'checkbox', 'aria-checked': selected } : {})}
        onClick={onClick}
        onFocus={onFocus}
        {...press.handlers}
      >
        {near && <AuthorizedImage placeholder="blank" className="album-photo-img" url={url} accessToken={accessToken} alt="" />}
        {dayLabel && <span className="album-day" aria-hidden="true">{dayLabel}</span>}
      </button>
      {selecting ? (
        <span className="album-check" aria-hidden="true"><CheckIcon /></span>
      ) : (
        /* 마우스로 바로 고르는 자리. 키보드는 "선택" 단추로 고르기를 시작하므로 Tab 순서에 넣지 않는다 */
        <button type="button" className="album-check" tabIndex={-1} aria-label={`${name} 고르기`} onClick={() => onToggle(photo.id)}><CheckIcon /></button>
      )}
    </li>
  );
});

function CheckIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={CHECK_PATH} />
    </svg>
  );
}

export default function AlbumView({ calendars, visibleIds, loading, failed, onRetry, api, accessToken, gatewayUrl, onChanged, onGoToDay }) {
  const [selected, setSelected] = useState(null); /* null이면 고르는 중이 아니다. 고르는 중이면 고른 id의 Set */
  const [notice, setNotice] = useState(null); /* { warn, text } */
  const [viewingId, setViewingId] = useState(null);
  const [confirming, setConfirming] = useState(null); /* 지울지 묻는 사진 id들 */
  const [deleting, setDeleting] = useState(false);
  const [jump, setJump] = useState(null); /* { month, ready } */
  const [upload, setUpload] = useState(null); /* 올리려고 고른 사진들과 그때의 캘린더 { rows, calendar }. null이면 올리기 창이 닫혀 있다 */
  const [remembered] = useState(() => readLastCalendar(getSafeLocalStorage()));
  const [shown, setShown] = useState(null); /* 보고 있는 캘린더 id */
  const holding = upload !== null || viewingId !== null || confirming !== null || selected !== null;
  const calendarId = shownCalendarId(shown, holding, calendars, remembered, visibleIds);
  if (calendarId !== shown) setShown(calendarId);
  const lost = !calendars.some((c) => c.id === calendarId);
  const album = useAlbum(api, calendarId);
  const { photos, months, members, cursor, moreFailed, loadMore, loadUntilMonth, deletePhotos } = album;

  const rootRef = useRef(null);
  const barRef = useRef(null);
  const sentinelRef = useRef(null);
  const selectButtonRef = useRef(null);
  const uploadButtonRef = useRef(null);
  const fileRef = useRef(null);
  const cancelButtonRef = useRef(null);
  const openedId = useRef(null);
  const jumpRef = useRef(0);
  const selectedRef = useRef(selected);
  selectedRef.current = selected;

  const groups = useMemo(() => groupByMonth(photos, months), [photos, months]);
  const viewIndex = viewingId ? photos.findIndex((p) => p.id === viewingId) : -1;
  const selecting = selected !== null;

  const uploaderOf = (photo) => albumUploader(members, photo.uploaderId);
  const nameOf = (photo) => photoName(photo, uploaderOf(photo));
  const imageUrl = (photo, kind) => gatewayImageUrl(gatewayUrl, photoPath(calendarId, photo, kind));
  const cellOf = (id) => (id ? rootRef.current?.querySelector(`[data-photo-id="${CSS.escape(id)}"]`) : null);

  const pickCalendar = (id) => {
    jumpRef.current += 1;
    rememberCalendar(getSafeLocalStorage(), id);
    setShown(id);
    setSelected(null);
    setNotice(null);
    setJump(null);
  };

  /* 격자 끝에 가까워지면 다음 쪽을 받는다. 받은 뒤에도 끝이 보이면 이어 받도록 장수가 바뀔 때마다 다시 건다 */
  useEffect(() => {
    if (!cursor || moreFailed || !sentinelRef.current) return undefined;
    const observer = new IntersectionObserver((entries) => { if (entries.some((e) => e.isIntersecting)) loadMore(); }, { rootMargin: '1000px 0px' });
    observer.observe(sentinelRef.current);
    return () => observer.disconnect();
  }, [cursor, moreFailed, photos.length, loadMore]);

  const goToMonth = async (month) => {
    const turn = ++jumpRef.current;
    setNotice(null);
    setJump({ month, ready: false });
    const found = await loadUntilMonth(month, () => turn === jumpRef.current);
    if (turn !== jumpRef.current) return;
    setJump(found ? { month, ready: true } : null);
    if (!found) setNotice({ warn: true, text: `${monthTitle(month)} 사진을 불러오지 못했어요. 다시 눌러 주세요.` });
  };
  useLayoutEffect(() => {
    if (!jump?.ready) return;
    const heading = rootRef.current?.querySelector(`[data-month="${jump.month}"]`);
    if (!heading) return;
    heading.scrollIntoView({ block: 'start', behavior: prefersReducedMotion() ? 'auto' : 'smooth' });
    heading.focus({ preventScroll: true });
    setJump(null);
  }, [jump, groups]);

  /* 크게 보기가 원본을 받는 동안 깔 썸네일. 이미 그려진 것만 쓴다 */
  const thumbnailOf = useCallback((id) => rootRef.current?.querySelector(`[data-photo-id="${CSS.escape(id)}"] img`)?.src ?? null, []);

  const openPhoto = useCallback((id) => {
    openedId.current = id;
    setNotice(null);
    setViewingId(id);
  }, []);
  const movePhoto = useCallback((id) => { setNotice(null); setViewingId(id); }, []);

  const toggle = useCallback((id) => {
    const before = selectedRef.current ?? new Set();
    const next = toggleSelected(before, id);
    setNotice(next === before ? { warn: true, text: `한 번에 ${MAX_SELECTED}장까지 고를 수 있어요.` } : null);
    setSelected(next);
  }, []);

  /* 키보드로 위로 올라가면 브라우저는 창 안에 있는 칸을 붙어 있는 줄 뒤에 그대로 둔다. 그때만 줄의 실제 아래쪽(안내가 뜨면 높아진다)까지
     내린다. 8은 포커스 테두리(3px + 2px)가 보일 틈이다 */
  const revealBelowBar = useCallback(({ currentTarget }) => {
    if (!currentTarget.matches(':focus-visible')) return;
    const hidden = barRef.current.getBoundingClientRect().bottom + 8 - currentTarget.getBoundingClientRect().top;
    if (hidden > 0) window.scrollBy({ top: -hidden, behavior: 'instant' });
  }, []);

  /* 크게 보던 사진이 목록에서 사라졌으면(다른 사람이 지움) 닫는다 */
  useEffect(() => {
    if (viewingId && viewIndex < 0 && !deleting) setViewingId(null);
  }, [viewingId, viewIndex, deleting]);

  /* 크게 보기를 닫으면 누른 칸으로, 그 칸이 지워졌으면 고르기 단추로 */
  useLayoutEffect(() => {
    if (viewingId || !openedId.current) return;
    const target = cellOf(openedId.current) ?? selectButtonRef.current ?? rootRef.current;
    openedId.current = null;
    target?.focus();
  }, [viewingId]);

  /* 고르기를 시작하거나 끝내면 누른 단추가 사라진다. 갈 곳을 잃은 포커스만 짝이 되는 단추로 옮긴다 */
  const wasSelecting = useRef(false);
  useLayoutEffect(() => {
    if (wasSelecting.current === selecting) return;
    wasSelecting.current = selecting;
    if (!focusLost(document.activeElement, document.body)) return;
    (selecting ? cancelButtonRef.current : selectButtonRef.current ?? rootRef.current)?.focus();
  }, [selecting]);

  /* 창을 모두 닫고 까닭을 알린다. 그다음 그리기에서 다른 캘린더를 고른다 */
  const leaveLost = (what) => {
    setConfirming(null);
    setSelected(null);
    setViewingId(null);
    setNotice(lostNotice(what));
  };

  const confirmDelete = async () => {
    if (deleting) return;
    if (lost) { leaveLost('사진을 지우지 않았어요'); return; }
    const ids = confirming;
    const fromViewer = viewingId !== null;
    const left = photos.filter((p) => !ids.includes(p.id));
    setDeleting(true);
    const result = await deletePhotos(ids);
    setDeleting(false);
    setConfirming(null);
    setNotice(deleteNotice(result));
    if (result.kind !== 'failed') onChanged();
    const cleared = result.kind === 'deleted' || (result.kind === 'missing' && result.remaining.length === 0);
    if (fromViewer) {
      if (cleared) setViewingId(nextAfterDelete(left, viewIndex));
    } else if (cleared) {
      setSelected(null);
    } else if (result.kind === 'missing') {
      setSelected(new Set(result.remaining));
    }
  };

  /* 지우기 확인 창. 크게 보기 위에 떠 있으면 뒤로 가기는 이 창만 닫는다 */
  useBackClose(() => {
    if (deleting) return false;
    setConfirming(null);
    return true;
  }, confirming !== null);

  const pickFiles = async (e) => {
    const files = [...e.target.files];
    e.target.value = '';
    if (files.length === 0) return;
    /* 파일 고르기 창이 닫히며 포커스가 빠졌을 수 있다. 올리기 창을 닫으면 돌아올 자리를 먼저 잡는다 */
    uploadButtonRef.current?.focus();
    setNotice(null);
    const calendar = calendars.find((c) => c.id === calendarId);
    setUpload({ rows: await readRows(files), calendar });
  };

  const afterUpload = () => {
    rememberCalendar(getSafeLocalStorage(), upload.calendar.id);
    album.reload();
    onChanged();
  };

  if (calendars.length === 0 && !holding) {
    if (loading) return <p className="album-status" role="status">캘린더 불러오는 중…</p>;
    return (
      <div className="empty-state" role={failed ? 'alert' : undefined}>
        {notice?.warn && <AlbumWarning className="album-notice">{notice.text}</AlbumWarning>}
        <p>{failed ? '캘린더를 불러오지 못했어요. 잠시 후 다시 시도해 주세요.' : '아직 참여 중인 캘린더가 없어요. 일정 캘린더에서 캘린더를 만들면 사진을 모아 볼 수 있어요.'}</p>
        {failed && <button type="button" className="btn-primary" onClick={onRetry}>다시 시도</button>}
      </div>
    );
  }

  const askDelete = () => { if (selected.size > 0) setConfirming([...selected]); };
  const closeConfirm = closeUnlessBusy(() => setConfirming(null), deleting);

  return (
    <div className="album" ref={rootRef} tabIndex={-1} role="region" aria-label="앨범">
      <div className="album-bar" ref={barRef}>
        <div className="album-toolbar">
          {/* key가 없으면 React가 "선택" 단추를 같은 자리의 "지우기"로 바꿔 써서 포커스가 지우기에 남는다 */}
          {selecting ? (
            <>
              <p className="album-selected-count" role="status">{selected.size}장 선택</p>
              <button key="delete" type="button" className="btn-danger" aria-disabled={selected.size === 0} onClick={askDelete}>지우기</button>
              <button key="cancel" type="button" className="btn-secondary" ref={cancelButtonRef} onClick={() => { setSelected(null); setNotice(null); }}>취소</button>
            </>
          ) : (
            <>
              {calendars.length > 1 ? (
                <select className="form-select album-calendar" aria-label="앨범을 볼 캘린더" value={calendarId} onChange={(e) => pickCalendar(e.target.value)}>
                  {calendars.map((c) => <option key={c.id} value={c.id}>{c.calendarName}</option>)}
                </select>
              ) : (
                <p className="album-calendar-name">{calendars[0]?.calendarName}</p>
              )}
              <button key="upload" type="button" className="btn-primary" ref={uploadButtonRef} onClick={() => fileRef.current.click()}>사진 올리기</button>
              <input key="files" ref={fileRef} type="file" accept={PHOTO_ACCEPT} multiple hidden onChange={pickFiles} />
              {photos.length > 0 && <button key="select" type="button" className="btn-secondary" ref={selectButtonRef} onClick={() => { setNotice(null); setSelected(new Set()); }}>선택</button>}
            </>
          )}
        </div>
        {months.length > 0 && (
          <ScrollFade as="nav" className="album-months" aria-label="월 빠른 이동">
            {months.map((m) => (
              <button key={m.month} type="button" className="album-month-btn" aria-label={`${monthTitle(m.month)}, ${m.count}장`} aria-busy={jump?.month === m.month} onClick={() => goToMonth(m.month)}>
                {monthTitle(m.month)}<span className="album-month-count">{m.count}</span>
              </button>
            ))}
          </ScrollFade>
        )}
        <p className="album-notice" role="status">{viewingId || notice?.warn ? '' : notice?.text ?? ''}</p>
        {!viewingId && notice?.warn && <AlbumWarning className="album-notice">{notice.text}</AlbumWarning>}
      </div>

      {album.status === 'loading' && <p className="album-status" role="status">사진 불러오는 중…</p>}
      {album.status === 'failed' && (
        <div className="empty-state" role="alert">
          <p>사진을 불러오지 못했어요. {album.error}</p>
          <button type="button" className="btn-primary" onClick={album.reload}>다시 시도</button>
        </div>
      )}
      {album.status === 'ready' && photos.length === 0 && !cursor && (
        <div className="empty-state">
          <p>아직 사진이 없어요.</p>
          <p>위의 “사진 올리기”로, 또는 달력에서 날짜를 눌러 사진을 올릴 수 있어요.</p>
        </div>
      )}

      {groups.map((group) => (
        <section key={group.month} className="album-month" aria-label={`${group.title} 사진 ${group.count}장`}>
          <h2 className="album-month-title" data-month={group.month} tabIndex={-1}>{group.title}<span className="album-month-count">{group.count}장</span></h2>
          <ul className="album-grid">
            {group.cells.map(({ photo, dayLabel }) => (
              <AlbumCell
                key={photo.id} photo={photo} dayLabel={dayLabel} name={nameOf(photo)} url={imageUrl(photo, 'thumbnail')} accessToken={accessToken}
                selecting={selecting} selected={selected?.has(photo.id) ?? false} onOpen={openPhoto} onToggle={toggle} onFocus={revealBelowBar}
              />
            ))}
          </ul>
        </section>
      ))}
      {cursor && (
        <div className="album-more" ref={sentinelRef}>
          {moreFailed ? (
            <>
              <AlbumWarning className="album-more-failed">사진을 더 불러오지 못했어요.</AlbumWarning>
              <button type="button" className="btn-secondary" onClick={() => loadMore()}>다시 시도</button>
            </>
          ) : <p>사진을 더 불러오는 중…</p>}
        </div>
      )}

      {viewIndex >= 0 && (
        <PhotoViewer
          photos={photos} index={viewIndex} hasMore={cursor !== null} moreFailed={moreFailed} notice={notice}
          accessToken={accessToken} imageUrl={imageUrl} thumbnailOf={thumbnailOf} nameOf={nameOf} captionOf={(p) => photoCaption(p, uploaderOf(p))}
          onMove={movePhoto} onLoadMore={loadMore} onClose={() => setViewingId(null)}
          onGoToDay={(p) => (lost ? leaveLost('그 날로 가지 않았어요') : onGoToDay(calendarId, p.photoDate))} onDelete={(p) => setConfirming([p.id])}
        />
      )}
      {upload && (
        <AlbumUpload
          initialRows={upload.rows} calendar={upload.calendar} lost={!calendars.some((c) => c.id === upload.calendar.id)} api={api}
          onUploaded={afterUpload} onClose={(result) => { setUpload(null); setNotice(result); }}
        />
      )}
      {confirming && (
        <Dialog
          title={`사진 ${confirming.length}장을 지울까요?`} describedBy="album-delete-body" busy={deleting} onClose={() => setConfirming(null)}
          actions={(
            <>
              <button type="button" className="btn-secondary" aria-disabled={deleting} onClick={() => closeConfirm?.()}>취소</button>
              <button type="button" className="btn-danger" aria-disabled={deleting} aria-busy={deleting} onClick={confirmDelete}>{deleting ? '지우는 중…' : '지우기'}</button>
            </>
          )}
        >
          <p id="album-delete-body" className="album-delete-body">캘린더 멤버 모두에게서 사라지고 되돌릴 수 없어요.</p>
        </Dialog>
      )}
    </div>
  );
}
