/**
 * @파일명 : PhotoManager
 * @설명 : 리뷰 사진(폰 우선). 큰 "사진 추가" 버튼 하나로 갤러리에서 여러 장 고르기(capture 없음), 고른 즉시 격자 미리보기,
 *        한 장씩 차례로 올리며 장마다 기다림·올리는 중·실패와 "다시 시도"(줄은 lib/uploadStore.js).
 *        올라간 사진은 서버 순서(sort_order)대로 썸네일(?size=thumb), 길게 눌러 끌어 순서 바꾸기(pointer 이벤트) + 앞으로·뒤로 버튼,
 *        캡션(blur에 저장), 확인 후 지우기. 원본을 그대로 올린다(줄이지 않음). 리뷰당 40장.
 *        새 리뷰(review 없음)에서는 고르기만 하고, 리뷰를 만든 뒤 같은 줄이 이어서 올라간다.
 *        초안을 만드는 중에는 올리기·순서·지우기를 막고 이유를 보인다.
 *        사진마다 메뉴 고르기(T-40be): 저장된 시킨 메뉴 + "메뉴 아님" + "AI가 판단"(기본) select. 바꾸면 바로 PATCH, 실패하면 되돌리고 안내.
 *        저장 중에도 select를 끄지 않는다(꺼지면 포커스가 body로 간다, WCAG 2.4.3). 잇달아 바꾸면 사진마다 마지막 요청의 응답만 반영한다.
 *        초안을 만드는 중에도 캡션처럼 고를 수 있다(서버가 막지 않는다).
 *        응답은 지금 목록에서 그 칸만 덮는다(늦게 온 캡션 응답이 그 사이 바꾼 메뉴를 옛 값으로 되돌리지 않게). 한 사진의 같은 칸 PATCH는 차례로 보낸다(lib/serial.js).
 */
import { useEffect, useId, useRef, useState } from 'react';
import { AuthorizedImage, ProgressBar } from '@myworld/ui-common';
import { absolute } from '../api.js';
import { errorText } from '../lib/messages.js';
import { PHOTO_MENU_HINT, photoMenuBody, photoMenuOptions, photoMenuSavedText, photoMenuTag, photoMenuValue } from '../lib/photoMenu.js';
import { createSerial } from '../lib/serial.js';
import { LIMITS, PHOTO_ACCEPT, PHOTO_MAX_COUNT, focusDirAfterMove, movePhotoTo, photoMovedText, photoUrl } from '../lib/review.js';
import { remainingSlots, summary } from '../lib/uploadQueue.js';
import { uploads } from '../lib/uploadStore.js';
import { Modal } from './Modal.jsx';
import { Notice } from './Notice.jsx';
import { useUploads } from './useUploads.js';

/* 길게 누르기: 손가락은 0.4초(그 전에 8px 넘게 움직이면 화면 넘기기), 마우스는 0.15초 */
/* 한 사진의 같은 칸(캡션·메뉴) PATCH는 앞 요청이 끝난 뒤에 보낸다. 서버에 닿는 순서가 뒤집히지 않게 */
const patchQueue = createSerial();

const HOLD_MS = { touch: 400, pen: 400, mouse: 150 };
const MOVE_SLOP = 8;

function CaptionInput({ photo, index, disabled, onSave }) {
  const [value, setValue] = useState(photo.caption ?? '');
  useEffect(() => { setValue(photo.caption ?? ''); }, [photo.caption]);
  return (
    <input
      className="input caption-input"
      value={value}
      maxLength={LIMITS.caption}
      placeholder="캡션 (선택)"
      aria-label={`${index + 1}번째 사진 캡션`}
      readOnly={disabled}
      onChange={(e) => setValue(e.target.value)}
      onBlur={() => { if (!disabled && value !== (photo.caption ?? '')) onSave(photo, value); }}
    />
  );
}

