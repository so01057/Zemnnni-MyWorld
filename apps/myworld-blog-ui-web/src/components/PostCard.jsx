/**
 * @파일명 : PostCard
 * @설명 : 목록과 "같은 태그 글"에 쓰는 글 카드. 날짜 문구와 읽는 시간은 서버가 준 값을 그대로 쓴다.
 */
import { Link, listPath } from '../router.jsx';

export function PostCard({ post, compact = false }) {
  return (
    <article className={`post-card${compact ? ' compact' : ''}`}>
      <div className="post-card-meta">
        <span className="category-badge">{post.categoryName}</span>
        {post.seriesTitle && <span className="series-chip">{post.seriesTitle} {post.seriesOrder}편</span>}
      </div>
      <h3><Link to={`/posts/${post.slug}`}>{post.title}</Link></h3>
      {!compact && post.summary && <p className="post-card-summary">{post.summary}</p>}
      <div className="post-card-foot">
        <span>{post.publishDateText}</span>
        <span aria-hidden="true">·</span>
        <span>{post.readingMinutes}분</span>
        {!compact && post.tags.length > 0 && (
          <span className="post-card-tags">
            {post.tags.map((t) => <Link key={t} to={listPath({ tag: t })} className="tag">#{t}</Link>)}
          </span>
        )}
      </div>
    </article>
  );
}
