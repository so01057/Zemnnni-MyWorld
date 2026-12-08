/**
 * @파일명 : PostPage
 * @설명 : 글 화면. 위에서부터 메타 정보, 요약 박스, 원문(md) 버튼, 본문, 시리즈 이전·다음, 같은 태그 글, 댓글.
 *        넓은 화면에서는 오른쪽에 목차가 따라온다.
 */
import { lazy, Suspense, useEffect, useState } from 'react';
import { errorMessage } from '@myworld/ui-common';
import { absolute, blogApi, downloadMarkdown } from '../api.js';
import { Link, listPath } from '../router.jsx';
import { Comments } from './Comments.jsx';
import { PostCard } from './PostCard.jsx';
import { Toc } from './Toc.jsx';

/* 본문 렌더러(마크다운, 코드 강조)는 무거워서 글을 열 때만 불러온다. 목록 화면은 가볍게 */
const Markdown = lazy(() => import('../markdown/Markdown.jsx').then((m) => ({ default: m.Markdown })));

const REPO_URL = import.meta.env.VITE_REPO_URL || '';

export function PostPage({ slug, dark }) {
  const [post, setPost] = useState(null);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  useEffect(() => {
    let cancelled = false;
    setPost(null);
    setError('');
    blogApi.post(slug)
      .then((p) => { if (!cancelled) { setPost(p); document.title = `${p.title} — myworld Blog`; } })
      .catch((err) => {
        if (cancelled) return;
        setError(err?.status === 404 ? '글을 찾을 수 없습니다. 주소를 확인해 주세요.' : errorMessage(err, '글을 불러오지 못했습니다.'));
      });
    return () => { cancelled = true; };
  }, [slug]);

  if (error) {
    return (
      <div className="state-page">
        <p className="state-error" role="alert">{error}</p>
        <Link to="/" className="back-link">← 목록으로</Link>
      </div>
    );
  }
  if (!post) return <div className="state-page"><p className="state-loading">불러오는 중…</p></div>;

  const download = () => {
    setNotice('');
    downloadMarkdown(post.markdownUrl, post.slug).catch((err) => setNotice(errorMessage(err, '내려받지 못했습니다.')));
  };

  return (
    <div className="post-layout">
      <article className="post">
        <header className="post-head">
          <div className="post-head-meta">
            <Link to={listPath({ category: post.categoryCode })} className="category-badge">{post.categoryName}</Link>
            {post.seriesTitle && (
              <Link to={listPath({ series: post.seriesCode })} className="series-chip">{post.seriesTitle} {post.seriesOrder}편</Link>
            )}
          </div>
          <h1>{post.title}</h1>
          <p className="post-head-sub">
            <span>{post.publishDateText}</span>
            <span aria-hidden="true">·</span>
            <span>{post.readingMinutes}분 읽기</span>
            {post.prNumber > 0 && REPO_URL && (
              <a className="pr-badge" href={`${REPO_URL}/pull/${post.prNumber}`} target="_blank" rel="noreferrer noopener">
                PR #{post.prNumber}
              </a>
            )}
          </p>
          {post.tags.length > 0 && (
            <p className="post-head-tags">
              {post.tags.map((t) => <Link key={t} to={listPath({ tag: t })} className="tag">#{t}</Link>)}
            </p>
          )}
        </header>

        {post.summary && <p className="summary-box">{post.summary}</p>}

        <div className="source-actions">
          <a href={absolute(post.markdownUrl)} target="_blank" rel="noreferrer noopener">Markdown으로 보기</a>
          <button type="button" onClick={download}>.md 내려받기</button>
          {notice && <span className="state-error" role="alert">{notice}</span>}
        </div>

        <Suspense fallback={<p className="state-loading">본문을 그리는 중…</p>}>
          <Markdown source={post.body} assetBase={absolute(post.assetBase)} dark={dark} />
        </Suspense>

        {(post.prevInSeries || post.nextInSeries) && (
          <nav className="series-nav" aria-label="시리즈 이전·다음 글">
            {post.prevInSeries ? (
              <Link to={`/posts/${post.prevInSeries.slug}`} className="series-nav-prev">
                <span>← 이전 글</span><strong>{post.prevInSeries.title}</strong>
              </Link>
            ) : <span />}
            {post.nextInSeries && (
              <Link to={`/posts/${post.nextInSeries.slug}`} className="series-nav-next">
                <span>다음 글 →</span><strong>{post.nextInSeries.title}</strong>
              </Link>
            )}
          </nav>
        )}

        {post.related.length > 0 && (
          <section className="related">
            <h2>같은 태그 글</h2>
            <div className="related-grid">
              {post.related.map((p) => <PostCard key={p.slug} post={p} compact />)}
            </div>
          </section>
        )}

        <Comments slug={post.slug} />

        <Link to="/" className="back-link">← 목록으로</Link>
      </article>

      <aside className="post-side">
        <Toc items={post.toc} />
      </aside>
    </div>
  );
}
