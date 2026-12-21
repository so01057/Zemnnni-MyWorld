/**
 * @파일명 : imageSet
 * @설명 : 콜라주(imageGroup)·슬라이드(imageStrip) 블록의 공통 계산(T-40bz). 사진 이름은 files 배열 순서 그대로, 빈 이름은 뺀다.
 *        안내 문구는 오토 포스팅(T-40bm)이 쓸 문구와 같다.
 *        서버 정리(blocks.Normalize)는 묶음에 file이 함께 오면 files 뒤에 붙인다. 저장된 초안에는 보통 없지만, 오면 화면도 같이
 *        files 뒤에 붙여 사진 zip 번호(files 뒤에 file)와 맞춘다(#253 리뷰).
 */
export const IMAGE_SET_NAMES = { imageGroup: '콜라주', imageStrip: '슬라이드' };
export const IMAGE_SET_VERBS = { imageGroup: '콜라주로', imageStrip: '슬라이드로' };

export const isImageSet = (block) => Boolean(block) && block.type in IMAGE_SET_NAMES;

export const imageFiles = (block) => [...(Array.isArray(block?.files) ? block.files : []), ...(block?.file ? [block.file] : [])]
  .map((f) => String(f ?? '').trim()).filter(Boolean);

/* "콜라주 3장" */
export const imageSetLabel = (block) => `${IMAGE_SET_NAMES[block.type]} ${imageFiles(block).length}장`;

/* "[여기 사진 3장은 콜라주로 묶어 주세요]" */
export const imageSetNotice = (block) => `[여기 사진 ${imageFiles(block).length}장은 ${IMAGE_SET_VERBS[block.type]} 묶어 주세요]`;
