/**
 * @파일명 : PhotoManager
 * @설명 : 리뷰 사진(폰 우선). 큰 "사진 추가" 버튼 하나로 갤러리에서 여러 장 고르기(capture 없음), 고른 즉시 격자 미리보기,
 *        한 장씩 차례로 올리며 장마다 기다림·올리는 중·실패와 "다시 시도"(줄은 lib/uploadStore.js).
 *        올라간 사진은 서버 순서(sort_order)대로 썸네일(?size=thumb), 길게 눌러 끌어 순서 바꾸기(pointer 이벤트) + 앞으로·뒤로 버튼,
 *        캡션(blur에 저장), 확인 후 지우기. 원본을 그대로 올린다(줄이지 않음). 리뷰당 200장(서비스 상한, T-40bm 전에는 40장).
 *        사진이 많아도 버벅이지 않게 목록은 썸네일만 쓰고, 한 번에 한 장씩 올린다(lib/uploadQueue.js).
 *        새 리뷰(review 없음)에서는 고르기만 하고, 리뷰를 만든 뒤 같은 줄이 이어서 올라간다.
 *        초안을 만드는 중에는 올리기·순서·지우기를 막고 이유를 보인다.
 *        사진마다 메뉴 고르기(T-40be): 저장된 시킨 메뉴 + "메뉴 아님" + "AI가 판단"(기본) select. 바꾸면 바로 PATCH, 실패하면 되돌리고 안내.
 *        저장 중에도 select를 끄지 않는다(꺼지면 포커스가 body로 간다, WCAG 2.4.3). 잇달아 바꾸면 사진마다 마지막 요청의 응답만 반영한다.
 *        초안을 만드는 중에도 캡션처럼 고를 수 있다(서버가 막지 않는다).
 *        응답은 지금 목록에서 그 칸만 덮는다(늦게 온 캡션 응답이 그 사이 바꾼 메뉴를 옛 값으로 되돌리지 않게). 한 사진의 같은 칸 PATCH는 차례로 보낸다(lib/serial.js).
 *        사진 분석(T-40bm, 서버 T-40bk): "사진 분석" 버튼(POST photos/analyze, 이미 분석이 있으면 확인 창)과 상태(분석 중·완료·일부 못 함).
 *        분석 중에는 몇 초마다 리뷰를 읽어 분석 칸만 옮기고(lib/photoGroups.js mergeAnalysis), 진척 없이 오래 지나면 멈춘다. 숨은 탭에서는 읽지 않는다.
 *        분석이 있으면 "종류별"로 묶어 보인다(외관·내부·메뉴판·밑반찬·메뉴별 음식·기타, 접고 펴기). 사진마다 종류 select·메뉴 select(T-40be와 같은 것)·
 *        점수 별·한 줄 설명, 사람이 고친 값은 "직접 고침". 종류는 바꾸면 바로 PATCH kind. "올린 순서" 보기는 예전 그대로(순서 바꾸기·캡션).
 *        vlog는 찍은 시각을 모르는 사진에만 "찍은 시각 없음"을 붙이고, 사진 안내가 그런 사진이 놓이는 자리를 말한다(T-128f, lib/vlog.js photoTimeHint).
 *        순서·종류·메뉴·캡션·지우기는 보내면서 lib/photoSaves.js에 적어 초안이 기다리게 한다(T-128j). 초안을 시작하는 동안(starting)에는 캡션 말고는 막고 이유를 보인다. 서버의 상태를 읽지 못했으면(unread) 이유가 그 말로 바뀐다(T-128k).
 */
