/**
 * @파일명 : BlockView
 * @설명 : 초안 블록을 블로그에 보일 모양으로 그린다. text는 서버가 거른 html을 화면에서도 허용 목록으로 다시 거른 뒤 넣는다.
 *        image는 fileName으로 이 리뷰의 사진을 찾아 미리보기 크기(?size=preview, 긴 변 1280px)로 보이고, 없으면 "사진을 찾을 수 없음" 자리를 보인다.
 */
import { AuthorizedImage } from '@myworld/ui-common';
import { absolute } from '../api.js';
import { photoUrl } from '../lib/review.js';
import { sanitizeHtml } from '../lib/sanitize.js';

export function BlockView({ block, photos, accessToken }) {
  switch (block.type) {
    case 'text':
      /* sanitizeHtml이 p·b·strong·br·span과 text-align·color만 남긴다(sanitize.test.js) */
      return <div className="blog-text" dangerouslySetInnerHTML={{ __html: sanitizeHtml(block.html) }} />;
    case 'image': {
      const photo = (photos ?? []).find((p) => p.fileName === block.file);
      if (!photo) return <div className="blog-image-missing" role="img" aria-label={`사진을 찾을 수 없음: ${block.file}`}>사진을 찾을 수 없음<br /><span className="small">{block.file}</span></div>;
      return (
        <figure className="blog-image">
          <AuthorizedImage url={photoUrl(absolute(photo.url), 'preview')} accessToken={accessToken} alt={photo.caption || block.file} className="blog-image-img" />
          {photo.caption && <figcaption>{photo.caption}</figcaption>}
        </figure>
      );
    }
    case 'quote':
      return <blockquote className="blog-quote">{block.text}</blockquote>;
    case 'heading':
      return <h3 className="blog-heading">{block.text}</h3>;
    case 'divider':
      return <hr className="blog-divider" />;
    default:
      return null;
  }
}

export const BLOCK_NAMES = { text: '글', image: '사진', quote: '인용', heading: '소제목', divider: '구분선' };