/* 사진 하나의 메뉴 고르기. 폰에서도 한 손으로 고르도록 운영체제 고르기 창을 여는 select */
function PhotoMenuSelect({ photo, index, menus, disabled, pending, hintId, onSave }) {
  const value = pending ?? photoMenuValue(photo);
  if (disabled) {
    const tag = photoMenuTag(photo);
    return tag ? <p className="photo-menu-readonly">{tag}</p> : null;
  }
  return (
    <label className="photo-menu">
      <span className="photo-menu-label" aria-hidden="true">메뉴</span>
      <select className="input photo-menu-select" value={value} aria-busy={pending !== undefined}
              aria-label={`${index + 1}번째 사진 메뉴`} aria-describedby={hintId}
              onChange={(e) => onSave(photo, index, e.target.value)}>
        {photoMenuOptions(menus, value).map((o) => <option key={o.value || 'auto'} value={o.value}>{o.label}</option>)}
      </select>
    </label>
  );
}

/* 고른 사진의 브라우저 미리보기. HEIC처럼 브라우저가 못 그리는 형식은 이름만 */
function LocalPreview({ item }) {
  const url = uploads.previewOf(item.key);
  const [broken, setBroken] = useState(false);
  if (!url || broken) return <span className="photo-local-placeholder" aria-hidden="true">미리보기 없음</span>;
  return <img src={url} alt="" className="photo-thumb" onError={() => setBroken(true)} draggable={false} />;
}

const STATE_TEXT = { waiting: '기다리는 중', uploading: '올리는 중', failed: '실패' };

function PendingTile({ item, created, onRetry, onDismiss }) {
  const message = item.status === 'failed' ? (item.message || errorText({ code: item.code }, 'photo')) : null;
  return (
    <li className={`photo-tile photo-pending photo-${item.status}`}>
      <div className="photo-frame">
        <LocalPreview item={item} />
        <span className="photo-state">
          {item.status === 'waiting' && !created ? '고름' : STATE_TEXT[item.status]}
        </span>
        {item.status === 'uploading' && <ProgressBar label={`${item.name} 올리는 중`} />}
      </div>
      <p className="photo-name" title={item.name}>{item.name}</p>
      {message && <p className="photo-error"><span aria-hidden="true">! </span>{message}</p>}
      {item.status !== 'uploading' && (
        <div className="photo-actions">
          {item.status === 'failed' && item.retryable !== false && created && (
            <button type="button" className="btn btn-secondary btn-small" onClick={() => onRetry(item)}>다시 시도</button>
          )}
          <button type="button" className="btn btn-secondary btn-small" aria-label={`${item.name} 빼기`} onClick={() => onDismiss(item)}>빼기</button>
        </div>
      )}
    </li>
  );
}

