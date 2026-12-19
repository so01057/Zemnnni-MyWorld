/**
 * @파일명 : menus
 * @설명 : 시킨 메뉴 줄 편집(순수 함수). 줄마다 이름(필수)과 가격(선택), 줄 추가·지우기, 보낼 때의 정리, 검사.
 *        서버 규칙(yuunnmy.md "입력 모델" menus): 1~20개, 이름은 앞뒤 공백을 뗀 한 줄 1~50자, 가격은 한 줄 30자이고 비우면 null.
 *        글자 수는 서버(utf8 rune)처럼 코드 포인트로 센다.
 */

export const MENU_MAX_LINES = 20;
export const MENU_NAME_MAX = 50;
export const MENU_PRICE_MAX = 30;
export const MENU_NAME_REQUIRED = '메뉴 이름을 적어 주세요.';

const CONTROL = /[\u0000-\u001f\u007f-\u009f\u2028\u2029]/;
const length = (value) => [...String(value ?? '')].length;
const emptyLine = () => ({ name: '', price: '' });

/* 서버 리뷰의 menus로 편집 줄을 만든다. 없거나 비었으면(00008 전 리뷰) 빈 줄 하나 */
export function menusFromReview(menus) {
  const lines = Array.isArray(menus)
    ? menus.filter(Boolean).map((m) => ({ name: String(m.name ?? ''), price: m.price == null ? '' : String(m.price) }))
    : [];
  return lines.length ? lines : [emptyLine()];
}

/* index 줄의 칸 하나를 바꾼다 */
export function setMenuLine(lines, index, field, value) {
  return lines.map((line, i) => (i === index ? { ...line, [field]: String(value ?? '') } : line));
}

/* index 줄 아래에 빈 줄. 최대 줄 수면 그대로. { lines, focus } — focus는 커서를 둘 줄 */
export function insertMenuLine(lines, index = lines.length - 1) {
  if (lines.length >= MENU_MAX_LINES) return { lines, focus: null };
  const next = [...lines];
  next.splice(index + 1, 0, emptyLine());
  return { lines: next, focus: index + 1 };
}

/* index 줄을 지운다. 마지막 한 줄은 지우지 않고 비운다 */
export function removeMenuLine(lines, index) {
  if (lines.length <= 1) return { lines: [emptyLine()], focus: 0 };
  const next = lines.filter((_, i) => i !== index);
  return { lines: next, focus: Math.min(index, next.length - 1) };
}

/* 보낼 값: 앞뒤 공백을 떼고, 이름·가격이 모두 빈 줄은 뺀다. 빈 가격은 null */
export function cleanMenus(lines) {
  return (lines ?? [])
    .map((l) => ({ name: String(l?.name ?? '').trim(), price: String(l?.price ?? '').trim() }))
    .filter((l) => l.name || l.price)
    .map((l) => ({ name: l.name, price: l.price || null }));
}

export const sameMenus = (a, b) => JSON.stringify(cleanMenus(a)) === JSON.stringify(cleanMenus(b));

/*
 * 검사. 문제가 없으면 빈 객체. { menus: '전체 문제', 'menus.N': 'N번째 이름 문제', 'menuPrice.N': 'N번째 가격 문제' }
 * 줄 번호 N은 편집 줄의 index다(빈 줄을 빼기 전).
 */
export function menuErrors(lines) {
  const errors = {};
  const clean = cleanMenus(lines);
  if (clean.length === 0) errors.menus = '시킨 메뉴를 한 줄 이상 적어 주세요.';
  else if (clean.length > MENU_MAX_LINES) errors.menus = `메뉴는 ${MENU_MAX_LINES}줄까지예요.`;
  (lines ?? []).forEach((line, i) => {
    const name = String(line?.name ?? '').trim();
    const price = String(line?.price ?? '').trim();
    if (!name && price) errors[`menus.${i}`] = MENU_NAME_REQUIRED;
    else if (length(name) > MENU_NAME_MAX) errors[`menus.${i}`] = `메뉴 이름은 ${MENU_NAME_MAX}자까지예요.`;
    else if (CONTROL.test(name)) errors[`menus.${i}`] = '메뉴 이름은 한 줄로 적어 주세요.';
    if (length(price) > MENU_PRICE_MAX) errors[`menuPrice.${i}`] = `가격은 ${MENU_PRICE_MAX}자까지예요.`;
    else if (CONTROL.test(price)) errors[`menuPrice.${i}`] = '가격은 한 줄로 적어 주세요.';
  });
  return errors;
}

/*
 * 메뉴를 고칠 때 풀 안내를 정한다. 지울 것이 있으면 지운 새 객체, 없으면 받은 그대로.
 *   - 전체 메뉴 안내(errors.menus): 이름 있는 줄이 1~20줄이면 지운다.
 *   - 가격만 적어 뜬 줄 안내(errors['menus.N'] = MENU_NAME_REQUIRED): 그 줄 이름을 적으면 지운다(#200 검증 후속).
 * 다시 비우면 다음 저장 검사(menuErrors)가 안내를 다시 띄운다. 길이·가격 같은 다른 줄 안내는 건드리지 않는다
 */
export function settleMenusError(errors, lines) {
  if (!errors) return errors;
  const named = (line) => !!String(line?.name ?? '').trim();
  const drop = [];
  const count = (lines ?? []).filter(named).length;
  if (errors.menus && count > 0 && count <= MENU_MAX_LINES) drop.push('menus');
  (lines ?? []).forEach((line, i) => {
    if (errors[`menus.${i}`] === MENU_NAME_REQUIRED && named(line)) drop.push(`menus.${i}`);
  });
  if (drop.length === 0) return errors;
  return Object.fromEntries(Object.entries(errors).filter(([key]) => !drop.includes(key)));
}

/* 읽기 화면의 메뉴 한 줄: "이름 · 가격" */
export const menuText = (menu) => (menu?.price ? `${menu.name} · ${menu.price}` : String(menu?.name ?? ''));
