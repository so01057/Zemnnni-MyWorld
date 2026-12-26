/**
 * @작성자 : zemnnni
 * @파일명 : takenDate
 * @작성일 : 2026-12-26
 * @설명 : JPEG 파일 머리에서 찍은 날짜(EXIF DateTimeOriginal)만 뽑는 작은 파서. 바이트만 받는 순수 함수라 node:test로 확인한다.
 *        이 값까지 가는 길의 칸만 읽는다. 위치 정보(GPS IFD)는 따라가지 않는다.
 */

/* EXIF는 파일 맨 앞쪽의 64KB 이하 조각(APP1)에 있다. 앞에 다른 조각이 한둘 있어도 닿을 만큼만 읽는다 */
export const HEAD_BYTES = 256 * 1024;

const SOI = 0xffd8;
const APP1 = 0xffe1;
const SOS = 0xffda;
const EXIF_HEADER = 'Exif\0\0';
const EXIF_IFD_TAG = 0x8769;
const DATE_TIME_ORIGINAL_TAG = 0x9003;
const ENTRY_BYTES = 12;

/* getUint8은 view 밖을 읽으면 RangeError를 던진다 */
const ascii = (view, at, length) => String.fromCharCode(...Array.from({ length }, (_, i) => view.getUint8(at + i)));

/* TIFF 블록의 IFD(칸 목록)에서 tag의 값 자리(4바이트)를 찾는다. 없으면 null */
function entryValue(tiff, ifdAt, tag, little) {
  const count = tiff.getUint16(ifdAt, little);
  for (let i = 0; i < count; i++) {
    const at = ifdAt + 2 + i * ENTRY_BYTES;
    if (tiff.getUint16(at, little) === tag) return tiff.getUint32(at + 8, little);
  }
  return null;
}

function originalDateText(tiff) {
  const order = ascii(tiff, 0, 2);
  if (order !== 'II' && order !== 'MM') return null;
  const little = order === 'II';
  const exifIfd = entryValue(tiff, tiff.getUint32(4, little), EXIF_IFD_TAG, little);
  if (exifIfd === null) return null;
  const textAt = entryValue(tiff, exifIfd, DATE_TIME_ORIGINAL_TAG, little);
  return textAt === null ? null : ascii(tiff, textAt, 10);
}

/* "2026:12:25" → "2026-12-25". 없는 날짜("0000:00:00", 2월 30일)는 null */
function toDay(text) {
  const match = /^(\d{4}):(\d{2}):(\d{2})$/.exec(text ?? '');
  if (!match) return null;
  const [year, month, day] = match.slice(1).map(Number);
  if (year < 1000 || month < 1 || month > 12 || day < 1 || day > new Date(year, month, 0).getDate()) return null;
  return match.slice(1).join('-');
}

function findDay(view) {
  if (view.getUint16(0) !== SOI) return null;
  let at = 2;
  while (at + 4 <= view.byteLength) {
    const marker = view.getUint16(at);
    if (marker < 0xff01 || marker === SOS) return null;
    const length = view.getUint16(at + 2);
    if (marker === APP1 && ascii(view, at + 4, EXIF_HEADER.length) === EXIF_HEADER) {
      const start = at + 4 + EXIF_HEADER.length;
      const size = Math.min(at + 2 + length, view.byteLength) - start;
      return toDay(originalDateText(new DataView(view.buffer, view.byteOffset + start, size)));
    }
    at += 2 + length;
  }
  return null;
}

/*
 * 찍은 날짜 'YYYY-MM-DD'. JPEG이 아니거나, 찍은 시각이 없거나, 값이 깨졌으면 null.
 * 카메라가 적은 날짜를 그대로 쓴다. 찍은 곳의 날짜라서 시간대로 옮기지 않는다.
 */
export function takenDay(bytes) {
  try {
    return findDay(new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength));
  } catch (e) {
    /* 깨진 파일의 자리 값이 파일 밖을 가리킨다 */
    if (e instanceof RangeError) return null;
    throw e;
  }
}
