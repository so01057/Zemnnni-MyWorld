import { test } from 'node:test';
import assert from 'node:assert/strict';
import { isDangerAction, isOutsidePress, moreMenuSections } from './moreMenu.js';

test('설정이 위, 구분선, 계정 동작이 아래', () => {
  assert.deepEqual(
    moreMenuSections({ hasDarkToggle: true, hasChildren: true, actionCount: 2 }),
    ['darkToggle', 'children', 'divider', 'actions'],
  );
  assert.deepEqual(
    moreMenuSections({ hasChildren: true, actionCount: 2 }),
    ['children', 'divider', 'actions'],
  );
});

test('moreChildren과 다크 모드 토글이 없으면 구분선 없이 계정 동작만', () => {
  assert.deepEqual(moreMenuSections({ actionCount: 2 }), ['actions']);
});

test('계정 동작이 없으면 구분선도 없다', () => {
  assert.deepEqual(moreMenuSections({ hasDarkToggle: true, hasChildren: true }), ['darkToggle', 'children']);
  assert.deepEqual(moreMenuSections(), []);
});

test('회원 탈퇴는 파괴적인 동작으로 보고, danger를 주면 그 값을 따른다', () => {
  assert.equal(isDangerAction({ key: 'withdraw', label: '회원 탈퇴' }), true);
  assert.equal(isDangerAction({ key: 'logout', label: '로그아웃' }), false);
  assert.equal(isDangerAction({ key: 'reset', label: '초기화', danger: true }), true);
  assert.equal(isDangerAction({ key: 'withdraw', label: '회원 탈퇴', danger: false }), false);
});

/* contains와 closest만 흉내 낸 가짜 요소. inside는 메뉴 안, modal은 aria-modal 대화상자나 바탕(data-modal-layer) 안 */
function fakeNode({ inside = false, modal = false } = {}) {
  return { inside, closest: (sel) => (modal && sel.includes('[aria-modal="true"]') && sel.includes('[data-modal-layer]') ? {} : null) };
}
const menu = { contains: (node) => node.inside };

test('메뉴 밖 일반 화면을 누르면 바깥 누름이다', () => {
  assert.equal(isOutsidePress(menu, fakeNode()), true);
});

test('메뉴 안을 누르면 바깥 누름이 아니다', () => {
  assert.equal(isOutsidePress(menu, fakeNode({ inside: true })), false);
});

test('포털된 모달의 ✕나 바탕을 누르면 뒤 메뉴를 닫지 않는다', () => {
  assert.equal(isOutsidePress(menu, fakeNode({ modal: true })), false);
});

test('메뉴나 대상이 없으면 바깥 누름으로 보지 않는다', () => {
  assert.equal(isOutsidePress(null, fakeNode()), false);
  assert.equal(isOutsidePress(menu, null), false);
});
