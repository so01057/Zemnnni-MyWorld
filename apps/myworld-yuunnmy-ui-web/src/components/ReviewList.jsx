/**
 * @파일명 : ReviewList
 * @설명 : 화면 1 내 리뷰 목록. 서버가 정한 순서(최신 순) 그대로 가게 이름, 상태, 사진 수, 마지막 초안 버전,
 *        생성 중 표시, 생성 실패(draftError) 앰버 안내를 보인다.
 */
import { useCallback, useEffect, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { errorText, statusLabel } from '../lib/messages.js';
import { reviewPath } from '../lib/review.js';
import { Link } from '../router.jsx';
import { Notice } from './Notice.jsx';

export function ReviewList({ reviews }) {
  const [state, setState] = useState({ items: null, error: null, loading: true });

  const load = useCallback(async () => {
    setState((s) => ({ ...s, loading: true, error: null }));
    try {
      const items = await reviews.list();
      setState({ items: items ?? [], error: null, loading: false });
    } catch (e) {
      setState((s) => ({ ...s, error: e, loading: false }));
    }
  }, [reviews]);

  useEffect(() => { load(); }, [load]);

  const { items, error, loading } = state;
  return (
    <section className="card list-card" aria-busy={loading}>
      {loading && <ProgressBar label="리뷰 목록 불러오는 중" />}
      <div className="page-head">
        <h1 className="page-title">내 리뷰</h1>
        <Link to="/reviews/new" className="btn btn-primary">새 리뷰</Link>
      </div>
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
          {items.map((r) => (
            <li key={r.reviewId} className="review-item">
              <Link to={reviewPath(r.reviewId)} className="review-link">
                <span className="review-name">{r.storeName}</span>
                <span className="review-meta">
                  <span className={`chip chip-${String(r.status).toLowerCase()}`}>{statusLabel(r.status)}</span>
                  <span>사진 {r.photoCount}장</span>
                  {r.latestDraftVersion ? <span>초안 {r.latestDraftVersion}번째</span> : <span>초안 없음</span>}
                  {r.draftingYn === 'Y' && <span className="chip chip-busy">초안 만드는 중</span>}
                </span>
              </Link>
              {r.draftError && r.draftingYn !== 'Y' && (
                <p className="inline-warning"><span aria-hidden="true">! </span>초안 만들기 실패: {r.draftError}</p>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
