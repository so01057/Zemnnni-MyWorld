/**
 * @파일명 : photo
 * @설명 : 사진 미리보기 자리 고르기(순수 함수). Chromium은 HEIC를 그리지 못해 깨진 아이콘을 보이므로,
 *        받은 blob이 HEIC·HEIF거나 img가 그리기에 실패하면 같은 크기의 자리 표시를 보인다.
 */

const HEIF_TYPES = ['image/heic', 'image/heif', 'image/heic-sequence', 'image/heif-sequence'];

export const isHeifType = (type) => HEIF_TYPES.includes(String(type ?? '').toLowerCase().split(';')[0].trim());

/*
 * 미리보기 상태.
 *   'loading' 받는 중
 *   'image'   그린다
 *   'heic'    HEIC라 이 브라우저에서 못 그린다
 *   'failed'  받거나 그리지 못했다
 * decodeFailed는 img onError. HEIC를 그리는 브라우저가 있어도 type으로 먼저 자리 표시를 고른다(화면이 브라우저마다 같게)
 */
export function previewState({ src, type, failed, decodeFailed }) {
  if (failed) return 'failed';
  if (!src) return 'loading';
  if (isHeifType(type)) return 'heic';
  if (decodeFailed) return 'failed';
  return 'image';
}

export const PREVIEW_TEXT = {
  heic: { long: '이 브라우저에서는 미리보기를 볼 수 없는 형식(HEIC)이에요', short: 'HEIC' },
  failed: { long: '사진을 불러오지 못했어요', short: '불러오지 못함' },
};