import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import { AuthorizedImage, ProgressBar, SegmentedControl } from '@myworld/ui-common';
import { absolute } from '../api.js';
import { errorText } from '../lib/messages.js';
import {
  ANALYZE_POLL_MS, ANALYZE_STALL_MS, KIND_LABELS, analyzeCalls, KIND_OPTIONS, analysisStatus, analysisStatusText, isAnalyzed, mergeAnalysis, ownerEdited, photoGroups,
  knownKind, photoKindBody, photoNote, resolvePhoto, scoreStars,
} from '../lib/photoGroups.js';
import { PHOTO_MENU_HINT, photoMenuBody, photoMenuOptions, photoMenuSavedText, photoMenuTag, photoMenuValue } from '../lib/photoMenu.js';
import { photoSaves } from '../lib/photoSaves.js';
import { createSerial } from '../lib/serial.js';
import { LIMITS, PHOTO_ACCEPT, PHOTO_MAX_COUNT, focusDirAfterMove, movePhotoTo, photoMovedText, photoUrl } from '../lib/review.js';
import { remainingSlots, summary } from '../lib/uploadQueue.js';
import { uploads } from '../lib/uploadStore.js';
import { NO_TIME_TEXT, hasNoTime, photoTimeHint } from '../lib/vlog.js';
import { Modal } from './Modal.jsx';
import { Notice } from './Notice.jsx';
import { usePageVisible } from './usePageVisible.js';
import { useUploads } from './useUploads.js';

/* 길게 누르기: 손가락은 0.4초(그 전에 8px 넘게 움직이면 화면 넘기기), 마우스는 0.15초 */
/* 한 사진의 같은 칸(캡션·메뉴) PATCH와 한 리뷰의 순서 PATCH는 앞 요청이 끝난 뒤에 보낸다. 서버에 닿는 순서가 뒤집히지 않게 */
const patchQueue = createSerial();

const HOLD_MS = { touch: 400, pen: 400, mouse: 150 };
const MOVE_SLOP = 8;
/* 서버 렌더(시험)에는 화면이 없다 */
const useScreenEffect = typeof document === 'undefined' ? useEffect : useLayoutEffect;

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
function PhotoMenuSelect({ photo, index, menus, disabled, starting, pending, hintId, onSave }) {
  const value = pending ?? photoMenuValue(photo);
  if (disabled) {
    const tag = photoMenuTag(photo);
    return tag ? <p className="photo-menu-readonly">{tag}</p> : null;
  }
  return (
    <label className="photo-menu">
      <span className="photo-menu-label" aria-hidden="true">메뉴</span>
      <select className="input photo-menu-select" value={value} aria-busy={pending !== undefined} disabled={starting}
              aria-label={`${index + 1}번째 사진 메뉴`} aria-describedby={starting ? 'photo-lock' : hintId}
              onChange={(e) => onSave(photo, index, e.target.value)}>
        {photoMenuOptions(menus, value).map((o) => <option key={o.value || 'auto'} value={o.value}>{o.label}</option>)}
      </select>
    </label>
  );
}

/* 사진 하나의 종류 고르기. "AI가 판단"(사람 값 풀기)과 여섯 종류. 확정 뒤에는 글로만 */
function PhotoKindSelect({ photo, index, disabled, starting, pending, onSave }) {
  const value = pending ?? knownKind(photo.kind) ?? '';
  if (disabled) {
    const eff = resolvePhoto(photo);
    return eff.kind ? <p className="photo-menu-readonly">종류: {KIND_LABELS[eff.kind]}</p> : null;
  }
  const guess = isAnalyzed(photo) ? KIND_LABELS[knownKind(photo.analysis.kind)] : null;
  return (
    <label className="photo-menu">
      <span className="photo-menu-label" aria-hidden="true">종류</span>
      <select className="input photo-menu-select" value={value} aria-busy={pending !== undefined} disabled={starting} aria-describedby={starting ? 'photo-lock' : undefined}
              aria-label={`${index + 1}번째 사진 종류`} onChange={(e) => onSave(photo, index, e.target.value)}>
        {KIND_OPTIONS.map((o) => (
          <option key={o.value || 'auto'} value={o.value}>{o.value === '' && guess ? `AI가 판단(${guess})` : o.label}</option>
        ))}
      </select>
    </label>
  );
}

