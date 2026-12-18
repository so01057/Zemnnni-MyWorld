/**
 * @파일명 : PhotoManager
 * @설명 : 리뷰 사진. 여러 장 고르기(휴대폰 사진첩), 한 장씩 차례로 올리며 진행 표시, 오류 코드별 안내,
 *        서버 순서(sort_order) 그대로 작은 미리보기(서버 썸네일 ?size=thumb, 못 받으면 자리 표시), 위·아래 버튼으로 순서 바꾸기(PATCH photos/order에 전체 id),
 *        캡션(blur에 저장), 확인 후 지우기. 초안을 만드는 중에는 올리기·순서·지우기를 막고 이유를 보인다.
 */
import { useEffect, useRef, useState } from 'react';
import { AuthorizedImage, ProgressBar } from '@myworld/ui-common';
import { absolute } from '../api.js';
import { errorText } from '../lib/messages.js';
import { LIMITS, PHOTO_ACCEPT, PHOTO_MAX_COUNT, focusDirAfterMove, movedPhotoIds, photoUrl, precheckPhoto } from '../lib/review.js';
import { Modal } from './Modal.jsx';
import { Notice } from './Notice.jsx';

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

export function PhotoManager({ reviews, accessToken, review, setReview, reload, readOnly }) {
  const photos = review.photos ?? [];
  const drafting = review.draftingYn === 'Y';
  const locked = readOnly || drafting;
  const [upload, setUpload] = useState(null); /* { total, done, running, failures: [{ name, message }] } */
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(null);
  const [status, setStatus] = useState('');
  const [deleting, setDeleting] = useState(null); /* { photo, index } */
  const [deleteBusy, setDeleteBusy] = useState(false);
  const fileRef = useRef(null);
  const pickRef = useRef(null);
  const buttonRefs = useRef(new Map());
  const focusAfter = useRef(null);

  /* 순서를 바꾼 뒤 같은 사진의 같은 버튼(끝에 닿아 막히면 반대 버튼)에 포커스를 둔다. 올리는 중에는 버튼이 막혀 있으니 끝난 뒤에 */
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

  const setButtonRef = (key) => (el) => { if (el) buttonRefs.current.set(key, el); else buttonRefs.current.delete(key); };

  const uploadFiles = async (list) => {
    const files = [...(list ?? [])];
    if (files.length === 0 || busy) return;
    setError(null);
    setStatus('');
    setBusy(true);
    const failures = [];
    let uploaded = 0;
    setUpload({ total: files.length, done: 0, running: true, failures: [] });
    for (const [i, file] of files.entries()) {
      const code = precheckPhoto(file);
      if (code) {
        failures.push({ name: file.name, message: errorText({ code }, 'photo') });
      } else {
        try {
          await reviews.uploadPhoto(review.reviewId, file);
          uploaded += 1;
        } catch (e) {
          failures.push({ name: file.name, message: errorText(e, 'photo') });
          /* 개수 초과·생성 중이면 남은 장도 같은 이유로 거절되므로 멈춘다 */
          if (e?.code === 'REVIEW015' || e?.code === 'REVIEW017' || e?.code === 'REVIEW012') {
            setUpload({ total: files.length, done: i + 1, running: false, failures: [...failures], stopped: files.length - i - 1 });
            break;
          }
        }
      }
      setUpload((u) => (u?.stopped ? u : { total: files.length, done: i + 1, running: i + 1 < files.length, failures: [...failures] }));
    }
    setBusy(false);
    if (fileRef.current) fileRef.current.value = '';
    if (uploaded > 0) await reload();
    setStatus(uploaded > 0 ? `사진 ${uploaded}장을 올렸어요.` : '');
    if (!document.activeElement || document.activeElement === document.body) pickRef.current?.focus();
  };

  const move = async (index, dir) => {
    const ids = movedPhotoIds(photos, index, dir);
    if (!ids || busy) return;
    setError(null);
    setBusy(true);
    try {
      const next = await reviews.reorderPhotos(review.reviewId, ids);
      focusAfter.current = { photoId: photos[index].photoId, dir: focusDirAfterMove(photos.length, index, dir) };
      if (Array.isArray(next)) setReview({ photos: next });
      else await reload();
      setStatus(`${index + 1}번째 사진을 ${index + dir + 1}번째로 옮겼어요.`);
    } catch (e) {
      setError(errorText(e, 'photo'));
    } finally {
      setBusy(false);
    }
  };

  const saveCaption = async (photo, caption) => {
    setError(null);
    try {
      const next = await reviews.updateCaption(review.reviewId, photo.photoId, caption);
      setReview({ photos: photos.map((p) => (p.photoId === photo.photoId ? { ...p, ...(next ?? { caption }) } : p)) });
      setStatus('캡션을 저장했어요.');
    } catch (e) {
      setError(errorText(e, 'photo'));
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

  const full = photos.length >= PHOTO_MAX_COUNT;
  const lockReason = drafting ? '초안을 만드는 중이라 사진을 올리거나 순서를 바꾸거나 지울 수 없어요. 캡션은 고칠 수 있어요.' : '';

  return (
    <section className="card" aria-labelledby="photos-title" aria-busy={busy}>
      {upload?.running && <ProgressBar label={`사진 올리는 중 ${upload.done}/${upload.total}`} />}
      <div className="section-head">
        <h2 className="section-title" id="photos-title">사진 <span className="muted">{photos.length}/{PHOTO_MAX_COUNT}</span></h2>
        {!readOnly && (
          <>
            <input ref={fileRef} type="file" accept={PHOTO_ACCEPT} multiple hidden onChange={(e) => uploadFiles(e.target.files)} />
            <button type="button" ref={pickRef} className="btn btn-primary" disabled={locked || busy || full}
                    aria-describedby={drafting ? 'photo-lock' : undefined} onClick={() => fileRef.current?.click()}>
              사진 고르기
            </button>
          </>
        )}
      </div>
      {!readOnly && <p className="muted small">JPEG·PNG·WebP·HEIC, 한 장 20MB, 리뷰 하나에 {PHOTO_MAX_COUNT}장까지. 여러 장을 한 번에 고를 수 있어요.</p>}
      {lockReason && <p className="lock-reason" id="photo-lock">{lockReason}</p>}
      {upload && (
        <div className="upload-status">
          <p role="status">{upload.running ? `사진 올리는 중 ${upload.done}/${upload.total}` : `${upload.total}장 중 ${upload.total - upload.failures.length - (upload.stopped ?? 0)}장 올림`}</p>
          {upload.failures.length > 0 && (
            <Notice>
              <ul className="failure-list">
                {upload.failures.map((f, i) => <li key={`${f.name}-${i}`}><b>{f.name}</b>: {f.message}</li>)}
              </ul>
              {upload.stopped ? <p>남은 {upload.stopped}장은 올리지 않았어요.</p> : null}
            </Notice>
          )}
        </div>
      )}
      {error && <Notice>{error}</Notice>}
      <p className="visually-hidden" role="status">{status}</p>
      {photos.length === 0 ? (
        <p className="muted">아직 사진이 없어요.</p>
      ) : (
        <ol className="photo-list">
          {photos.map((p, i) => (
            <li key={p.photoId} className="photo-item">
              <AuthorizedImage url={photoUrl(absolute(p.url), 'thumb')} accessToken={accessToken} alt={p.caption || `${i + 1}번째 사진`} className="photo-thumb" />
              <div className="photo-info">
                <span className="photo-name">{p.fileName}</span>
                <CaptionInput photo={p} index={i} disabled={readOnly} onSave={saveCaption} />
              </div>
              {!readOnly && (
                <div className="photo-actions">
                  <button type="button" className="btn btn-icon" ref={setButtonRef(`${p.photoId}:-1`)} disabled={locked || busy || i === 0}
                          aria-label={`${i + 1}번째 사진 위로`} onClick={() => move(i, -1)}>↑</button>
                  <button type="button" className="btn btn-icon" ref={setButtonRef(`${p.photoId}:1`)} disabled={locked || busy || i === photos.length - 1}
                          aria-label={`${i + 1}번째 사진 아래로`} onClick={() => move(i, 1)}>↓</button>
                  <button type="button" className="btn btn-icon btn-danger-text" disabled={locked || busy}
                          aria-label={`${i + 1}번째 사진 지우기`} onClick={() => setDeleting({ photo: p, index: i })}>✕</button>
                </div>
              )}
            </li>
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
