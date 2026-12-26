/**
 * @작성자 : zemnnni
 * @파일명 : PhotoViewer
 * @작성일 : 2026-12-26
 * @설명 : 앨범 사진 크게 보기. 화면을 덮고 좌우 단추·← →·밀기로 넘기고 뒤로 가기로도 닫는다. 원본을 받는 동안에는 격자가 이미 받은 썸네일을 같은 자리에 깐다.
 *        지금 사진의 원본을 먼저 받고, 다 받으면 앞뒤 한 장을 숨겨서 미리 그려 두므로 넘길 때 바로 보인다.
 *        body에 포털로 그려 앱 전체(헤더, 달력)를 뒤 화면으로 막는다. 닫은 뒤의 포커스는 연 쪽(AlbumView)이 돌려준다.
 *
 * Props:
 *   photos, index        받은 사진 전부와 지금 보는 자리
 *   hasMore, moreFailed  받을 쪽이 더 있는지, 마지막으로 받다가 실패했는지
 *   notice               지우기 결과 안내({ warn, text } 또는 null)
 *   imageUrl(photo, kind), nameOf(photo), captionOf(photo)
 *   thumbnailOf(id)      격자에 그려진 썸네일의 blob 주소. 없으면 null
 *   onMove(id), onLoadMore(), onClose(), onGoToDay(photo), onDelete(photo)
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { AuthorizedImage, isTopModalLayer, trapTabIn, useModalEscape, useModalLayer } from '@myworld/ui-common';
import { downloadName, swipeStep } from './album.js';
import AlbumWarning from './AlbumWarning.jsx';
import { useBackClose } from './useBackClose.js';
import { useDownload } from './useDownload.js';
import ViewerMenu from './ViewerMenu.jsx';

/* 끝에서 이만큼 남으면 다음 쪽을 미리 받는다 */
const LOAD_AHEAD = 5;
/* 두 손가락으로 화면을 키웠는지 */
const isZoomed = () => (window.visualViewport?.scale ?? 1) > 1.05;
const DOWNLOAD_FAILED = '사진을 내려받지 못했어요. 잠시 후 다시 시도해 주세요.';

function Arrow({ points }) {
  return (
    <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <polyline points={points} />
    </svg>
  );
}

/* load가 아니면 원본을 아직 받지 않는다(지금 사진이 먼저다). 썸네일은 새로 받지 않고, 원본이 그려지면 뗀다 */
function Slide({ id, current, load, loaded, findThumbnail, url, accessToken, name, onLoaded, onGone }) {
  const [thumbnail] = useState(() => findThumbnail(id));
  useEffect(() => () => onGone(id), [id, onGone]);
  return (
    <div className={`photo-viewer-slide${current ? ' current' : ''}`} aria-hidden={!current} onLoadCapture={(e) => { if (e.target.classList.contains('photo-viewer-img')) onLoaded(id); }}>
      {load && <AuthorizedImage className="photo-viewer-img" url={url} accessToken={accessToken} alt={name} />}
      {thumbnail && !loaded && <img className="photo-viewer-thumb" src={thumbnail} alt="" draggable={false} />}
      {/* 화면 읽기 도구에는 원본 자리(AuthorizedImage)가 받는 중임을 알린다. 받지 못하면 CSS가 이 표시를 숨기고 자리의 안내가 보인다 */}
      {load && !loaded && <span className="photo-viewer-loading" aria-hidden="true">사진 받는 중…</span>}
    </div>
  );
}

