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

/* WebKit 대체 글꼴의 "YYYY"는 자리 글자 크기(0.875em)의 2.68배다. 글자 200%, 폭 721px 이상에서 1.2px 잘렸다(#506) */
test('넓은 폭에서 기프티콘 만료일의 연도 칸은 "YYYY"보다 좁아지지 않는다', () => {
  const width = /@media \(min-width: 721px\) \{ \.gifticon-expiry-row \.myworld-seg--year \{ min-width: ([\d.]+)em; \} \}/.exec(css);
  assert.ok(width, '연도 칸의 최소 폭을 읽지 못했다');
  assert.ok(Number(width[1]) >= 2.68 * 0.875);
  assert.ok(Number(width[1]) * 14.4 <= 42, '글자 100%에서는 걸리지 않는다');
});

/*
 * 폭 360px 휴대폰에서 올리기 창의 만료일 줄은 222px이고 "비우기"는 대체 글꼴에서 62px까지 된다.
 * 날짜 칸의 바탕 폭과 틈이 160px을 넘으면 "비우기"가 아래 줄로 내려가 창이 길어진다(#506에서 158px로 올렸다가 되돌렸다).
 */
test('글자 100%, 폭 360px에서 기프티콘 만료일과 "비우기"는 한 줄에 놓인다', () => {
  const basis = /\.gifticon-expiry-row > :has\(> \.react-datepicker__input-container\) \{ flex: 1 0 ([^;]+);/.exec(css)?.[1];
  const gap = /\.gifticon-expiry-row \{[^}]*[; ]gap: (\d+)px;/.exec(css)?.[1];
  assert.ok(basis && gap, '만료일 줄의 바탕 폭이나 틈을 읽지 못했다');
  const px = (rem) => {
    const fixed = /^(\d+)px$/.exec(basis);
    if (fixed) return Number(fixed[1]);
    const m = /^clamp\((\d+)px, (\d+)px \+ ([\d.]+)rem, (\d+)px\)$/.exec(basis);
    assert.ok(m, `바탕 폭을 읽지 못했다: ${basis}`);
    return Math.min(Math.max(Number(m[1]), Number(m[2]) + Number(m[3]) * rem), Number(m[4]));
  };
  assert.ok(px(16) + Number(gap) <= 222 - 62, `바탕 폭 ${px(16)}px + 틈 ${gap}px`);
  /* 글자를 키운 기기(150%부터)에서는 만료일 숫자가 잘리지 않게 158px보다 좁아지지 않는다 */
  assert.ok(px(24) >= 158 && px(32) >= 158);
});

/* 기프티콘·앨범 칸은 마지막 조각이 달력 단추에 붙어 있다. ui-common이 조각을 단추의 넓힌 누를 곳보다 위에 쌓은 것을 앱이 풀면,
   조각의 끝을 눌렀을 때 달력이 열리고 두 번 누르면 날짜가 바뀐다(#523) */
test('날짜 조각과 달력 단추를 쌓는 순서는 앱이 바꾸지 않는다', () => {
  const touching = [...css.matchAll(/([^{}]*\.myworld-seg[^{}]*)\{([^{}]*)\}/g)];
  assert.ok(touching.length > 0);
  for (const [, selector, body] of touching) assert.doesNotMatch(body, /(?:^|[;\s])(?:position|z-index|pointer-events|isolation)\s*:/, selector.trim());
});
