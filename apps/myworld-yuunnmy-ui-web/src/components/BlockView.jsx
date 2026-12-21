/**
 * @파일명 : BlockView
 * @설명 : 초안 블록을 블로그에 보일 모양으로 그린다. text는 서버가 거른 html을 화면에서도 허용 목록으로 다시 거른 뒤 넣는다.
 *        image는 fileName으로 이 리뷰의 사진을 찾아 미리보기 크기(?size=preview, 긴 변 1280px)로 보이고, 없으면 "사진을 찾을 수 없음" 자리를 보인다.
 *        place(지도)는 서버가 리뷰의 장소로 끝에 붙인 블록이다. 이름·주소 카드와 "네이버 지도에서 보기"(http·https 주소일 때만, 새 탭)로 보인다.
 *        sponsorBanner는 협찬 코드(code, T-40bb)를 담아 서버가 맨 위에 넣은 블록이다. 코드를 그리지 않고 자리 표시 상자만 보인다
 *        (코드 속 원격 이미지·링크를 부르지 않는다). 예전 초안의 협찬처 배너(코드 없는 sponsorBanner)는 그리지 않는다(T-40bo).
 *        imageGroup(콜라주)·imageStrip(슬라이드)는 files 순서대로 낱장 사진들로 보이고 위에 작은 라벨("콜라주 n장")을 단다(T-40bz, 묶음 표시는 T-40bm).
 *        사진에 메뉴를 지정했으면(T-40be) 사진 아래 작은 표시 "메뉴: 이름(지정)"·"메뉴 아님(지정)", 지정이 없으면 표시 없음.
 */
import { AuthorizedImage } from '@myworld/ui-common';
import { absolute } from '../api.js';
import { imageFiles, imageSetLabel } from '../lib/imageSet.js';
import { photoMenuTag } from '../lib/photoMenu.js';
import { placeView } from '../lib/place.js';
import { photoUrl } from '../lib/review.js';
import { sanitizeHtml } from '../lib/sanitize.js';
import { hasSponsorCode, sponsorCodeLabel } from '../lib/sponsors.js';
import { PlaceCard } from './PlacePicker.jsx';

/* 협찬 코드 자리. 코드는 HTML로 넣지 않고 글자로도 보이지 않는다(글 복사·오토 포스팅이 그대로 넣는다) */
function SponsorCode({ block }) {
  return <div className="blog-sponsor-code" role="note" data-sponsor-code="placeholder">{sponsorCodeLabel(block)}</div>;
}

/* 한 장 사진. 이 리뷰의 사진을 fileName으로 찾아 미리보기 크기로 보이고, 없으면 "사진을 찾을 수 없음" 자리를 보인다 */
function PhotoFigure({ file, photos, accessToken }) {
  const photo = (photos ?? []).find((p) => p.fileName === file);
  if (!photo) return <div className="blog-image-missing" role="img" aria-label={`사진을 찾을 수 없음: ${file}`}>사진을 찾을 수 없음<br /><span className="small">{file}</span></div>;
  return (
    <figure className="blog-image">
      <AuthorizedImage url={photoUrl(absolute(photo.url), 'preview')} accessToken={accessToken} alt={photo.caption || file} className="blog-image-img" />
      {photoMenuTag(photo) && <p className="blog-photo-menu" data-photo-menu="tag">{photoMenuTag(photo)}</p>}
      {photo.caption && <figcaption>{photo.caption}</figcaption>}
    </figure>
  );
}

/* 콜라주·슬라이드 묶음 블록(files 배열)을 우선 낱장 사진으로 보인다. 묶음 표시는 T-40bm */
function ImageSet({ block, photos, accessToken }) {
  const files = imageFiles(block);
  return (
    <div className="blog-image-set" role="group" aria-label={imageSetLabel(block)} data-image-set={block.type}>
      <p className="blog-image-set-label small muted">{imageSetLabel(block)}</p>
      {files.map((file, i) => <PhotoFigure key={`${i}-${file}`} file={file} photos={photos} accessToken={accessToken} />)}
    </div>
  );
}

export function BlockView({ block, photos, accessToken }) {
  switch (block.type) {
    case 'imageGroup':
    case 'imageStrip':
      return <ImageSet block={block} photos={photos} accessToken={accessToken} />;
    case 'sponsorBanner':
      return hasSponsorCode(block) ? <SponsorCode block={block} /> : null;
    case 'text':
      /* sanitizeHtml이 p·b·strong·br·span과 text-align·color만 남긴다(sanitize.test.js) */
      return <div className="blog-text" dangerouslySetInnerHTML={{ __html: sanitizeHtml(block.html) }} />;
    case 'image':
      return <PhotoFigure file={block.file} photos={photos} accessToken={accessToken} />;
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

export const BLOCK_NAMES = { sponsorBanner: '협찬 코드', text: '글', image: '사진', imageGroup: '콜라주', imageStrip: '슬라이드', quote: '인용', heading: '소제목', divider: '구분선', place: '지도' };
