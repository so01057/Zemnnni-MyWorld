import { test } from 'node:test';
import assert from 'node:assert/strict';
import { takenDay } from './takenDate.js';

const text = (s) => [...s].map((c) => c.charCodeAt(0));

/* 지어낸 EXIF 블록. IFD0에는 Exif IFD 자리만, Exif IFD에는 찍은 시각만 있다. gps를 주면 IFD0 앞에 위치 칸을 더한다 */
function tiff(taken, { little = true, tag = 0x9003, exifAt, gps = false } = {}) {
  const u16 = (n) => (little ? [n & 255, n >> 8] : [n >> 8, n & 255]);
  const u32 = (n) => (little ? [...u16(n & 0xffff), ...u16(n >>> 16)] : [...u16(n >>> 16), ...u16(n & 0xffff)]);
  const entries = gps ? 2 : 1;
  const exifIfd = 8 + 2 + entries * 12 + 4;
  const textAt = exifIfd + 2 + 12 + 4;
  return [
    ...text(little ? 'II' : 'MM'), ...u16(42), ...u32(8),
    ...u16(entries), ...(gps ? [...u16(0x8825), ...u16(4), ...u32(1), ...u32(0xfffffff0)] : []),
    ...u16(0x8769), ...u16(4), ...u32(1), ...u32(exifAt ?? exifIfd), ...u32(0),
    ...u16(1), ...u16(tag), ...u16(2), ...u32(20), ...u32(textAt), ...u32(0),
    ...text(`${taken}\0`),
  ];
}
const segment = (marker, body) => [0xff, marker, (body.length + 2) >> 8, (body.length + 2) & 255, ...body];
const exif = (block) => segment(0xe1, [...text('Exif\0\0'), ...block]);
const jpeg = (...segments) => Uint8Array.from([0xff, 0xd8, ...segments.flat(), 0xff, 0xda, 0, 2]);

test('찍은 시각의 날짜를 적힌 그대로 준다(바이트 순서 두 가지)', () => {
  assert.equal(takenDay(jpeg(exif(tiff('2026:12:25 23:59:58')))), '2026-12-25');
  assert.equal(takenDay(jpeg(exif(tiff('2024:02:29 00:00:01', { little: false })))), '2024-02-29');
});

test('앞에 다른 조각이 있어도 찾고, EXIF가 아닌 APP1(XMP)은 건너뛴다', () => {
  const file = jpeg(segment(0xe0, text('JFIF\0')), segment(0xe1, text('http://ns.adobe.com/xap/1.0/\0')), exif(tiff('2026:01:02 03:04:05')));
  assert.equal(takenDay(file), '2026-01-02');
});

test('버퍼 가운데서 시작하는 바이트도 읽는다', () => {
  const file = jpeg(exif(tiff('2026:12:25 10:00:00')));
  const padded = new Uint8Array(file.length + 7);
  padded.set(file, 7);
  assert.equal(takenDay(padded.subarray(7)), '2026-12-25');
});

test('위치 칸은 따라가지 않는다: 자리가 파일 밖이어도 날짜를 준다', () => {
  assert.equal(takenDay(jpeg(exif(tiff('2026:12:25 10:00:00', { gps: true })))), '2026-12-25');
});

test('찍은 시각이 없으면 null이다', () => {
  assert.equal(takenDay(jpeg(exif(tiff('2026:12:25 10:00:00', { tag: 0x9004 })))), null);
  assert.equal(takenDay(jpeg(segment(0xe0, text('JFIF\0')))), null);
  assert.equal(takenDay(Uint8Array.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])), null);
  assert.equal(takenDay(new Uint8Array()), null);
});

test('깨진 값은 null이고 던지지 않는다', () => {
  for (const taken of ['0000:00:00 00:00:00', '2026:13:01 00:00:00', '2026:02:30 00:00:00', '    :  :     :  :  ', '2026-12-25 10:00:00']) {
    assert.equal(takenDay(jpeg(exif(tiff(taken)))), null, taken);
  }
  assert.equal(takenDay(jpeg(exif(tiff('2026:12:25 10:00:00', { exifAt: 0xfffffff0 })))), null);
  assert.equal(takenDay(jpeg(exif(text('XX')))), null);
  const whole = jpeg(exif(tiff('2026:12:25 10:00:00')));
  /* 뒤에서부터 끝 표시 4바이트, 날짜 뒤 시각 10바이트. 그 앞에서 잘리면 날짜 글자가 온전하지 않다 */
  for (let end = 0; end < whole.length - 14; end++) assert.equal(takenDay(whole.subarray(0, end)), null, `${end}바이트에서 잘림`);
});

test('길이가 0인 조각이 있어도 끝난다', () => {
  assert.equal(takenDay(Uint8Array.from([0xff, 0xd8, 0xff, 0xe0, 0, 0, 0xff, 0xe0, 0, 0])), null);
});
