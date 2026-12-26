/**
 * @파일명 : icon
 * @설명 : 앱 아이콘과 작업 표시줄 배지를 그려 PNG 로 만든다. 그림 파일을 저장소에 두지 않으려고 실행 때 그린다.
 */
import { deflateSync } from 'node:zlib';

const BLUE = [9, 105, 218];
const WHITE = [255, 255, 255];
const RED = [207, 34, 46];

/* 한 픽셀을 SAMPLES × SAMPLES 로 나눠 찍어 가장자리를 부드럽게 한다 */
const SAMPLES = 4;

const inCircle = (x, y, cx, cy, r) => (x - cx) ** 2 + (y - cy) ** 2 <= r * r;

function inRoundedSquare(x, y, radius) {
  const dx = Math.max(radius - x, x - (1 - radius), 0);
  const dy = Math.max(radius - y, y - (1 - radius), 0);
  return x >= 0 && x <= 1 && y >= 0 && y <= 1 && dx * dx + dy * dy <= radius * radius;
}

/* 종 모양. 좌표는 0~1, y 는 아래로 */
function inBell(x, y) {
  if (inCircle(x, y, 0.5, 0.25, 0.045)) return true;
  if (y <= 0.47 && inCircle(x, y, 0.5, 0.47, 0.2)) return true;
  if (y >= 0.47 && y <= 0.62 && Math.abs(x - 0.5) <= 0.2) return true;
  if (y >= 0.62 && y <= 0.71 && Math.abs(x - 0.5) <= 0.2 + (y - 0.62) * 0.9) return true;
  return inCircle(x, y, 0.5, 0.775, 0.055);
}

/* 점마다 색을 묻는 함수(null 이면 투명)로 size × size RGBA 를 만든다 */
function rasterize(size, colorAt) {
  const rgba = Buffer.alloc(size * size * 4);
  const total = SAMPLES * SAMPLES;
  for (let py = 0; py < size; py += 1) {
    for (let px = 0; px < size; px += 1) {
      let r = 0;
      let g = 0;
      let b = 0;
      let hits = 0;
      for (let sy = 0; sy < SAMPLES; sy += 1) {
        for (let sx = 0; sx < SAMPLES; sx += 1) {
          const color = colorAt((px + (sx + 0.5) / SAMPLES) / size, (py + (sy + 0.5) / SAMPLES) / size);
          if (!color) continue;
          r += color[0];
          g += color[1];
          b += color[2];
          hits += 1;
        }
      }
      if (!hits) continue;
      const at = (py * size + px) * 4;
      rgba[at] = Math.round(r / hits);
      rgba[at + 1] = Math.round(g / hits);
      rgba[at + 2] = Math.round(b / hits);
      rgba[at + 3] = Math.round((hits / total) * 255);
    }
  }
  return rgba;
}

/* 파란 둥근 네모 위의 흰 종. dot 이면 오른쪽 위에 빨간 점(안 읽은 알림 있음) */
export function drawAppIcon(size, { dot = false } = {}) {
  return rasterize(size, (x, y) => {
    if (dot && inCircle(x, y, 0.77, 0.23, 0.2)) return RED;
    if (dot && inCircle(x, y, 0.77, 0.23, 0.25)) return null;
    if (!inRoundedSquare(x, y, 0.2)) return null;
    return inBell(x, y) ? WHITE : BLUE;
  });
}

/* 3 × 5 점 글자. 줄마다 왼쪽부터 3비트 */
const GLYPHS = {
  0: [7, 5, 5, 5, 7],
  1: [2, 6, 2, 2, 7],
  2: [7, 1, 7, 4, 7],
  3: [7, 1, 7, 1, 7],
  4: [5, 5, 7, 1, 1],
  5: [7, 4, 7, 1, 7],
  6: [7, 4, 7, 5, 7],
  7: [7, 1, 1, 1, 1],
  8: [7, 5, 7, 5, 7],
  9: [7, 5, 7, 1, 7],
};
const GLYPH_WIDTH = 3;
const GLYPH_HEIGHT = 5;

