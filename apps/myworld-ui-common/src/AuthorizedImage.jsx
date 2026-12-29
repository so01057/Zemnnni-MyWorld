/**
 * @작성자 : zemnnni
 * @파일명 : AuthorizedImage
 * @작성일 : 2026-12-17
 * @설명 : 헤더가 필요한 사진(useAuthorizedImage). 받는 중이면 같은 크기의 빈 자리, 못 받거나 그리지 못하면(img onError)
 *        "사진을 불러오지 못했어요", HEIC·HEIF면 "이 브라우저에서는 미리보기를 볼 수 없는 형식(HEIC)이에요" 자리를 보인다.
 *        자리 표시에는 짧은 글(-short)과 긴 글(-long)이 함께 있고 기본은 짧은 글만 보인다. 넓은 칸은 앱 CSS가 긴 글로 바꾼다.
 *        긴 글은 aria-label·title로도 준다. 크기는 className으로 앱이 정한다(자리 표시에도 같은 className이 붙는다).
 *
 * Props:
 *   url, accessToken — 받을 주소(게이트웨이 절대 주소)와 토큰
 *   alt              — 그림 설명. 자리 표시의 aria-label 앞에도 붙는다(비거나 없으면 안내 글만)
 *   className        — img와 자리 표시에 함께 붙는다
 *   placeholder      — 'text'(기본) 위 글을 보인다. 'blank'면 글 없이 빈 자리(aria-hidden)만 보인다(달력 칸처럼 작은 장식 사진)
 */
import { useEffect, useState } from 'react';
import { PREVIEW_TEXT, loadingLabel, placeholderLabel, previewState } from './authorizedImage.js';
import { useAuthorizedImage } from './useAuthorizedImage.js';
import './themeTokens.css';
import './authorizedImage.css';

const PLACEHOLDER = 'myworld-authorized-image myworld-photo-placeholder';

export default function AuthorizedImage({ url, accessToken, alt, className = '', placeholder = 'text' }) {
  const { src, type, failed } = useAuthorizedImage(url, accessToken);
  const [decodeFailed, setDecodeFailed] = useState(false);
  useEffect(() => { setDecodeFailed(false); }, [src]);
  const state = previewState({ src, type, failed, decodeFailed });

  if (state === 'image') {
    return <img className={className} src={src} alt={alt} draggable={false} onError={() => setDecodeFailed(true)} />;
  }
  if (placeholder === 'blank') {
    return <span className={`${PLACEHOLDER} ${className}`} aria-hidden="true" />;
  }
  if (state === 'loading') {
    return <span className={`${PLACEHOLDER} ${className}`} role="img" aria-label={loadingLabel(alt)} />;
  }
  const text = PREVIEW_TEXT[state];
  return (
    <span className={`${PLACEHOLDER} myworld-photo-placeholder-${state} ${className}`} role="img" aria-label={placeholderLabel(alt, text.long)} title={text.long}>
      <span className="myworld-photo-placeholder-short" aria-hidden="true">{text.short}</span>
      <span className="myworld-photo-placeholder-long" aria-hidden="true">{text.long}</span>
    </span>
  );
}