/* 분석 결과 한 줄: 종류 칩, 직접 고침, 점수 별, 설명 */
function AnalysisLine({ photo }) {
  const eff = resolvePhoto(photo);
  const stars = scoreStars(eff.score);
  const note = photoNote(photo);
  if (!eff.kind && !stars && !note) return null;
  return (
    <div className="photo-analysis">
      <p className="photo-chips">
        {eff.kind && <span className="photo-kind">{KIND_LABELS[eff.kind]}{eff.menu ? ` · ${eff.menu}` : ''}</span>}
        {ownerEdited(eff) && <span className="chip chip-owner">직접 고침</span>}
        {stars && <span className="score-stars" role="img" aria-label={stars.label}>{stars.stars}</span>}
      </p>
      {note && <p className="photo-note" title={note}>{note}</p>}
    </div>
  );
}

/* 고른 사진의 브라우저 미리보기. HEIC처럼 브라우저가 못 그리는 형식은 이름만 */
function LocalPreview({ item }) {
  const url = uploads.previewOf(item.key);
  const [broken, setBroken] = useState(false);
  if (!url || broken) return <span className="photo-local-placeholder" aria-hidden="true">미리보기 없음</span>;
  return <img src={url} alt="" className="photo-thumb" onError={() => setBroken(true)} draggable={false} />;
}

const PHOTO_VIEWS = [{ value: 'groups', label: '종류별' }, { value: 'order', label: '올린 순서' }];

const STARTING_REASON = '초안을 시작하는 중이라 사진을 바꾸거나 지울 수 없어요. 캡션은 고칠 수 있어요.';
/* 서버가 초안을 만드는 중인지 읽지 못했다(T-128k) */
const UNREAD_REASON = '지금 상태를 몰라 사진을 바꾸거나 지울 수 없어요. 캡션은 고칠 수 있어요.';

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