export default function PhotoViewer({
  photos, index, hasMore, moreFailed, notice, accessToken, imageUrl, thumbnailOf, nameOf, captionOf, onMove, onLoadMore, onClose, onGoToDay, onDelete,
}) {
  const overlayRef = useRef(null);
  const closeRef = useRef(null);
  const stageRef = useRef(null);
  const touchRef = useRef(null); /* 한 손가락으로 밀기 시작한 자리 */
  const [downloading, download] = useDownload(accessToken);
  const [error, setError] = useState('');
  /* 마지막 장에서 다음을 눌러 다음 쪽을 기다리는 사진 id. 쪽이 붙으면 넘어간다 */
  const [waitingAfter, setWaitingAfter] = useState(null);
  const [zoomed, setZoomed] = useState(isZoomed); /* 앨범에서 이미 키운 채로 열 수 있다 */
  const [loadedIds, setLoadedIds] = useState(() => new Set()); /* 원본이 그려진 사진 */
  const markLoaded = useCallback((id) => setLoadedIds((ids) => new Set(ids).add(id)), []);
  const forget = useCallback((id) => setLoadedIds((ids) => (ids.has(id) ? new Set([...ids].filter((x) => x !== id)) : ids)), []);
  const photo = photos[index];
  const canPrev = index > 0;
  const canNext = index < photos.length - 1 || hasMore;

  useModalLayer(overlayRef);
  useModalEscape(overlayRef, () => onClose, { capture: false, skipIf: (e) => e.defaultPrevented });
  useBackClose(onClose);
  useEffect(() => { closeRef.current?.focus(); }, []);

  const step = (by) => {
    setError('');
    const target = photos[index + by];
    if (target) { setWaitingAfter(null); onMove(target.id); return; }
    if (by < 0 || !hasMore) return;
    setWaitingAfter(photo.id);
    onLoadMore();
  };

  useEffect(() => {
    if (hasMore && !moreFailed && index >= photos.length - LOAD_AHEAD) onLoadMore();
  }, [hasMore, moreFailed, index, photos.length, onLoadMore]);

  useEffect(() => {
    if (!waitingAfter) return;
    const next = photos[photos.findIndex((p) => p.id === waitingAfter) + 1];
    if (next) { setWaitingAfter(null); onMove(next.id); } else if (!hasMore) setWaitingAfter(null);
  }, [photos, hasMore, waitingAfter, onMove]);

  useEffect(() => {
    if (!moreFailed || !waitingAfter) return;
    setWaitingAfter(null);
    setError('다음 사진을 불러오지 못했어요. 다시 눌러 주세요.');
  }, [moreFailed, waitingAfter]);

  const stepRef = useRef(step);
  stepRef.current = step;
  useEffect(() => {
    const onKey = (e) => {
      if (!isTopModalLayer(overlayRef.current) || e.altKey || e.ctrlKey || e.metaKey) return;
      if (e.key === 'ArrowLeft') stepRef.current(-1);
      else if (e.key === 'ArrowRight') stepRef.current(1);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  /* 두 손가락으로 키운 동안에는 한 손가락 끌기를 사진 옮겨 보기로 두고 넘기지 않는다 */
  useEffect(() => {
    const vv = window.visualViewport;
    if (!vv) return undefined;
    const onResize = () => setZoomed(isZoomed());
    vv.addEventListener('resize', onResize);
    return () => vv.removeEventListener('resize', onResize);
  }, []);

  /*
   * 한 손가락 밀기의 기본 동작(스크롤·관성)을 막는다. 두면 Chromium이 밀기를 관성 스크롤로도 보고, 뒤이은 첫 탭(닫기 등)을
   * 그것을 멈추는 탭으로 삼켜 click이 오지 않는다. React의 onTouchMove는 passive라 막을 수 없어 직접 건다
   */
  useEffect(() => {
    const stage = stageRef.current;
    const onTouchMove = (e) => { if (touchRef.current && e.touches.length === 1 && e.cancelable) e.preventDefault(); };
    stage.addEventListener('touchmove', onTouchMove, { passive: false });
    return () => stage.removeEventListener('touchmove', onTouchMove);
  }, []);

  const point = (touch) => ({ x: touch.clientX, y: touch.clientY });
  const onTouchStart = (e) => { touchRef.current = e.touches.length === 1 && !isZoomed() ? point(e.touches[0]) : null; };
  const onTouchEnd = (e) => {
    const by = touchRef.current ? swipeStep(touchRef.current, point(e.changedTouches[0])) : 0;
    touchRef.current = null;
    if (by) step(by);
  };

  const downloadOriginal = async () => {
    setError('');
    if (!await download(imageUrl(photo, 'original'), (type) => downloadName(photo, type))) setError(DOWNLOAD_FAILED);
  };

  const message = error ? { warn: true, text: error } : waitingAfter ? { text: '다음 사진을 불러오는 중…' } : notice;

  return createPortal(
    <div className="photo-viewer" ref={overlayRef} role="dialog" aria-modal="true" aria-label="사진 크게 보기" onKeyDown={(e) => trapTabIn(overlayRef.current, e)}>
      <div className="photo-viewer-header">
        <button type="button" className="photo-viewer-btn" ref={closeRef} aria-label="닫기" onClick={onClose}>✕</button>
        <p className="photo-viewer-caption" aria-live="polite">{captionOf(photo)}</p>
        <ViewerMenu
          label="사진 메뉴"
          items={[
            { label: downloading ? '내려받는 중…' : '원본 내려받기', disabled: downloading, onPick: downloadOriginal },
            { label: '이 날로 가기', onPick: () => onGoToDay(photo) },
            { label: '지우기', danger: true, onPick: () => onDelete(photo) },
          ]}
        />
      </div>
      <div className={`photo-viewer-stage${zoomed ? ' zoomed' : ''}`} ref={stageRef} onTouchStart={onTouchStart} onTouchEnd={onTouchEnd} onTouchCancel={() => { touchRef.current = null; }}>
        {photos.slice(Math.max(0, index - 1), index + 2).map((p) => (
          <Slide
            key={p.id} id={p.id} current={p.id === photo.id} loaded={loadedIds.has(p.id)}
            load={p.id === photo.id || loadedIds.has(p.id) || loadedIds.has(photo.id)}
            findThumbnail={thumbnailOf} url={imageUrl(p, 'original')} accessToken={accessToken} name={nameOf(p)} onLoaded={markLoaded} onGone={forget}
          />
        ))}
        <button type="button" className="photo-viewer-btn photo-viewer-prev" aria-label="앞 사진" aria-disabled={!canPrev} onClick={() => step(-1)}><Arrow points="15 18 9 12 15 6" /></button>
        <button type="button" className="photo-viewer-btn photo-viewer-next" aria-label="다음 사진" aria-disabled={!canNext} onClick={() => step(1)}><Arrow points="9 18 15 12 9 6" /></button>
      </div>
      <div className="photo-viewer-message">
        <p role="status">{message?.warn ? '' : message?.text ?? ''}</p>
        {message?.warn && <AlbumWarning className="photo-viewer-warning">{message.text}</AlbumWarning>}
      </div>
    </div>,
    document.body,
  );
}
