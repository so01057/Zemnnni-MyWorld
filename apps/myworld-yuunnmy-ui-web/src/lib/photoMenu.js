/**
 * @파일명 : photoMenu
 * @설명 : 사진마다 고른 메뉴(T-40be, 서버는 T-40bd). 순수 함수.
 *        사진의 menu는 그 리뷰 menus의 이름, 예약값 "__none__"(메뉴 아님), null(지정 없음 = AI가 판단)이다(yuunnmy.md "사진 메뉴 지정").
 *        고르기 목록, PATCH 본문, 메뉴를 고친 뒤 빠진 이름 풀기, 초안 보기의 표시 한 줄.
 */

export const NO_MENU = '__none__';
export const PHOTO_MENU_HINT = '사진마다 메뉴를 골라 두면 초안이 그 이름 그대로 써요. 고르지 않으면 AI가 사진을 보고 판단해요.';
export const PHOTO_MENU_AUTO_LABEL = 'AI가 판단';
export const PHOTO_MENU_NONE_LABEL = '메뉴 아님(가게·분위기)';

const names = (menus) => [...new Set((menus ?? []).map((m) => String(m?.name ?? '').trim()).filter(Boolean))];

/* select 값. 지정 없음은 빈 글자 */
export const photoMenuValue = (photo) => (photo?.menu ? String(photo.menu) : '');

/*
 * 고르기 목록 [{ value, label }]: "AI가 판단"(빈 값), 시킨 메뉴 이름들, "메뉴 아님".
 * 지금 값이 목록에 없으면(그사이 메뉴가 바뀜) 사라지지 않게 맨 끝에 그대로 둔다
 */
export function photoMenuOptions(menus, current = '') {
  const list = names(menus);
  const options = [
    { value: '', label: PHOTO_MENU_AUTO_LABEL },
    ...list.map((name) => ({ value: name, label: name })),
    { value: NO_MENU, label: PHOTO_MENU_NONE_LABEL },
  ];
  if (current && current !== NO_MENU && !list.includes(current)) options.push({ value: current, label: current });
  return options;
}

/* PATCH .../photos/{photoId} 본문. 빈 값은 null(지정 풀기). caption 키는 보내지 않는다(서버가 그대로 둔다) */
export const photoMenuBody = (value) => ({ menu: value ? String(value) : null });

/*
 * 리뷰 menus를 바꾼 뒤의 사진 목록. 빠진 이름을 고른 사진은 지정 없음(null)으로, "메뉴 아님"은 그대로.
 * 서버가 같은 트랜잭션에서 하는 일과 같다. 화면은 이 값을 바로 보이고, 이어서 서버 목록으로 다시 맞춘다
 */
export function photosAfterMenus(photos, menus) {
  const list = new Set(names(menus));
  return (photos ?? []).map((p) => (p?.menu && p.menu !== NO_MENU && !list.has(p.menu) ? { ...p, menu: null } : p));
}

/* 바뀐 사진 수(안내용): 앞 목록에서 지정이 있었는데 뒤 목록에서 풀린 사진 */
export function clearedPhotoCount(before, after) {
  const next = new Map((after ?? []).map((p) => [p.photoId, p]));
  return (before ?? []).filter((p) => p?.menu && next.has(p.photoId) && !next.get(p.photoId).menu).length;
}

/* 고른 뒤 알림 한 줄 */
export function photoMenuSavedText(index, value) {
  const label = !value ? PHOTO_MENU_AUTO_LABEL : value === NO_MENU ? '메뉴 아님' : value;
  return `${index + 1}번째 사진 메뉴를 "${label}"(으)로 정했어요.`;
}

/* 초안 보기의 사진 아래 표시. 지정이 없으면 null(표시 없음) */
export function photoMenuTag(photo) {
  const menu = photo?.menu;
  if (!menu) return null;
  return menu === NO_MENU ? '메뉴 아님(지정)' : `메뉴: ${menu}(지정)`;
}
