/**
 * @파일명 : PostListPage
 * @설명 : 글 목록. 위쪽 카테고리 탭, 옆쪽 태그와 시리즈, 카드형 목록과 "더 보기".
 *        필터는 주소 쿼리(?category=&tag=&series=)에 두어 그대로 공유할 수 있다.
 */
import { useEffect, useReducer, useState } from 'react';
import { ScrollFade } from '@myworld/ui-common';
import { blogApi } from '../api.js';
import { Link, listPath } from '../router.jsx';
import { initialListState, LIST_ERROR_NOTICE, listReducer } from '../state/loadState.js';
import { PostCard } from './PostCard.jsx';
import { StateNotice } from './StateNotice.jsx';

export function PostListPage({ query }) {
  const filters = { category: query.get('category') || '', tag: query.get('tag') || '', series: query.get('series') || '' };
  const filterKey = `${filters.category}|${filters.tag}|${filters.series}`;

  const [groups, setGroups] = useState({ categories: [], tags: [], series: [] });
  const [list, dispatch] = useReducer(listReducer, initialListState);
  const { items, page, loading, failed } = list;

  useEffect(() => {
    Promise.all([blogApi.categories(), blogApi.tags(), blogApi.series()])
      .then(([categories, tags, series]) => setGroups({ categories, tags, series }))
      .catch(() => setGroups({ categories: [], tags: [], series: [] }));
  }, []);

  useEffect(() => {
    let cancelled = false;
    dispatch({ type: 'request' });
    blogApi.posts({ ...filters, page: 0 })
      .then((res) => { if (!cancelled) dispatch({ type: 'loaded', page: res }); })
      .catch(() => { if (!cancelled) dispatch({ type: 'failed' }); });
    return () => { cancelled = true; };
    // 필터가 바뀌거나 다시 시도할 때만 처음부터 다시 부른다
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [filterKey, list.attempt]);

  useEffect(() => { document.title = 'myworld Blog — 개발 블로그'; }, []);

  const loadMore = () => {
    dispatch({ type: 'request' });
    blogApi.posts({ ...filters, page: page.page + 1 })
      .then((res) => dispatch({ type: 'loaded', page: res, append: true }))
      .catch(() => dispatch({ type: 'failed' }));
  };

  const activeSeries = groups.series.find((s) => s.code === filters.series);

  return (
    <div className="list-layout">
      <section className="list-main">
        <ScrollFade as="nav" className="category-tabs" aria-label="카테고리">
          <Link to={listPath({ tag: filters.tag })} className={!filters.category ? 'active' : ''}>전체</Link>
          {groups.categories.map((c) => (
            <Link key={c.code} to={listPath({ category: c.code, tag: filters.tag })}
                  className={filters.category === c.code ? 'active' : ''}>
              {c.name} <span className="count">{c.postCount}</span>
            </Link>
          ))}
        </ScrollFade>

        {(filters.tag || activeSeries) && (
          <p className="filter-note">
            {filters.tag && <>태그 <strong>#{filters.tag}</strong></>}
            {activeSeries && <>시리즈 <strong>{activeSeries.name}</strong> · {activeSeries.description}</>}
            <Link to={listPath({ category: filters.category })} className="filter-clear">필터 지우기</Link>
          </p>
        )}

        {failed && (
          <StateNotice body={LIST_ERROR_NOTICE.body} alert>
            <button type="button" className="button-primary" onClick={() => dispatch({ type: 'retry' })}>{LIST_ERROR_NOTICE.action}</button>
          </StateNotice>
        )}
        {!failed && !loading && items.length === 0 && <p className="state-empty">아직 글이 없습니다.</p>}

        <ul className="post-list">
          {items.map((p) => <li key={p.slug}><PostCard post={p} /></li>)}
        </ul>

        {loading && <p className="state-loading">불러오는 중…</p>}
        {!loading && !failed && page?.hasNext && (
          <button type="button" className="more-button" onClick={loadMore}>더 보기</button>
        )}
      </section>

      <aside className="list-side">
        {groups.series.length > 0 && (
          <div className="side-box">
            <h2>시리즈</h2>
            <ul className="series-list">
              {groups.series.map((s) => (
                <li key={s.code}>
                  <Link to={listPath({ series: s.code })} className={filters.series === s.code ? 'active' : ''}>
                    {s.name} <span className="count">{s.postCount}</span>
                  </Link>
                </li>
              ))}
            </ul>
          </div>
        )}
        {groups.tags.length > 0 && (
          <div className="side-box">
            <h2>태그</h2>
            <div className="tag-cloud">
              {groups.tags.slice(0, 30).map((t) => (
                <Link key={t.code} to={listPath({ category: filters.category, tag: t.code })}
                      className={`tag${filters.tag === t.code ? ' active' : ''}`}>
                  #{t.name}
                </Link>
              ))}
            </div>
          </div>
        )}
      </aside>
    </div>
  );
}
