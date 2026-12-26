/**
 * @작성자 : zemnnni
 * @파일명 : albumKind
 * @작성일 : 2026-12-26
 * @설명 : 앨범 탭에서 고른 유형(사진·기프티콘)을 주소(?album=)와 이 브라우저에 남기는 규칙. 주소가 먼저, 없으면 기억한 값, 그것도 없으면 사진이다.
 *        월간·주간과 달리 기록을 쌓지 않고 지금 주소만 바꾼다. 다른 탭에서 뒤로 갔을 때 보이지 않는 앨범의 유형만 바뀌는 일이 없게 한다.
 */
export const ALBUM_KINDS = [{ value: 'photo', label: '사진' }, { value: 'gifticon', label: '기프티콘' }];
export const KIND_STORAGE_KEY = 'planAlbumKind';

const known = (value) => (ALBUM_KINDS.some((k) => k.value === value) ? value : null);

export function resolveKind(search, storage) {
  const fromUrl = known(new URLSearchParams(search).get('album'));
  if (fromUrl) return fromUrl;
  try {
    return known(storage?.getItem(KIND_STORAGE_KEY)) ?? 'photo';
  } catch {
    return 'photo';
  }
}

export function rememberKind({ history, location, storage }, kind) {
  const params = new URLSearchParams(location.search);
  params.set('album', kind);
  history.replaceState(history.state, '', `${location.pathname}?${params}`);
  try {
    storage?.setItem(KIND_STORAGE_KEY, kind);
  } catch (e) {
    console.warn('[albumKind] 고른 유형을 이 브라우저에 남기지 못했다', e?.name);
  }
}