export function PhotoManager({ reviews, accessToken, review, queueId, setReview, reload, readOnly, menusDirty, starting = false, unread = false, vlog = false }) {
  const photos = review?.photos ?? [];
  const menus = review?.menus ?? [];
  const showMenus = !vlog || menus.length > 0; /* 메뉴가 없는 vlog에는 사진마다 메뉴 고르기가 없다 */
  const created = !!review;
  const drafting = review?.draftingYn === 'Y';
  const locked = readOnly || drafting;
  const fixed = locked || starting; /* 순서와 지우기를 막는다. 사진 더하기는 초안을 시작하기 전까지 된다 */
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
  const [kindPending, setKindPending] = useState({}); /* photoId → 저장 중인 종류 값 */
  const kindSeq = useRef(new Map());
  const gridSection = useRef(null);
  const [mode, setMode] = useState(null); /* null(분석이 있으면 종류별) | 'groups' | 'order' */
  const [analyzing, setAnalyzing] = useState(null); /* { progressAt, done, stalled } */
  const [analyzeBusy, setAnalyzeBusy] = useState(false);
  const [analyzeAsk, setAnalyzeAsk] = useState(false);
  const analyzeRef = useRef(null);
  const kindFocus = useRef(null); /* 종류·메뉴를 바꿔 사진이 다른 묶음으로 옮겨 가면 포커스를 그 사진의 종류 select에 다시 둔다 */
  const visible = usePageVisible((away) => setAnalyzing((a) => (a && !a.stalled ? { ...a, progressAt: a.progressAt + away } : a)));
  const menuHintId = useId();
  const fileRef = useRef(null);
  const pickRef = useRef(null);
  const gridRef = useRef(null);
  const press = useRef(null); /* { pointerId, from, x, y, timer, active, el } */
  const buttonRefs = useRef(new Map());
  const announceTimer = useRef(null);
  const focusAfter = useRef(null);
  const startingFocus = useRef(null);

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
  }, [showGrid, mode, analyzing]);

  /*
   * 분석 중: 몇 초마다 리뷰를 읽어 분석 칸만 옮긴다. 모두 분석되면 끝, 진척 없이 ANALYZE_STALL_MS가 지나면 멈추고 "일부 못 함".
   * 숨은 탭에서는 읽지 않고 다시 보이면 이어 간다(숨은 시간은 기다림에 넣지 않는다)
   */
  const reviewId = review?.reviewId;
  useEffect(() => {
    if (!analyzing || analyzing.stalled || !reviewId || !visible) return undefined;
    let active = true;
    const timer = setTimeout(async () => {
      let fresh = null;
      try {
        fresh = await reviews.get(reviewId);
      } catch {
        /* 한 번 못 읽어도 다음에 다시 읽는다 */
      }
      if (!active) return;
      const list = fresh?.photos;
      if (Array.isArray(list)) setReview((r) => ({ photos: mergeAnalysis(r?.photos ?? [], list) }));
      const done = Array.isArray(list) ? list.filter(isAnalyzed).length : analyzing.done;
      const now = Date.now();
      if (Array.isArray(list) && list.length > 0 && done === list.length) setAnalyzing(null);
      else if (done > analyzing.done) setAnalyzing({ progressAt: now, done, stalled: false });
      else if (now - analyzing.progressAt > ANALYZE_STALL_MS) setAnalyzing({ ...analyzing, stalled: true });
      else setAnalyzing({ ...analyzing });
    }, ANALYZE_POLL_MS);
    return () => { active = false; clearTimeout(timer); };
  }, [analyzing, reviewId, reviews, setReview, visible]);

  useEffect(() => () => clearTimeout(announceTimer.current), []);

  useEffect(() => {
    const label = kindFocus.current;
    if (!label) return;
    kindFocus.current = null;
    const el = gridSection.current?.querySelector(`select[aria-label="${label}"]`);
    if (el && document.activeElement !== el) el.focus();
  }, [photos]);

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
      const next = await photoSaves.track(review.reviewId, patchQueue(`${review.reviewId}:order`, () => reviews.reorderPhotos(review.reviewId, ids)));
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
    if (fixed || busy || (e.pointerType === 'mouse' && e.button !== 0) || e.target.closest('input, button, select, label')) return;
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

  /* 막힌 select는 포커스를 잃는다. 풀리면 있던 곳으로 되돌린다(사진을 다 올려 초안이 저절로 시작할 때). 끌던 사진은 놓는다 */
  useScreenEffect(() => {
    if (starting) {
      const el = document.activeElement;
      startingFocus.current = gridSection.current?.contains(el) ? el : null;
      cancelPress();
      return;
    }
    const el = startingFocus.current;
    startingFocus.current = null;
    if (el?.isConnected && document.activeElement === document.body) el.focus();
  }, [starting]);

  const saveCaption = async (photo, caption) => {
    setError(null);
    try {
      const next = await photoSaves.track(review.reviewId, patchQueue(`${review.reviewId}:${photo.photoId}:caption`, () => reviews.updateCaption(review.reviewId, photo.photoId, caption)));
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
      const next = await photoSaves.track(review.reviewId, patchQueue(`${review.reviewId}:${id}:menu`, () => reviews.updatePhotoMenu(review.reviewId, id, photoMenuBody(value))));
      if (!latest()) return;
      const saved = next && typeof next === 'object' ? next : { menu: photoMenuBody(value).menu };
      /* 종류별 보기에서는 메뉴를 바꾸면 사진이 다른 묶음으로 옮겨 가므로 포커스를 다시 둔다 */
      if (document.activeElement?.getAttribute('aria-label') === `${index + 1}번째 사진 메뉴`) kindFocus.current = `${index + 1}번째 사진 메뉴`;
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

  /* 종류 고르기. 메뉴 고르기와 같이 마지막 요청의 응답만 반영하고, 실패하면 서버 값으로 되돌린다 */
  const saveKind = async (photo, index, value) => {
    const id = photo.photoId;
    const seq = (kindSeq.current.get(id) ?? 0) + 1;
    kindSeq.current.set(id, seq);
    const latest = () => kindSeq.current.get(id) === seq;
    const clearPending = () => setKindPending((m) => {
      const rest = { ...m };
      delete rest[id];
      return rest;
    });
    setError(null);
    setKindPending((m) => ({ ...m, [id]: value }));
    try {
      const next = await photoSaves.track(review.reviewId, patchQueue(`${review.reviewId}:${id}:kind`, () => reviews.updatePhoto(review.reviewId, id, photoKindBody(value))));
      if (!latest()) return;
      const kind = next && typeof next === 'object' && 'kind' in next ? next.kind : photoKindBody(value).kind;
      if (document.activeElement?.getAttribute('aria-label') === `${index + 1}번째 사진 종류`) kindFocus.current = `${index + 1}번째 사진 종류`;
      setReview((r) => ({ photos: (r?.photos ?? []).map((p) => (p.photoId === id ? { ...p, kind: kind ?? null } : p)) }));
      clearPending();
      announce(`${index + 1}번째 사진 종류를 "${kind ? KIND_LABELS[knownKind(kind)] : 'AI가 판단'}"(으)로 정했어요.`);
    } catch (e) {
      if (!latest()) return;
      clearPending();
      setError(errorText(e, 'photoEdit'));
      await reload();
    }
  };

  /* 사진 분석 다시: 서버가 분석을 지우고 백그라운드로 읽는다. 응답(분석 없는 목록)을 보이고 분석 중으로 둔다 */
  const analyze = async () => {
    setAnalyzeAsk(false);
    setAnalyzeBusy(true);
    setError(null);
    try {
      const next = await reviews.analyzePhotos(review.reviewId);
      if (Array.isArray(next)) setReview((r) => ({ photos: mergeAnalysis(r?.photos ?? [], next) }));
      setAnalyzing({ progressAt: Date.now(), done: 0, stalled: false });
      setMode('groups');
      announce('사진 분석을 시작했어요. 끝나면 종류별로 묶어 보여요.');
    } catch (e) {
      setError(errorText(e, 'analyze'));
    } finally {
      setAnalyzeBusy(false);
      analyzeRef.current?.focus();
    }
  };

  /* 지운 뒤 목록을 다시 읽을 때까지가 지우기다. 남은 사진이 있는지는 다시 읽어야 안다 */
  const deleteNow = async (photoId) => {
    await reviews.deletePhoto(review.reviewId, photoId);
    setDeleting(null);
    await reload();
  };

  const confirmDelete = async () => {
    if (!deleting || fixed) return;
    setDeleteBusy(true);
    setError(null);
    try {
      await photoSaves.track(review.reviewId, deleteNow(deleting.photo.photoId));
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
    : starting ? (unread ? UNREAD_REASON : STARTING_REASON)
    : placing ? '다시 올린 사진을 원래 자리로 옮기는 중이에요. 잠시 뒤 순서를 바꿀 수 있어요.' : '';
  const progress = sum.active && created ? `사진 올리는 중 ${uploaded}/${total}` : '';
  const anyAnalyzed = photos.some(isAnalyzed);
  const aStatus = analysisStatus(photos, { started: !!analyzing, stalled: !!analyzing?.stalled });
  const running = aStatus.state === 'running';
  const prevAnalyze = useRef(aStatus.state);
  useEffect(() => {
    const before = prevAnalyze.current;
    prevAnalyze.current = aStatus.state;
    if (before !== 'running' || aStatus.state === 'running') return;
    if (aStatus.state === 'done') announce(`사진 분석 완료 ${aStatus.total}장`);
    else if (aStatus.state === 'partial') announce(`사진 ${aStatus.total - aStatus.done}장은 분석하지 못했어요.`);
    else if (aStatus.state === 'failed') announce('사진 분석이 끝나지 않았어요.');
  }, [aStatus.state]);
  const view = mode ?? (anyAnalyzed || running ? 'groups' : 'order');
  const groups = view === 'groups' ? photoGroups(photos, menus, { showMenus }) : [];
  const analyzeBlocked = drafting ? '초안을 만드는 중이라 끝난 뒤 분석할 수 있어요.'
    : sum.active ? '사진을 다 올린 뒤 분석할 수 있어요.' : '';
  const analyzeDisabled = !!analyzeBlocked || running || analyzeBusy;
  const startAnalyze = () => {
    if (analyzeDisabled) return;
    if (anyAnalyzed) setAnalyzeAsk(true);
    else analyze();
  };

  /* 종류별 보기의 사진 한 칸: 썸네일·번호, 이름, 분석 한 줄, 종류·메뉴 select */
  const groupTile = ({ photo: p, index: i }) => (
    <li key={p.photoId} className="photo-tile">
      <div className="photo-frame">
        <AuthorizedImage url={photoUrl(absolute(p.url), 'thumb')} accessToken={accessToken} alt={p.caption || `${i + 1}번째 사진`} className="photo-thumb" />
        <span className="photo-badge" aria-hidden="true">{i + 1}</span>
      </div>
      <p className="photo-name" title={p.fileName}>{p.fileName}</p>
      {vlog && hasNoTime(p) && <p className="photo-no-time">{NO_TIME_TEXT}</p>}
      <AnalysisLine photo={p} />
      <PhotoKindSelect photo={p} index={i} disabled={readOnly} starting={starting} pending={kindPending[p.photoId]} onSave={saveKind} />
      {showMenus && <PhotoMenuSelect photo={p} index={i} menus={menus} disabled={readOnly} starting={starting} pending={menuPending[p.photoId]} hintId={menuHintId} onSave={saveMenu} />}
    </li>
  );

  return (
    <section className="card" ref={gridSection} aria-labelledby="photos-title" aria-busy={busy || sum.uploading > 0}>
      {progress && <ProgressBar label={progress} />}
      <div className="section-head">
        <h2 className="section-title" id="photos-title" tabIndex={-1}>사진</h2>
        <span className="muted small" aria-live="polite">{count}/{PHOTO_MAX_COUNT}장</span>
      </div>
      {!readOnly && (
        <>
          <input ref={fileRef} type="file" accept={PHOTO_ACCEPT} multiple hidden onChange={(e) => pick(e.target.files)} />
          <button type="button" ref={pickRef} className="btn btn-secondary btn-block btn-add-photo" disabled={locked || slots === 0}
                  aria-describedby={drafting ? 'photo-lock' : 'photo-hint'} onClick={() => fileRef.current?.click()}>
            <span aria-hidden="true">＋</span> 사진 추가
          </button>
          <p className="muted small keep-words" id="photo-hint">
            여러 장을 한 번에 고를 수 있어요(한 장 20MB까지).{' '}
            {vlog ? photoTimeHint(photos) : '사진을 길게 눌러 끌면 순서가 바뀌어요.'}
          </p>
        </>
      )}
      {lockReason && <p className="lock-reason" id="photo-lock">{lockReason}</p>}
      {!readOnly && showMenus && photos.length > 0 && (
        <p className="muted small" id={menuHintId}>
          {PHOTO_MENU_HINT}{menusDirty ? ' 시킨 메뉴를 고쳤다면 저장한 뒤 고를 수 있어요.' : ''}
        </p>
      )}
      {created && photos.length > 0 && (!readOnly || anyAnalyzed) && (
        <div className="analyze-bar">
          {!readOnly && (
            <button type="button" ref={analyzeRef} className="btn btn-secondary" aria-disabled={analyzeDisabled || undefined}
                    aria-describedby="analyze-status" onClick={startAnalyze}>
              {analyzeBusy ? '분석 시작하는 중…' : anyAnalyzed ? '사진 다시 분석' : '사진 분석'}
            </button>
          )}
          <p className={`analyze-status${aStatus.state === 'partial' || aStatus.state === 'failed' ? ' inline-warning' : ' muted'} small`} id="analyze-status">
            {analyzeBlocked && !readOnly ? analyzeBlocked : analysisStatusText(aStatus, { showMenus })}
          </p>
          {running && <ProgressBar label={`사진 분석 중 ${aStatus.done}/${aStatus.total}`} />}
          {(anyAnalyzed || running) && (
            <SegmentedControl options={PHOTO_VIEWS} value={view} onChange={setMode} label="사진 보기" />
          )}
        </div>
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
      ) : view === 'groups' ? (
        <div className="photo-groups">
          <p className="muted small">순서·캡션·지우기는 "올린 순서"에서 해요.</p>
          {groups.map((g) => (
            <details key={g.key} className="photo-group" open>
              <summary className="photo-group-head">{g.label} <span className="muted small">{g.items.length}장</span></summary>
              <ul className="photo-grid" aria-label={`${g.label} 사진`}>{g.items.map(groupTile)}</ul>
            </details>
          ))}
          {queue.length > 0 && (
            <ol className="photo-grid" aria-label="올리는 사진">
              {queue.map((item) => (
                <PendingTile key={item.key} item={item} created={created}
                             onRetry={(it) => uploads.retry(queueId, it.key)} onDismiss={(it) => uploads.dismiss(queueId, it.key)} />
              ))}
            </ol>
          )}
        </div>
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
                {vlog && hasNoTime(p) && <p className="photo-no-time">{NO_TIME_TEXT}</p>}
                <AnalysisLine photo={p} />
                {showMenus && <PhotoMenuSelect photo={p} index={i} menus={menus} disabled={readOnly} starting={starting} pending={menuPending[p.photoId]} hintId={menuHintId} onSave={saveMenu} />}
                <CaptionInput photo={p} index={i} disabled={readOnly} onSave={saveCaption} />
                {!readOnly && (
                  <div className="photo-actions">
                    <button type="button" className="btn btn-icon" ref={setButtonRef(`${p.photoId}:-1`)} disabled={fixed || busy || i === 0}
                            aria-label={`${i + 1}번째 사진 앞으로`} onClick={() => move(i, -1)}>←</button>
                    <button type="button" className="btn btn-icon" ref={setButtonRef(`${p.photoId}:1`)} disabled={fixed || busy || i === photos.length - 1}
                            aria-label={`${i + 1}번째 사진 뒤로`} onClick={() => move(i, 1)}>→</button>
                    <button type="button" className="btn btn-icon btn-danger-text" disabled={fixed || busy}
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
      {analyzeAsk && (
        <Modal
          title="사진을 다시 분석할까요?"
          busy={analyzeBusy}
          onClose={() => setAnalyzeAsk(false)}
          actions={(
            <>
              <button type="button" className="btn btn-secondary" onClick={() => setAnalyzeAsk(false)}>취소</button>
              <button type="button" className="btn btn-primary" onClick={analyze}>다시 분석</button>
            </>
          )}
        >
          <p>지금 분석을 지우고 사진 {photos.length}장을 모두 다시 읽어요. 사람이 고친 종류{showMenus ? '·메뉴' : ''}는 그대로예요. 오늘 Claude 호출을 {analyzeCalls(photos.length)}번 써요.</p>
        </Modal>
      )}
      {deleting && (
        <Modal
          title="사진 지우기"
          busy={deleteBusy}
          onClose={() => setDeleting(null)}
          actions={(
            <>
              <button type="button" className="btn btn-secondary" disabled={deleteBusy} onClick={() => setDeleting(null)}>취소</button>
              <button type="button" className="btn btn-danger" disabled={deleteBusy} aria-disabled={fixed || undefined} aria-describedby={fixed ? 'photo-delete-lock' : undefined} onClick={confirmDelete}>{deleteBusy ? '지우는 중…' : '지우기'}</button>
            </>
          )}
        >
          <p>{deleting.index + 1}번째 사진({deleting.photo.fileName})을 지울까요? 뒤 사진이 한 칸씩 당겨지고, 초안의 사진 블록 이름도 바뀌어요.</p>
          {fixed && !deleteBusy && <p className="lock-reason" id="photo-delete-lock">{lockReason}</p>}
        </Modal>
      )}
    </section>
  );
}
