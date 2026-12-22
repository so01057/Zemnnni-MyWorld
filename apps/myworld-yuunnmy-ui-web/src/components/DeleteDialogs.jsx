/**
 * @파일명 : DeleteDialogs
 * @설명 : 리뷰 지우기·초안 버전 지우기 확인 창(T-40cz, 서버 T-40cy). 서버에는 실수 삭제를 막는 장치가 없어
 *        지우는 요청은 이 창의 "지우기" 버튼에서만 보낸다. 창 규칙(포커스, Escape, 처리 중 닫지 않기)은 Modal(ui-common Dialog)을 따른다.
 *        처리 중 버튼은 disabled 대신 aria-disabled로 막아 포커스가 빠지지 않게 한다(확정 창과 같다).
 *        리뷰 창은 가게 이름·만든 날짜·사진 수·초안 수를 보이고, 초안 수를 모르면(목록) 창을 열 때 초안 목록을 한 번 읽어 센다.
 *        사진 수도 창을 열 때 그 리뷰를 다시 읽어 맞춘다(올리기 직후 목록의 수가 늦기 때문). 읽기 전에는 목록의 수를 보인다.
 */
import { useEffect, useState } from 'react';
import { errorText } from '../lib/messages.js';
import { DRAFT_IRREVERSIBLE, reviewDeleteView } from '../lib/reviewDelete.js';
import { Modal } from './Modal.jsx';
import { Notice } from './Notice.jsx';

function Actions({ busy, label, busyLabel, onCancel, onConfirm }) {
  return (
    <>
      <button type="button" className="btn btn-secondary" aria-disabled={busy || undefined}
              onClick={() => { if (!busy) onCancel(); }}>취소</button>
      <button type="button" className="btn btn-danger" aria-disabled={busy || undefined}
              onClick={() => { if (!busy) onConfirm(); }}>{busy ? busyLabel : label}</button>
    </>
  );
}

/* 리뷰 지우기. draftCount를 모르면(undefined) 초안 목록을 읽어 센다. 지우면 onDeleted(서버 응답) */
export function ReviewDeleteDialog({ reviews, review, draftCount, onClose, onDeleted }) {
  const [count, setCount] = useState(draftCount);
  const [photos, setPhotos] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(null);
  useEffect(() => {
    let active = true;
    Promise.resolve(reviews.get?.(review.reviewId))
      .then((r) => { if (active && Number.isInteger(r?.photoCount)) setPhotos(r.photoCount); })
      .catch(() => {});
    return () => { active = false; };
  }, [reviews, review.reviewId]);
  useEffect(() => {
    if (draftCount !== undefined) return undefined;
    let active = true;
    reviews.drafts(review.reviewId)
      .then((d) => { if (active) setCount(Array.isArray(d) ? d.length : null); })
      .catch(() => { if (active) setCount(null); });
    return () => { active = false; };
  }, [reviews, review.reviewId, draftCount]);
  const view = reviewDeleteView(review, count === undefined ? undefined : count, photos);
  const remove = async () => {
    setBusy(true);
    setError(null);
    try {
      const result = await reviews.deleteReview(review.reviewId);
      onDeleted(result ?? {});
    } catch (e) {
      setError(e);
      setBusy(false);
    }
  };
  return (
    <Modal title={view.title} busy={busy} onClose={onClose}
           actions={<Actions busy={busy} label="리뷰 지우기" busyLabel="지우는 중…" onCancel={onClose} onConfirm={remove} />}>
      <dl className="delete-facts">
        {view.facts.map((f) => <div key={f.label}><dt>{f.label}</dt><dd>{f.value}</dd></div>)}
      </dl>
      {count === null && <p className="muted small">초안 수를 읽지 못했어요. 지우면 초안도 모두 지워져요.</p>}
      <p className="inline-warning"><span aria-hidden="true">! </span><b>{view.irreversible}</b></p>
      {view.naverKept && <p>{view.naverKept}</p>}
      {error && <Notice>{errorText(error, 'delete')}</Notice>}
    </Modal>
  );
}

/* 초안 버전 하나 지우기. 지우면 onDeleted(지운 뒤의 리뷰) */
export function DraftDeleteDialog({ reviews, reviewId, version, title, onClose, onDeleted }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(null);
  const remove = async () => {
    setBusy(true);
    setError(null);
    try {
      const review = await reviews.deleteDraft(reviewId, version);
      onDeleted(review ?? null);
    } catch (e) {
      setError(e);
      setBusy(false);
    }
  };
  const name = String(title ?? '').trim();
  return (
    <Modal title={`${version}번째 초안을 지울까요?`} busy={busy} onClose={onClose}
           actions={<Actions busy={busy} label="이 초안 지우기" busyLabel="지우는 중…" onCancel={onClose} onConfirm={remove} />}>
      {name && <p className="delete-draft-title">{name}</p>}
      <p className="inline-warning"><span aria-hidden="true">! </span><b>{DRAFT_IRREVERSIBLE}</b></p>
      {error && <Notice>{errorText(error, 'delete')}</Notice>}
    </Modal>
  );
}
