/**
 * @작성자 : zemnnni
 * @파일명 : authorizedImage
 * @작성일 : 2026-12-17
 * @설명 : Authorization 헤더가 필요한 이미지 받기와 미리보기 자리 고르기(React 없는 판단). useAuthorizedImage·AuthorizedImage가 쓴다.
 *        Chromium은 HEIC를 그리지 못해 깨진 아이콘을 보이므로, 받은 blob이 HEIC·HEIF거나 img가 그리기에 실패하면
 *        같은 크기의 자리 표시를 보인다.
 */

/*
 * <img src>는 헤더를 못 붙이고, 공용 createApiClient는 JSON이 아닌 응답을 null로 돌려주므로 직접 fetch한다.
 * 401이어도 여기서 재발급하지 않는다: 같은 화면의 JSON 호출이 토큰을 갱신하면 accessToken이 바뀌어 다시 받는다.
 * 응답이 ok면 blob, 아니면 null. 네트워크 오류·중단(AbortController)은 그대로 던진다. fetchImpl은 테스트에서 바꾼다.
 */
export async function fetchAuthorizedBlob(url, accessToken, { signal, fetchImpl = fetch } = {}) {
  const res = await fetchImpl(url, { headers: { Authorization: `Bearer ${accessToken}` }, signal });
  return res.ok ? res.blob() : null;
}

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

/* 자리 표시의 접근성 이름. alt가 비거나 없으면 앞을 비우지 않고 안내 글만 */
export function placeholderLabel(alt, text) {
  const name = String(alt ?? '').trim();
  return name ? `${name}: ${text}` : text;
}

export function loadingLabel(alt) {
  const name = String(alt ?? '').trim();
  return name ? `${name} (불러오는 중)` : '불러오는 중';
}
