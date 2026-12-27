/**
 * @파일명 : PostPage
 * @설명 : 글 화면. 위에서부터 메타 정보, 요약 박스, 원문(md) 버튼, 본문, 시리즈 이전·다음, 같은 태그 글, 댓글.
 *        넓은 화면에서는 오른쪽에 목차가 따라온다.
 */
import { lazy, Suspense, useEffect, useState } from 'react';
import { errorMessage } from '@myworld/ui-common';
import { absolute, blogApi, downloadMarkdown } from '../api.js';
import { Link, listPath, navigate } from '../router.jsx';
import { postFailure } from '../state/loadState.js';
import { Comments } from './Comments.jsx';
import { PostCard } from './PostCard.jsx';
import { StateNotice } from './StateNotice.jsx';
import { Toc } from './Toc.jsx';
import { userStorageKey } from '@myworld/ui-common';
import { NAME_KEY, commentNameKey } from '../lib/commentName.js';

/* 본문 렌더러(마크다운, 코드 강조)는 무거워서 글을 열 때만 불러온다. 목록 화면은 가볍게 */
const Markdown = lazy(() => import('../markdown/Markdown.jsx').then((m) => ({ default: m.Markdown })));

const REPO_URL = import.meta.env.VITE_REPO_URL || '';

export function PostPage({ slug, dark, session }) {
  const nameKey = commentNameKey(session, userStorageKey(NAME_KEY, session.accessToken));
  const [post, setPost] = useState(null);
  const [failure, setFailure] = useState(null);
  const [notice, setNotice] = useState('');
  /* 본문을 감싼 요소. Suspense 안에 있어 본문 렌더러까지 그려진 뒤에 채워진다 */
  const [body, setBody] = useState(null);

  /* 제목 주소(#제목)로 바로 연 글: 브라우저가 내려갈 때는 본문이 아직 없으므로, 본문이 들어온 뒤 내려간다 */
  useEffect(() => { if (body) scrollToHeading(body, window.location.hash); }, [body]);

  useEffect(() => {
    let cancelled = false;
    setPost(null);
    setFailure(null);
    blogApi.post(slug)
      .then((p) => { if (!cancelled) { setPost(p); document.title = `${p.title} — myworld Blog`; } })
      .catch((err) => {
        if (cancelled) return;
        setFailure(postFailure(err, (e) => errorMessage(e, '잠시 후 다시 열어 주세요.')));
      });
    return () => { cancelled = true; };
  }, [slug]);

  if (failure) {
    return (
      <div className="state-page">
        <StateNotice title={failure.title} body={failure.body} alert={!failure.notFound}>
          <button type="button" className="button-primary" onClick={() => navigate('/')}>{failure.action}</button>
        </StateNotice>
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
          {notice && <span className="state-error" role="alert"><span className="field-error-icon" aria-hidden="true">!</span>{notice}</span>}
        </div>

        <Suspense fallback={<p className="state-loading">본문을 그리는 중…</p>}>
          <div ref={setBody}>
            <Markdown source={post.body} dark={dark} />
          </div>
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

        <Comments slug={post.slug} nameKey={nameKey} />

        <Link to="/" className="back-link">← 목록으로</Link>
      </article>

      <aside className="post-side">
        <Toc items={post.toc} body={body} />
      </aside>
    </div>
  );
}

function scrollToHeading(body, hash) {
  if (!hash) return;
  let id;
  try {
    id = decodeURIComponent(hash.slice(1));
  } catch {
    return;
  }
  [...body.querySelectorAll('[id]')].find((el) => el.id === id)?.scrollIntoView();
}
