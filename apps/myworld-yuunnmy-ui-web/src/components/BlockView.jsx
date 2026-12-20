/**
 * @파일명 : BlockView
 * @설명 : 초안 블록을 블로그에 보일 모양으로 그린다. text는 서버가 거른 html을 화면에서도 허용 목록으로 다시 거른 뒤 넣는다.
 *        image는 fileName으로 이 리뷰의 사진을 찾아 미리보기 크기(?size=preview, 긴 변 1280px)로 보이고, 없으면 "사진을 찾을 수 없음" 자리를 보인다.
 *        place(지도)는 서버가 리뷰의 장소로 끝에 붙인 블록이다. 이름·주소 카드와 "네이버 지도에서 보기"(http·https 주소일 때만, 새 탭)로 보인다.
 *        sponsorBanner(협찬 배너, T-40ao)는 서버가 맨 위에 넣은 블록이다. 협찬처 배너(GET /review/sponsors/{id}/banner)를 AuthorizedImage로 받아
 *        협찬처 링크(http·https일 때만 새 탭 noopener noreferrer)로 감싸 보인다. 링크가 없으면 그림만.
 *        사진에 메뉴를 지정했으면(T-40be) 사진 아래 작은 표시 "메뉴: 이름(지정)"·"메뉴 아님(지정)", 지정이 없으면 표시 없음.
 *        협찬 코드(code, T-40bb)를 담은 sponsorBanner는 코드를 그리지 않고 자리 표시 상자만 보인다(코드 속 원격 이미지·링크를 부르지 않는다).
 */
import { AuthorizedImage } from '@myworld/ui-common';
import { absolute, sponsorBannerPath } from '../api.js';
import { photoMenuTag } from '../lib/photoMenu.js';
import { placeView } from '../lib/place.js';
import { photoUrl } from '../lib/review.js';
import { sanitizeHtml } from '../lib/sanitize.js';
import { bannerView, hasSponsorCode, sponsorCodeLabel } from '../lib/sponsors.js';
import { PlaceCard } from './PlacePicker.jsx';

/* 협찬 코드 자리. 코드는 HTML로 넣지 않고 글자로도 보이지 않는다(글 복사·오토 포스팅이 그대로 넣는다) */
function SponsorCode({ block }) {
  return <div className="blog-sponsor-code" role="note" data-sponsor-code="placeholder">{sponsorCodeLabel(block)}</div>;
}

function SponsorBanner({ block, accessToken }) {
  if (hasSponsorCode(block)) return <SponsorCode block={block} />;
  const { name, href, file } = bannerView(block);
  const image = (
    <AuthorizedImage url={absolute(sponsorBannerPath(block.sponsorId ?? ''))} accessToken={accessToken} alt={`${name || '협찬처'} 협찬 배너`} className="blog-banner-img" />
  );
  return (
    <figure className="blog-banner">
      {href ? (
        <a href={href} target="_blank" rel="noopener noreferrer" className="blog-banner-link" aria-label={`${name || '협찬처'} 협찬 배너 (새 탭에서 열기)`}>{image}</a>
      ) : image}
      <figcaption className="small muted">협찬 배너 · {file}{href ? '' : ' · 링크 없음'}</figcaption>
    </figure>
  );
}

export function BlockView({ block, photos, accessToken }) {
  switch (block.type) {
    case 'sponsorBanner':
      return <SponsorBanner block={block} accessToken={accessToken} />;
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
          {photoMenuTag(photo) && <p className="blog-photo-menu" data-photo-menu="tag">{photoMenuTag(photo)}</p>}
        </figure>
      );
    }
    case 'quote':
      return <blockquote className="blog-quote">{block.text}</blockquote>;
    case 'heading':
      return <h3 className="blog-heading">{block.text}</h3>;
    case 'divider':
      return <hr className="blog-divider" />;
    case 'place':
      return placeView(block) ? <PlaceCard place={block} className="blog-place" /> : null;
    default:
      return null;
  }
}

export const BLOCK_NAMES = { sponsorBanner: '협찬 배너', text: '글', image: '사진', quote: '인용', heading: '소제목', divider: '구분선', place: '지도' };
