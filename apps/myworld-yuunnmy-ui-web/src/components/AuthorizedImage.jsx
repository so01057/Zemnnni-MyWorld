/**
 * @파일명 : AuthorizedImage
 * @설명 : 헤더가 필요한 리뷰 사진. 받는 중이면 같은 크기의 빈 자리, 못 받거나 그리지 못하면(img onError)
 *        "사진을 불러오지 못했어요", HEIC·HEIF면 "이 브라우저에서는 미리보기를 볼 수 없는 형식(HEIC)이에요" 자리를 보인다.
 *        작은 칸(사진 목록)은 짧은 글(HEIC·불러오지 못함)만 보이고 긴 글은 aria-label·title로 준다.
 */
import { useEffect, useState } from 'react';
import { absolute } from '../api.js';
import { PREVIEW_TEXT, previewState } from '../lib/photo.js';
import { useAuthorizedImage } from '../useAuthorizedImage.js';

export function AuthorizedImage({ path, accessToken, alt, className = '' }) {
  const { src, type, failed } = useAuthorizedImage(absolute(path), accessToken);
  const [decodeFailed, setDecodeFailed] = useState(false);
  useEffect(() => { setDecodeFailed(false); }, [src]);
  const state = previewState({ src, type, failed, decodeFailed });

  if (state === 'image') {
    return <img className={className} src={src} alt={alt} draggable={false} onError={() => setDecodeFailed(true)} />;
  }
  if (state === 'loading') {
    return <span className={`photo-placeholder ${className}`} role="img" aria-label={`${alt} (불러오는 중)`} />;
  }
  const text = PREVIEW_TEXT[state];
  return (
    <span className={`photo-placeholder photo-placeholder-${state} ${className}`} role="img" aria-label={`${alt}: ${text.long}`} title={text.long}>
      <span className="photo-placeholder-short" aria-hidden="true">{text.short}</span>
      <span className="photo-placeholder-long" aria-hidden="true">{text.long}</span>
    </span>
  );
}
