/**
 * @파일명 : imageSrc
 * @설명 : 글 본문 이미지 주소를 그릴 수 있는지 가른다. 서버가 글 폴더의 파일 이미지를 내려주지 않으므로
 *        https: 와 data:image/ 주소만 그리고, 상대 경로·/로 시작하는 경로·빈 값은 대체 글로 보인다.
 *        react-markdown 기본 urlTransform은 data: 를 지우므로, img src의 data:image/ 만 통과시키는 urlTransform을 함께 둔다.
 */
import { defaultUrlTransform } from 'react-markdown';

const DATA_IMAGE = /^data:image\//i;

export const isDrawableImageSrc = (src) => typeof src === 'string' && /^(https:|data:image\/)/i.test(src.trim());

export const markdownUrlTransform = (url, key, node) =>
  key === 'src' && node?.tagName === 'img' && DATA_IMAGE.test(url.trim()) ? url : defaultUrlTransform(url);