/* 작업 표시줄 겹침 아이콘의 크기(배율 100%). 모니터 배율을 곱한 크기로 그려야 Windows 가 다시 줄이며 흐려지지 않는다 */
export const BADGE_SIZE = 16;

const inPlus = (x, y) => {
  const dx = Math.abs(x - 0.5);
  const dy = Math.abs(y - 0.5);
  return Math.max(dx, dy) <= 5 / 16 && Math.min(dx, dy) <= 1 / 16;
};

/*
 * 배지(badgeLabel 이 준 "1"~"99", "99+")를 빨간 바탕 위에 흰 글자로 그린다. 모르는 글자가 있으면 null.
 * 16px 에서 글자의 획이 2px 이 되게 한다. 두 자리는 동그라미에 다 들지 않아 둥근 네모에 그리고, 세 글자는 읽히지 않아 "+" 하나로 그린다.
 */
export function drawBadge(label, size = BADGE_SIZE) {
  if (label === '99+') {
    return rasterize(size, (x, y) => {
      if (inPlus(x, y)) return WHITE;
      return inCircle(x, y, 0.5, 0.5, 0.5) ? RED : null;
    });
  }
  const chars = [...String(label ?? '')];
  if (!chars.length || chars.length > 2 || chars.some((c) => !Object.hasOwn(GLYPHS, c))) return null;
  const rgba = rasterize(size, (x, y) => {
    const inside = chars.length === 1 ? inCircle(x, y, 0.5, 0.5, 0.5) : inRoundedSquare(x, y, 0.25);
    return inside ? RED : null;
  });
  const unit = Math.max(1, Math.floor(size / 8));
  const textWidth = chars.length * GLYPH_WIDTH * unit + (chars.length - 1) * unit;
  const left = Math.round((size - textWidth) / 2);
  const top = Math.round((size - GLYPH_HEIGHT * unit) / 2);
  chars.forEach((char, index) => {
    const x0 = left + index * (GLYPH_WIDTH + 1) * unit;
    for (let y = 0; y < GLYPH_HEIGHT * unit; y += 1) {
      const row = GLYPHS[char][Math.floor(y / unit)];
      for (let x = 0; x < GLYPH_WIDTH * unit; x += 1) {
        if (!(row & (1 << (GLYPH_WIDTH - 1 - Math.floor(x / unit))))) continue;
        rgba.set([...WHITE, 255], ((top + y) * size + x0 + x) * 4);
      }
    }
  });
  return rgba;
}

const CRC_TABLE = Array.from({ length: 256 }, (_, n) => {
  let c = n;
  for (let k = 0; k < 8; k += 1) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  return c >>> 0;
});

function crc32(buffer) {
  let c = 0xffffffff;
  for (const byte of buffer) c = CRC_TABLE[(c ^ byte) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

function chunk(type, data) {
  const head = Buffer.alloc(8);
  head.writeUInt32BE(data.length, 0);
  head.write(type, 4, 'latin1');
  const tail = Buffer.alloc(4);
  tail.writeUInt32BE(crc32(Buffer.concat([head.subarray(4), data])), 0);
  return Buffer.concat([head, data, tail]);
}

/* RGBA(줄마다 width × 4 바이트) → PNG */
export function encodePng(width, height, rgba) {
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width, 0);
  header.writeUInt32BE(height, 4);
  header.set([8, 6, 0, 0, 0], 8);
  const stride = width * 4;
  const raw = Buffer.alloc((stride + 1) * height);
  for (let y = 0; y < height; y += 1) rgba.copy(raw, y * (stride + 1) + 1, y * stride, (y + 1) * stride);
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', header),
    chunk('IDAT', deflateSync(raw)),
    chunk('IEND', Buffer.alloc(0)),
  ]);
}

export const appIconPng = (size, options) => encodePng(size, size, drawAppIcon(size, options));

export function badgePng(label, size = BADGE_SIZE) {
  const rgba = drawBadge(label, size);
  return rgba ? encodePng(size, size, rgba) : null;
}
