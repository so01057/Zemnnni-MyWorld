/**
 * @작성자 : zemnnni
 * @파일명 : segmentValue
 * @작성일 : 2026-12-30
 * @설명 : 날짜 조각(연·월·일, 시·분) 글자와 Date 값 사이의 판단. React 없이 두어 node:test로 확인한다.
 *        조각은 숫자만 담은 글자이고 날짜만 칸(mode date)은 시·분을 보지 않는다.
 */
import { pad2 } from './format/date.js';

const DATE_KEYS = ['y', 'mo', 'd'];
const DATETIME_KEYS = [...DATE_KEYS, 'h', 'mi'];
const keysOf = (isDatetime) => (isDatetime ? DATETIME_KEYS : DATE_KEYS);

export function segmentsFromDate(date) {
  if (!date) return { y: '', mo: '', d: '', h: '', mi: '' };
  return {
    y: String(date.getFullYear()),
    mo: pad2(date.getMonth() + 1),
    d: pad2(date.getDate()),
    h: pad2(date.getHours()),
    mi: pad2(date.getMinutes()),
  };
}

/*
 * 조각을 고친 뒤 부모에게 알릴 값. 다 찼으면 Date, 모두 비었으면 null, 덜 적었거나 없는 날짜면 undefined(알리지 않는다).
 * 각 자리가 "완전히" 채워졌을 때만 값으로 본다. 첫 자리만 적었을 때 섣불리 확정하면(예: "1" → 1일)
 * 다음 자리를 적는 도중 부모가 다시 그려 값이 꼬인다.
 */
export function valueOfSegments(seg, isDatetime) {
  const keys = keysOf(isDatetime);
  if (keys.every((key) => seg[key] === '')) return null;
  if (keys.some((key) => seg[key].length !== (key === 'y' ? 4 : 2))) return undefined;
  const [year, month, day, hour, minute] = DATETIME_KEYS.map((key) => Number(seg[key]));
  const daysInMonth = new Date(year, month, 0).getDate(); /* month: 1-12 */
  if (month < 1 || month > 12 || day < 1 || day > daysInMonth) return undefined;
  if (!isDatetime) return new Date(year, month - 1, day);
  if (hour > 23 || minute > 59) return undefined;
  return new Date(year, month - 1, day, hour, minute);
}

/* 화면의 조각이 부모가 준 값(selected)과 같은지. 다르면 칸을 떠날 때 되돌릴 것이 있다 */
export function showsValue(seg, selected, isDatetime) {
  const saved = segmentsFromDate(selected);
  return keysOf(isDatetime).every((key) => seg[key] === saved[key]);
}
