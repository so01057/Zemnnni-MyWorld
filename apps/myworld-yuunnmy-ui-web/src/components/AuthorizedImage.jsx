/**
 * @파일명 : AuthorizedImage
 * @설명 : 헤더가 필요한 리뷰 사진. 받는 중이면 같은 크기의 빈 자리, 못 받으면 "사진을 불러오지 못함" 자리를 보인다.
 */
import { absolute } from '../api.js';
import { useAuthorizedImage } from '../useAuthorizedImage.js';

export function AuthorizedImage({ path, accessToken, alt, className = '' }) {
  const { src, failed } = useAuthorizedImage(absolute(path), accessToken);
  if (src) return <img className={className} src={src} alt={alt} draggable={false} />;
  return (
    <span className={`photo-placeholder ${className}`} role="img" aria-label={failed ? `${alt} (불러오지 못함)` : `${alt} (불러오는 중)`}>
      {failed ? '사진을 불러오지 못함' : ''}
    </span>
  );
}
