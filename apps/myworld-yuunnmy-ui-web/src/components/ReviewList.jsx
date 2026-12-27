/**
 * @파일명 : ReviewList
 * @설명 : 화면 1 내 리뷰 목록. 서버가 정한 순서(최신 순) 그대로 가게 이름, 상태, 사진 수, 마지막 초안 버전,
 *        초안 상태 배지(만드는 중 / 초안 완료 · 시각 / 실패, lib/draftStatus.js), 처음 볼 때까지 "새" 표시,
 *        생성 실패(draftError) 앰버 안내를 보인다. 만드는 중인 리뷰가 있으면 LIST_POLL_MS마다 조용히 다시 읽고,
 *        끝난 가게는 숨은 알림 칸으로 읽어 준다. 숨은 탭에서는 다시 읽지 않고, 다시 보이면 바로 한 번 읽고 이어 간다.
 *        줄마다 만든 날짜·시각과 컨셉 이름, 같은 가게 이름이 둘 이상이면 만든 순서로 "n번째 리뷰"(T-40cz, lib/reviewDelete.js).
 *        줄마다 "지우기"(확인 창 DeleteDialogs). 초안을 만드는 중이거나 그 리뷰의 사진을 아직 올리는 중이면(uploadStore는
 *        리뷰 화면을 떠나도 보낸 한 장은 끝까지 올린다) 막고 짧은 이유를 보이며, 올리기 줄이 바뀌면 다시 그린다. 지우면 그 줄을 빼고 알림을 보이며 포커스를 제목으로 옮긴다.
 *        리뷰 화면에서 지우고 넘어왔으면 그 알림(lib/flash.js)을 한 번 보인다.
 */
import { useCallback, useEffect, useMemo, useReducer, useRef, useState } from 'react';
import { ProgressBar, userStorageKey } from '@myworld/ui-common';
import { LIST_POLL_MS, SEEN_KEY, anyDrafting, draftBadge, finishedNow, isNewDraft, loadSeen, saveSeen, seedSeen } from '../lib/draftStatus.js';
import { errorText, statusLabel } from '../lib/messages.js';
import { reviewPath } from '../lib/review.js';
import { createdLine, isUploading, ordinalLabel, reviewDeleteBlock, reviewDeletedNotice, storeOrdinals } from '../lib/reviewDelete.js';
import { uploads } from '../lib/uploadStore.js';
import { clearFlash, peekFlash } from '../lib/flash.js';
import { isVlog } from '../lib/vlog.js';
import { Link } from '../router.jsx';
import { ReviewDeleteDialog } from './DeleteDialogs.jsx';
import { Notice } from './Notice.jsx';
import { usePageVisible } from './usePageVisible.js';

