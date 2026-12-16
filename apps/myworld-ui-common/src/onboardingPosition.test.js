import test from 'node:test';
import assert from 'node:assert/strict';
import { readViewport, tooltipPosition, tooltipWidth } from './onboardingPosition.js';

const screen = (width, height) => ({ left: 0, top: 0, width, height });

test('좁은 화면은 좌우 12px만 남기고, 넓은 화면은 300px', () => {
  assert.equal(tooltipWidth(320), 296);
  assert.equal(tooltipWidth(375), 351);
  assert.equal(tooltipWidth(1280), 300);
  assert.equal(tooltipWidth(500), 300);
  assert.equal(tooltipWidth(10), 0);
});

/* plan 투어 대상처럼 화면 오른쪽 끝(새 일정 +, 캘린더 옵션 메뉴), 가운데, 왼쪽, 화면 전체(달력)에 걸친 대상 */
const targets = (w) => [
  { top: 60, left: w - 60, width: 60, height: 60 },
  { top: 200, left: w - 180, width: 170, height: 52 },
  { top: 100, left: w / 2 - 40, width: 80, height: 50 },
  { top: 52, left: 4, width: 140, height: 60 },
  { top: 110, left: -8, width: w + 16, height: 420 },
  { top: 500, left: w - 70, width: 60, height: 60 },
];

for (const [w, h] of [[320, 568], [375, 667], [1280, 800]]) {
  test(`${w}x${h}: 모든 대상에서 말풍선이 화면 좌우·위아래 12px 안에 들어온다`, () => {
    for (const rect of targets(w)) {
      const { top, left, width } = tooltipPosition(rect, screen(w, h), 190);
      assert.ok(left >= 12, `left ${left}`);
      assert.ok(left + width <= w - 12, `right ${left + width} > ${w - 12}`);
      assert.ok(top >= 12, `top ${top}`);
      assert.ok(top + 190 <= h - 12, `bottom ${top + 190}`);
    }
  });
}

test('넓은 화면에서는 대상 왼쪽에 맞추고, 오른쪽 끝 대상이면 화면 안으로 당긴다', () => {
  assert.equal(tooltipPosition({ top: 100, left: 400, width: 80, height: 40 }, screen(1280, 800)).left, 400);
  assert.equal(tooltipPosition({ top: 100, left: 1220, width: 60, height: 40 }, screen(1280, 800)).left, 1280 - 300 - 12);
});

test('아래가 좁으면 위에 두고, 아니면 아래에 둔다', () => {
  const below = tooltipPosition({ top: 100, left: 20, width: 80, height: 40 }, screen(375, 667), 190);
  assert.equal(below.top, 152);
  const above = tooltipPosition({ top: 520, left: 20, width: 80, height: 60 }, screen(375, 667), 190);
  assert.equal(above.top, 520 - 12 - 190);
});

test('실제 높이를 주면 그 높이로 화면 아래 여백을 지킨다', () => {
  const { top } = tooltipPosition({ top: 110, left: -8, width: 336, height: 420 }, screen(320, 568), 230);
  assert.ok(top + 230 <= 568 - 12);
});

test('visualViewport가 밀려 있으면(확대) 보이는 영역 안에 둔다', () => {
  const vv = { left: 100, top: 50, width: 200, height: 300 };
  const { top, left, width } = tooltipPosition({ top: 80, left: 260, width: 30, height: 30 }, vv, 120);
  assert.ok(left >= 112 && left + width <= 288);
  assert.ok(top >= 62 && top + 120 <= 338);
});

test('visualViewport가 있으면 그것을, 없으면 innerWidth/innerHeight를 읽는다', () => {
  assert.deepEqual(
    readViewport({ visualViewport: { offsetLeft: 3, offsetTop: 4, width: 300, height: 500 }, innerWidth: 320, innerHeight: 568 }),
    { left: 3, top: 4, width: 300, height: 500 },
  );
  assert.deepEqual(readViewport({ innerWidth: 320, innerHeight: 568 }), { left: 0, top: 0, width: 320, height: 568 });
});
