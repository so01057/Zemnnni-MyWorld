/**
 * @파일명 : AdminPostList
 * @설명 : 관리자 글 목록(/manage). 초안, 발행, 숨김 글을 모두 보이고 상태로 거른다. 거르기는 주소(?status=)에 둔다.
 *        상태 이름, 날짜 문구, 공개 주소(publicUrl)는 서버가 준 값을 그대로 쓴다.
 */
import { useEffect, useReducer, useState } from 'react';
import { SegmentedControl } from '@myworld/ui-common';
import { adminListPath, editorPath, publishDateLabel } from '../../admin/postEditor.js';
import { Link, navigate } from '../../router.jsx';
import { initialListState, listReducer } from '../../state/loadState.js';
import { StateNotice } from '../StateNotice.jsx';

/* 480px 이하에서는 상태 필터를 폭에 채워 같은 폭 칸으로 놓는다(portfolio 상태 필터와 같다) */
const NARROW_QUERY = '(max-width: 480px)';
function useNarrowScreen() {
  const [narrow, setNarrow] = useState(() => window.matchMedia?.(NARROW_QUERY).matches ?? false);
  useEffect(() => {
    const mql = window.matchMedia?.(NARROW_QUERY);
    if (!mql) return undefined;
    const onChange = () => setNarrow(mql.matches);
    mql.addEventListener('change', onChange);
    return () => mql.removeEventListener('change', onChange);
  }, []);
  return narrow;
}

export function AdminPostList({ posts, status }) {
  const narrow = useNarrowScreen();
  const [statuses, setStatuses] = useState([]);
  const [list, dispatch] = useReducer(listReducer, initialListState);
  const { items, page, loading, failed } = list;

  useEffect(() => {
    posts.statuses().then(setStatuses).catch(() => setStatuses([]));
  }, [posts]);

  useEffect(() => {
    let cancelled = false;
    dispatch({ type: 'request' });
    posts.list({ status, page: 0 })
      .then((res) => { if (!cancelled) dispatch({ type: 'loaded', page: res }); })
      .catch(() => { if (!cancelled) dispatch({ type: 'failed' }); });
    return () => { cancelled = true; };
  }, [posts, status, list.attempt]);

  useEffect(() => { document.title = '글 관리 — myworld Blog'; }, []);

  const loadMore = () => {
    dispatch({ type: 'request' });
    posts.list({ status, page: page.page + 1 })
      .then((res) => dispatch({ type: 'loaded', page: res, append: true }))
      .catch(() => dispatch({ type: 'failed' }));
  };

  return (
    <section className="admin-list">
      <div className="admin-list-head">
        <h1 className="manage-title">글 관리</h1>
        <Link to="/manage/posts/new" className="button-primary admin-new">새 글 쓰기</Link>
      </div>

      <SegmentedControl
        label="상태"
        className="admin-status-filter"
        options={[{ value: '', label: '전체' }, ...statuses.map((s) => ({ value: s.code, label: s.name }))]}
        value={status ?? ''}
        onChange={(code) => navigate(adminListPath(code))}
        stretch={narrow}
      />

      {failed && items.length === 0 ? (
        <StateNotice body="글 목록을 불러오지 못했어요. 잠시 후 다시 시도해 주세요." alert>
          <button type="button" className="button-primary" onClick={() => dispatch({ type: 'retry' })}>다시 시도</button>
        </StateNotice>
      ) : (
        <>
          {!loading && items.length === 0 && (
            <StateNotice body={status ? '이 상태의 글이 없어요.' : '아직 쓴 글이 없어요. 첫 글을 써 보세요.'} />
          )}
          <ul className="admin-post-list">
            {items.map((p) => (
              <li key={p.postId} className="admin-post">
                <div className="admin-post-main">
                  <div className="post-card-meta">
                    <span className={`status-badge status-${p.status.toLowerCase()}`}>{p.statusName}</span>
                    <span className="category-badge">{p.categoryName}</span>
                    {p.seriesTitle && <span className="series-chip">{p.seriesTitle} {p.seriesOrder}편</span>}
                  </div>
                  <h3><Link to={editorPath(p.postId)}>{p.title}</Link></h3>
                  <p className="admin-post-sub">
                    <span>{publishDateLabel(p)}</span>
                    {p.modifyText && <><span aria-hidden="true">·</span><span>수정 {p.modifyText}</span></>}
                    <span aria-hidden="true">·</span>
                    <span className="admin-post-slug">/{p.slug}</span>
                  </p>
                </div>
                <div className="admin-post-actions">
                  <Link to={editorPath(p.postId)} className="pill-button">고치기</Link>
                  {p.public && p.publicUrl && (
                    <a href={p.publicUrl} className="pill-button" target="_blank" rel="noreferrer noopener">글 보기 ↗</a>
                  )}
                </div>
              </li>
            ))}
          </ul>
          {loading && <p className="state-loading">불러오는 중…</p>}
          {failed && items.length > 0 && <p className="form-notice" role="alert">더 불러오지 못했어요. 다시 눌러 주세요.</p>}
          {!loading && page?.hasNext && <button type="button" className="more-button" onClick={loadMore}>더 보기</button>}
        </>
      )}
    </section>
  );
}