export function ReviewList({ reviews, accessToken }) {
  const seenKey = userStorageKey(SEEN_KEY, accessToken);
  const [state, setState] = useState({ items: null, error: null, loading: true });
  const [seen, setSeen] = useState(null);
  const [announce, setAnnounce] = useState('');
  const last = useRef(null);
  const [deleting, setDeleting] = useState(null); /* 지울지 묻는 리뷰 */
  const [done, setDone] = useState(() => peekFlash()); /* { text, warning } 지운 뒤 알림 */
  const titleRef = useRef(null);
  const focusTitle = useRef(false); /* 지운 뒤 창이 닫히면 제목으로 포커스 */
  const [, redraw] = useReducer((n) => n + 1, 0);
  useEffect(() => uploads.subscribe(redraw), []);

  const apply = useCallback((items) => {
    const done = finishedNow(last.current, items);
    if (done.length > 0) setAnnounce(`초안 완료: ${done.join(', ')}`);
    last.current = items;
    const before = loadSeen(seenKey);
    const next = seedSeen(before, items);
    if (next !== before) saveSeen(next, seenKey);
    setSeen(next);
    setState({ items, error: null, loading: false });
  }, [seenKey]);

  const load = useCallback(async () => {
    setState((s) => ({ ...s, loading: true, error: null }));
    try {
      apply((await reviews.list()) ?? []);
    } catch (e) {
      setState((s) => ({ ...s, error: e, loading: false }));
    }
  }, [reviews, apply]);

  useEffect(() => { load(); }, [load]);

  /* 만드는 중인 리뷰가 있을 때만 몇십 초마다 조용히 다시 읽는다(막대·오류 없이). 화면을 떠나면 멈춘다 */
  const polling = anyDrafting(state.items);
  const quick = useRef(false); /* 다시 보였으면 기다리지 않고 바로 한 번 읽는다 */
  const visible = usePageVisible(() => { quick.current = true; });
  useEffect(() => {
    if (!polling || !visible) return undefined;
    const delay = quick.current ? 0 : LIST_POLL_MS;
    quick.current = false;
    let active = true;
    const timer = setTimeout(async () => {
      try {
        const items = (await reviews.list()) ?? [];
        if (active) apply(items);
      } catch {
        if (active) setState((s) => ({ ...s }));
      }
    }, delay);
    return () => { active = false; clearTimeout(timer); };
  }, [polling, state, reviews, apply, visible]);

  const { items, error, loading } = state;
  const ordinals = useMemo(() => storeOrdinals(items), [items]);

  const onDeleted = (review, result) => {
    setDeleting(null);
    uploads.clear(review.reviewId); /* 멈춰 있던 기다림·실패 장을 버린다 */
    last.current = (last.current ?? []).filter((r) => r.reviewId !== review.reviewId);
    setState((s) => ({ ...s, items: (s.items ?? []).filter((r) => r.reviewId !== review.reviewId) }));
    const notice = reviewDeletedNotice(review.storeName, result);
    setDone(notice);
    setAnnounce(notice.text);
    focusTitle.current = true;
  };

  /* 창이 닫히며 포커스를 지운 줄(없어진 버튼)로 돌리려 하므로, 닫힌 뒤 제목으로 옮긴다 */
  useEffect(() => {
    if (deleting || !focusTitle.current) return;
    focusTitle.current = false;
    titleRef.current?.focus();
  }, [deleting]);

  /* 리뷰 화면에서 지우고 넘어왔으면 알림을 읽히고 제목으로 */
  useEffect(() => {
    clearFlash();
    if (!done) return;
    setAnnounce(done.text);
    titleRef.current?.focus();
  }, []);

  return (
    <section className="card list-card" aria-busy={loading}>
      {loading && <ProgressBar label="리뷰 목록 불러오는 중" />}
      <div className="page-head">
        <h1 className="page-title" ref={titleRef} tabIndex={-1}>내 리뷰</h1>
        <Link to="/reviews/new" className="btn btn-primary">새 리뷰</Link>
      </div>
      <p className="visually-hidden" role="status">{announce}</p>
      {done && <Notice tone="info" quiet>{done.text}</Notice>}
      {done?.warning && <Notice>{done.warning}</Notice>}
      {error && (
        <Notice action={<button type="button" className="btn btn-secondary" onClick={load}>다시 시도</button>}>
          리뷰 목록을 불러오지 못했어요. {errorText(error)}
        </Notice>
      )}
      {items && items.length === 0 && !error && (
        <div className="empty">
          <p>아직 리뷰가 없어요.</p>
          <p className="muted">"새 리뷰"를 눌러 가게 이름과 포인트를 적고 사진을 올려 보세요.</p>
        </div>
      )}
      {items && items.length > 0 && (
        <ul className="review-list">
          {items.map((r) => {
            const badge = draftBadge(r);
            const fresh = seen && isNewDraft(seen, r);
            const nth = ordinalLabel(ordinals, r.reviewId);
            const made = createdLine(r);
            const blocked = reviewDeleteBlock(r, { uploading: isUploading(uploads.get(r.reviewId)), short: true });
            const reasonId = `delete-reason-${r.reviewId}`;
            return (
              <li key={r.reviewId} className="review-item">
                <Link to={reviewPath(r.reviewId)} className="review-link">
                  <span className="review-name">
                    {r.storeName}
                    {isVlog(r) && <span className="chip chip-vlog">vlog</span>}
                    {nth && <span className="review-nth"> · {nth}</span>}
                    {fresh && <span className="chip chip-new">새<span className="visually-hidden"> 초안</span></span>}
                  </span>
                  <span className="review-meta">
                    <span className={`chip chip-${String(r.status).toLowerCase()}`}>{statusLabel(r.status)}</span>
                    {badge && <span className={`chip chip-draft-${badge.kind}`}>{badge.label}</span>}
                    <span>사진 {r.photoCount}장</span>
                    {r.latestDraftVersion ? <span>초안 {r.latestDraftVersion}번째</span> : <span>초안 없음</span>}
                  </span>
                  {made && <span className="review-made">{made}</span>}
                </Link>
                <div className="review-actions">
                  <button type="button" className="btn btn-text btn-danger-text"
                          aria-label={`${r.storeName}${nth ? ` ${nth}` : ''} 지우기`}
                          aria-disabled={blocked ? true : undefined} aria-describedby={blocked ? reasonId : undefined}
                          onClick={() => { if (!blocked) setDeleting(r); }}>지우기</button>
                  {blocked && <span className="lock-reason small" id={reasonId}>{blocked}</span>}
                </div>
                {r.draftError && r.draftingYn !== 'Y' && (
                  <p className="inline-warning"><span aria-hidden="true">! </span>초안 만들기 실패: {r.draftError}</p>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {deleting && (
        <ReviewDeleteDialog reviews={reviews} review={deleting} onClose={() => setDeleting(null)}
                            onDeleted={(result) => onDeleted(deleting, result)} />
      )}
      {polling && <p className="muted small list-poll-note">만드는 중인 초안이 있어 {LIST_POLL_MS / 1000}초마다 새로 고쳐요.</p>}
    </section>
  );
}
