/**
 * @파일명 : imageSrc
 * @설명 : 글 본문 이미지 주소를 그릴 수 있는지 가른다. 서버가 글 폴더의 파일 이미지를 내려주지 않으므로
 *        https: 와 data: 주소만 그리고, 상대 경로·/로 시작하는 경로·빈 값은 대체 글로 보인다.
 */
export const isDrawableImageSrc = (src) => typeof src === 'string' && /^(https:|data:)/i.test(src.trim());
