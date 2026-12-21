/**
 * @파일명 : ReviewList
 * @설명 : 화면 1 내 리뷰 목록. 서버가 정한 순서(최신 순) 그대로 가게 이름, 상태, 사진 수, 마지막 초안 버전,
 *        초안 상태 배지(만드는 중 / 초안 완료 · 시각 / 실패, lib/draftStatus.js), 처음 볼 때까지 "새" 표시,
 *        생성 실패(draftError) 앰버 안내를 보인다. 만드는 중인 리뷰가 있으면 LIST_POLL_MS마다 조용히 다시 읽고,
 *        끝난 가게는 숨은 알림 칸으로 읽어 준다. 숨은 탭에서는 다시 읽지 않고, 다시 보이면 바로 한 번 읽고 이어 간다.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { LIST_POLL_MS, anyDrafting, draftBadge, finishedNow, isNewDraft, loadSeen, recordDone, saveSeen, seedSeen } from '../lib/draftStatus.js';
import { errorText, statusLabel } from '../lib/messages.js';
import { reviewPath } from '../lib/review.js';
import { Link } from '../router.jsx';
import { Notice } from './Notice.jsx';
import { usePageVisible } from './usePageVisible.js';

export function ReviewList({ reviews }) {
  const [state, setState] = useState({ items: null, error: null, loading: true });
  const [seen, setSeen] = useState(null);
  const [announce, setAnnounce] = useState('');
  const last = useRef(null);

  const apply = useCallback((items) => {
    const done = finishedNow(last.current, items);
    if (done.length > 0) setAnnounce(`초안 완료: ${done.join(', ')}`);
    last.current = items;
    const before = loadSeen();
    const next = recordDone(seedSeen(before, items), items);
    if (next !== before) saveSeen(next);
    setSeen(next);
    setState({ items, error: null, loading: false });
  }, []);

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
  return (
    <section className="card list-card" aria-busy={loading}>
      {loading && <ProgressBar label="리뷰 목록 불러오는 중" />}
      <div className="page-head">
        <h1 className="page-title">내 리뷰</h1>
        <Link to="/reviews/new" className="btn btn-primary">새 리뷰</Link>
      </div>
      <p className="visually-hidden" role="status">{announce}</p>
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
            const badge = draftBadge(r, seen);
            const fresh = seen && isNewDraft(seen, r);
            return (
              <li key={r.reviewId} className="review-item">
                <Link to={reviewPath(r.reviewId)} className="review-link">
                  <span className="review-name">
                    {r.storeName}
                    {fresh && <span className="chip chip-new">새<span className="visually-hidden"> 초안</span></span>}
                  </span>
                  <span className="review-meta">
                    <span className={`chip chip-${String(r.status).toLowerCase()}`}>{statusLabel(r.status)}</span>
                    {badge && <span className={`chip chip-draft-${badge.kind}`}>{badge.label}</span>}
                    <span>사진 {r.photoCount}장</span>
                    {r.latestDraftVersion ? <span>초안 {r.latestDraftVersion}번째</span> : <span>초안 없음</span>}
                  </span>
                </Link>
                {r.draftError && r.draftingYn !== 'Y' && (
                  <p className="inline-warning"><span aria-hidden="true">! </span>초안 만들기 실패: {r.draftError}</p>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {polling && <p className="muted small list-poll-note">만드는 중인 초안이 있어 {LIST_POLL_MS / 1000}초마다 새로 고쳐요.</p>}
    </section>
  );
}
