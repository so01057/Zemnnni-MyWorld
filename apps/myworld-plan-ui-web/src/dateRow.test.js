import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

/* 시작·종료 칸은 화면 폭이 아니라 칸에 남은 자리로 줄이 바뀐다(글자 150% 이상에서 종료 칸이 창 밖으로 나갔다, #448) */
const css = readFileSync(new URL('./index.css', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');

test('나란한 칸은 자리가 모자라면 줄을 바꾸고, 칸의 최소 폭을 없애지 않는다', () => {
  assert.match(css, /\.form-row-inline \{[^}]*flex-wrap: wrap/);
  assert.match(css, /\.form-row-inline \.form-row \{ flex: 1; \}/);
  assert.doesNotMatch(css, /\.form-row-inline[^{}]*\{[^}]*min-width:\s*0/);
});

test('기프티콘 만료일 칸은 "비우기"를 덮지 않게 줄어든다', () => {
  assert.match(css, /\.gifticon-expiry-row \.myworld-segmented-date \{ min-width: 0; \}/);
});

test('기프티콘 만료일의 월 칸은 글자 크기를 따라 넓어진다', () => {
  const width = /\.gifticon-expiry-row \.myworld-seg:nth-of-type\(2\) \{ width: max\(30px, ([\d.]+)em\)/.exec(css);
  assert.ok(width, '월 칸의 폭을 읽지 못했다');
  /* 자리 글자 "MM"은 0.875em 크기로 그린다 */
  assert.ok(Number(width[1]) >= 1.7 * 0.875);
});
