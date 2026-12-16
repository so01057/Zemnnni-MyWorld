import test from 'node:test';
import assert from 'node:assert/strict';
import { dropdownPlacement } from './dropdownPlacement.js';

/* 패널이 화면 안(좌우 여백 12px)에 들어오는지 본다 */
function edges(anchorRight, { right, width }) {
  const panelRight = anchorRight - right;
  return { left: panelRight - width, right: panelRight };
}

test('넓은 화면에서는 버튼 오른쪽 끝에 맞춘다', () => {
  const placed = dropdownPlacement({ anchorRight: 1200, viewportWidth: 1280, preferredWidth: 320 });
  assert.deepEqual(placed, { right: 0, width: 320 });
});

test('320px 화면에서 버튼이 가운데쯤이면 왼쪽이 넘치지 않게 왼쪽 끝을 12px에 맞춘다', () => {
  const placed = dropdownPlacement({ anchorRight: 200, viewportWidth: 320, preferredWidth: 320 });
  assert.equal(placed.width, 296);
  assert.deepEqual(edges(200, placed), { left: 12, right: 308 });
  assert.equal(placed.right, -108);
});

test('버튼이 화면 오른쪽 끝에 붙어 있으면 오른쪽 여백 12px을 남긴다', () => {
  const placed = dropdownPlacement({ anchorRight: 320, viewportWidth: 320, preferredWidth: 320 });
  assert.deepEqual(edges(320, placed), { left: 12, right: 308 });
});

test('화면이 넉넉하면 폭은 그대로 두고 오른쪽 정렬을 지킨다', () => {
  const placed = dropdownPlacement({ anchorRight: 500, viewportWidth: 768, preferredWidth: 320 });
  assert.deepEqual(placed, { right: 0, width: 320 });
  assert.deepEqual(edges(500, placed), { left: 180, right: 500 });
});

test('확대해 보이는 화면이 옮겨져 있으면(visualViewport.offsetLeft) 그 화면 기준으로 맞춘다', () => {
  const placed = dropdownPlacement({ anchorRight: 260, viewportLeft: 100, viewportWidth: 320, preferredWidth: 320 });
  assert.deepEqual(edges(260, placed), { left: 112, right: 408 });
});

test('폭이 여백보다 좁아도 음수 폭을 주지 않는다', () => {
  assert.equal(dropdownPlacement({ anchorRight: 10, viewportWidth: 20, preferredWidth: 320 }).width, 0);
});