export function PhotoManager({ reviews, accessToken, review, queueId, setReview, reload, readOnly, menusDirty }) {
  const photos = review?.photos ?? [];
  const menus = review?.menus ?? [];
  const created = !!review;
  const drafting = review?.draftingYn === 'Y';
  const locked = readOnly || drafting;
  const { queue, uploaded, total, placing } = useUploads(queueId);
  const sum = summary(queue);
  const showGrid = photos.length > 0 || queue.length > 0;
  const [ownBusy, setBusy] = useState(false);
  /* 다시 시도한 사진을 제자리로 옮기는 중(uploadStore placing)에도 사진 옮기기를 막는다 */
  const busy = ownBusy || !!placing;
  const [error, setError] = useState(null);
  const [status, setStatus] = useState('');
  const [deleting, setDeleting] = useState(null); /* { photo, index } */
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [drag, setDrag] = useState(null); /* { from, over } */
  const [menuPending, setMenuPending] = useState({}); /* photoId → 저장 중인 select 값 */
  const menuSeq = useRef(new Map()); /* photoId → 마지막 요청 번호 */
  const menuHintId = useId();
  const fileRef = useRef(null);
  const pickRef = useRef(null);
  const gridRef = useRef(null);
  const press = useRef(null); /* { pointerId, from, x, y, timer, active, el } */
  const buttonRefs = useRef(new Map());
  const announceTimer = useRef(null);
  const focusAfter = useRef(null);

  /* 순서를 바꾼 뒤 같은 사진의 같은 버튼(끝에 닿아 막히면 반대 버튼)에 포커스 */
  useEffect(() => {
    const want = focusAfter.current;
    if (!want || busy) return;
    focusAfter.current = null;
    const usable = (dir) => {
      const el = buttonRefs.current.get(`${want.photoId}:${dir}`);
      return el && !el.disabled ? el : null;
    };
    (usable(want.dir) ?? usable(-want.dir))?.focus();
  }, [photos, busy]);

  /* 끄는 중에는 화면이 넘어가지 않게 touchmove를 막는다(React onTouchMove는 passive라 직접 단다) */
  useEffect(() => {
    const el = gridRef.current;
    if (!el) return undefined;
    const block = (e) => { if (press.current?.active) e.preventDefault(); };
    el.addEventListener('touchmove', block, { passive: false });
    return () => el.removeEventListener('touchmove', block);
  }, [showGrid]);

  useEffect(() => () => clearTimeout(announceTimer.current), []);

  /* 같은 글이 잇달아 와도 다시 읽히도록 알림 칸을 비웠다가 채운다 */
  const announce = (text) => {
    clearTimeout(announceTimer.current);
    setStatus('');
    announceTimer.current = setTimeout(() => setStatus(text), 50);
  };

  const setButtonRef = (key) => (el) => { if (el) buttonRefs.current.set(key, el); else buttonRefs.current.delete(key); };

  const pick = (list) => {
    const files = [...(list ?? [])];
    if (fileRef.current) fileRef.current.value = '';
    if (files.length === 0) return;
    setError(null);
    uploads.add(queueId, files, photos.length);
    setStatus(`사진 ${files.length}장을 골랐어요.${created ? ' 한 장씩 올려요.' : ' 리뷰를 저장하면 올려요.'}`);
  };

  const reorder = async (ids, from, to, dir) => {
    if (!ids || busy) return;
    setError(null);
    setBusy(true);
    try {
      const next = await reviews.reorderPhotos(review.reviewId, ids);
      if (dir) focusAfter.current = { photoId: photos[from].photoId, dir };
      if (Array.isArray(next)) setReview({ photos: next });
      else await reload();
      announce(photoMovedText(from, to, photos[from]?.fileName));
    } catch (e) {
      setError(errorText(e, 'photo'));
      await reload();
    } finally {
      setBusy(false);
    }
  };

  const move = (index, dir) => reorder(movePhotoTo(photos, index, index + dir), index, index + dir, focusDirAfterMove(photos.length, index, dir));

  /* 길게 눌러 끌기. 캡션 칸과 버튼에서 시작한 누름은 끌기가 아니다 */
  const cancelPress = () => {
    clearTimeout(press.current?.timer);
    press.current = null;
    setDrag(null);
  };
  const onPointerDown = (e, index) => {
    if (locked || busy || (e.pointerType === 'mouse' && e.button !== 0) || e.target.closest('input, button, select, label')) return;
    const el = e.currentTarget;
    const pointerId = e.pointerId;
    const state = { pointerId, from: index, x: e.clientX, y: e.clientY, active: false, el };
    state.timer = setTimeout(() => {
      if (press.current !== state) return;
      state.active = true;
      try { el.setPointerCapture(pointerId); } catch { /* 이미 손을 뗐으면 잡을 포인터가 없다 */ }
      navigator.vibrate?.(10);
      setDrag({ from: index, over: index });
    }, HOLD_MS[e.pointerType] ?? 400);
    press.current = state;
  };
  const onPointerMove = (e) => {
    const p = press.current;
    if (!p || p.pointerId !== e.pointerId) return;
    if (!p.active) {
      if (Math.hypot(e.clientX - p.x, e.clientY - p.y) > MOVE_SLOP) cancelPress();
      return;
    }
    e.preventDefault();
    const target = document.elementFromPoint(e.clientX, e.clientY)?.closest('[data-drag-index]');
    if (target) {
      const over = Number(target.getAttribute('data-drag-index'));
      setDrag((d) => (d && d.over !== over ? { ...d, over } : d));
    }
  };
  const onPointerUp = (e) => {
    const p = press.current;
    if (!p || p.pointerId !== e.pointerId) return;
    const from = p.from;
    const wasActive = p.active;
    const over = drag?.over ?? from;
    cancelPress();
    if (wasActive && over !== from) reorder(movePhotoTo(photos, from, over), from, over);
  };

  const saveCaption = async (photo, caption) => {
    setError(null);
    try {
      const next = await patchQueue(`${review.reviewId}:${photo.photoId}:caption`, () => reviews.updateCaption(review.reviewId, photo.photoId, caption));
      const saved = typeof next?.caption === 'string' ? next.caption : caption;
      setReview((r) => ({ photos: (r?.photos ?? []).map((p) => (p.photoId === photo.photoId ? { ...p, caption: saved } : p)) }));
      setStatus('캡션을 저장했어요.');
    } catch (e) {
      setError(errorText(e, 'photo'));
    }
  };

  /*
   * 고른 값을 저장 중 값으로 바로 보이고 PATCH한다. 같은 사진을 잇달아 바꾸면 마지막 요청의 응답만 반영해
   * 늦게 온 옛 응답이 새 값을 덮지 않게 한다. 실패도 마지막 요청일 때만 저장 중 값을 지워 서버 값으로 되돌리고 안내한다
   */
  const saveMenu = async (photo, index, value) => {
    const id = photo.photoId;
    const seq = (menuSeq.current.get(id) ?? 0) + 1;
    menuSeq.current.set(id, seq);
    const latest = () => menuSeq.current.get(id) === seq;
    const clearPending = () => setMenuPending((m) => {
      const rest = { ...m };
      delete rest[id];
      return rest;
    });
    setError(null);
    setMenuPending((m) => ({ ...m, [id]: value }));
    try {
      const next = await patchQueue(`${review.reviewId}:${id}:menu`, () => reviews.updatePhotoMenu(review.reviewId, id, photoMenuBody(value)));
      if (!latest()) return;
      const saved = next && typeof next === 'object' ? next : { menu: photoMenuBody(value).menu };
      setReview((r) => ({ photos: (r?.photos ?? []).map((p) => (p.photoId === id ? { ...p, menu: saved.menu ?? null } : p)) }));
      clearPending();
      announce(photoMenuSavedText(index, saved.menu ?? ''));
    } catch (e) {
      if (!latest()) return;
      clearPending();
      setError(errorText(e, 'photoMenu'));
      await reload();
    }
  };

  const confirmDelete = async () => {
    if (!deleting) return;
    setDeleteBusy(true);
    setError(null);
    try {
      await reviews.deletePhoto(review.reviewId, deleting.photo.photoId);
      setDeleting(null);
      await reload();
      setStatus('사진을 지웠어요.');
      pickRef.current?.focus();
    } catch (e) {
      setDeleting(null);
      setError(errorText(e, 'photo'));
    } finally {
      setDeleteBusy(false);
    }
  };

  const slots = remainingSlots(photos.length, queue);
  const count = photos.length + sum.waiting + sum.uploading;
  const lockReason = drafting ? '초안을 만드는 중이라 사진을 올리거나 순서를 바꾸거나 지울 수 없어요. 캡션은 고칠 수 있어요.'
    : placing ? '다시 올린 사진을 원래 자리로 옮기는 중이에요. 잠시 뒤 순서를 바꿀 수 있어요.' : '';
  const progress = sum.active && created ? `사진 올리는 중 ${uploaded}/${total}` : '';

  return (
    <section className="card" aria-labelledby="photos-title" aria-busy={busy || sum.uploading > 0}>
      {progress && <ProgressBar label={progress} />}
      <div className="section-head">
        <h2 className="section-title" id="photos-title">사진</h2>
        <span className="muted small" aria-live="polite">{count}/{PHOTO_MAX_COUNT}장{readOnly ? '' : ` · ${slots}장 더 올릴 수 있어요`}</span>
      </div>
      {!readOnly && (
        <>
          <input ref={fileRef} type="file" accept={PHOTO_ACCEPT} multiple hidden onChange={(e) => pick(e.target.files)} />
          <button type="button" ref={pickRef} className="btn btn-primary btn-block btn-add-photo" disabled={locked || slots === 0}
                  aria-describedby={drafting ? 'photo-lock' : 'photo-hint'} onClick={() => fileRef.current?.click()}>
            <span aria-hidden="true">＋</span> 사진 추가
          </button>
          <p className="muted small" id="photo-hint">사진첩에서 여러 장을 한 번에 고를 수 있어요. 원본 그대로 올라가요(한 장 20MB까지). 순서는 사진을 길게 눌러 끌어서 바꿔요.</p>
        </>
      )}
      {lockReason && <p className="lock-reason" id="photo-lock">{lockReason}</p>}
      {!readOnly && photos.length > 0 && (
        <p className="muted small" id={menuHintId}>
          {PHOTO_MENU_HINT}{menusDirty ? ' 시킨 메뉴를 고쳤다면 저장한 뒤 고를 수 있어요.' : ''}
        </p>
      )}
      {progress && <p className="upload-progress" aria-hidden="true">{progress}</p>}
      {sum.failed > 0 && created && (
        <Notice action={sum.failed > 1 ? <button type="button" className="btn btn-secondary" onClick={() => uploads.retryAll(queueId)}>모두 다시 시도</button> : null}>
          {sum.failed}장을 올리지 못했어요. 사진마다 이유를 보고 다시 시도하거나 빼 주세요.
        </Notice>
      )}
      {error && <Notice>{error}</Notice>}
      <p className="visually-hidden" role="status" aria-live="polite" aria-atomic="true">{status}</p>
      {!showGrid ? (
        <p className="muted photo-empty">아직 사진이 없어요.</p>
      ) : (
        <ol className={`photo-grid${drag ? ' is-dragging' : ''}`} ref={gridRef} aria-label="사진 순서">
          {photos.map((p, i) => {
            const dragging = drag?.from === i;
            const target = drag && drag.over === i && drag.from !== i;
            return (
              <li key={p.photoId} data-drag-index={i}
                  className={`photo-tile${dragging ? ' dragging' : ''}${target ? ' drop-target' : ''}`}
                  onPointerDown={(e) => onPointerDown(e, i)} onPointerMove={onPointerMove}
                  onPointerUp={onPointerUp} onPointerCancel={cancelPress} onContextMenu={(e) => { if (press.current) e.preventDefault(); }}>
                <div className="photo-frame">
                  <AuthorizedImage url={photoUrl(absolute(p.url), 'thumb')} accessToken={accessToken} alt={p.caption || `${i + 1}번째 사진`} className="photo-thumb" />
                  <span className="photo-badge" aria-hidden="true">{i + 1}</span>
                </div>
                <p className="photo-name" title={p.fileName}>{p.fileName}</p>
                <PhotoMenuSelect photo={p} index={i} menus={menus} disabled={readOnly} pending={menuPending[p.photoId]} hintId={menuHintId} onSave={saveMenu} />
                <CaptionInput photo={p} index={i} disabled={readOnly} onSave={saveCaption} />
                {!readOnly && (
                  <div className="photo-actions">
                    <button type="button" className="btn btn-icon" ref={setButtonRef(`${p.photoId}:-1`)} disabled={locked || busy || i === 0}
                            aria-label={`${i + 1}번째 사진 앞으로`} onClick={() => move(i, -1)}>←</button>
                    <button type="button" className="btn btn-icon" ref={setButtonRef(`${p.photoId}:1`)} disabled={locked || busy || i === photos.length - 1}
                            aria-label={`${i + 1}번째 사진 뒤로`} onClick={() => move(i, 1)}>→</button>
                    <button type="button" className="btn btn-icon btn-danger-text" disabled={locked || busy}
                            aria-label={`${i + 1}번째 사진 지우기`} onClick={() => setDeleting({ photo: p, index: i })}>✕</button>
                  </div>
                )}
              </li>
            );
          })}
          {queue.map((item) => (
            <PendingTile key={item.key} item={item} created={created}
                         onRetry={(it) => uploads.retry(queueId, it.key)} onDismiss={(it) => uploads.dismiss(queueId, it.key)} />
          ))}
        </ol>
      )}
      {deleting && (
        <Modal
          title="사진 지우기"
          busy={deleteBusy}
          onClose={() => setDeleting(null)}
          actions={(
            <>
              <button type="button" className="btn btn-secondary" disabled={deleteBusy} onClick={() => setDeleting(null)}>취소</button>
              <button type="button" className="btn btn-danger" disabled={deleteBusy} onClick={confirmDelete}>{deleteBusy ? '지우는 중…' : '지우기'}</button>
            </>
          )}
        >
          <p>{deleting.index + 1}번째 사진({deleting.photo.fileName})을 지울까요? 뒤 사진이 한 칸씩 당겨지고, 초안의 사진 블록 이름도 바뀌어요.</p>
        </Modal>
      )}
    </section>
  );
}
