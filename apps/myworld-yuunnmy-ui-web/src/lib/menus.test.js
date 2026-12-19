import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  MENU_MAX_LINES, MENU_NAME_REQUIRED, cleanMenus, insertMenuLine, menuErrors, menuText, menusFromReview, removeMenuLine, sameMenus, setMenuLine, settleMenusError,
} from './menus.js';

test('서버 메뉴를 편집 줄로. 가격 null은 빈 글, 없으면 빈 줄 하나', () => {
  assert.deepEqual(menusFromReview([{ name: '지어낸 국수', price: '9,000원' }, { name: '지어낸 만두', price: null }]),
    [{ name: '지어낸 국수', price: '9,000원' }, { name: '지어낸 만두', price: '' }]);
  assert.deepEqual(menusFromReview([]), [{ name: '', price: '' }]);
  assert.deepEqual(menusFromReview(undefined), [{ name: '', price: '' }]);
});

test('Enter·줄 추가는 아래에 빈 줄, 20줄이면 그대로', () => {
  const lines = [{ name: 'a', price: '' }, { name: 'b', price: '' }];
  assert.deepEqual(insertMenuLine(lines, 0), { lines: [lines[0], { name: '', price: '' }, lines[1]], focus: 1 });
  assert.equal(insertMenuLine(lines).focus, 2);
  const full = Array.from({ length: MENU_MAX_LINES }, () => ({ name: 'x', price: '' }));
  assert.equal(insertMenuLine(full).focus, null);
  assert.equal(insertMenuLine(full).lines.length, MENU_MAX_LINES);
});

test('빼기: 마지막 한 줄은 비우기', () => {
  assert.deepEqual(removeMenuLine([{ name: 'a', price: '1' }], 0), { lines: [{ name: '', price: '' }], focus: 0 });
  assert.deepEqual(removeMenuLine([{ name: 'a', price: '' }, { name: 'b', price: '' }], 1), { lines: [{ name: 'a', price: '' }], focus: 0 });
  assert.deepEqual(setMenuLine([{ name: 'a', price: '' }], 0, 'price', '3,000원'), [{ name: 'a', price: '3,000원' }]);
});

test('보낼 값: 공백을 떼고 빈 줄은 빼고 빈 가격은 null', () => {
  assert.deepEqual(cleanMenus([{ name: ' 지어낸 국수 ', price: ' ' }, { name: '', price: '' }, { name: '만두', price: '5,000원 ' }]),
    [{ name: '지어낸 국수', price: null }, { name: '만두', price: '5,000원' }]);
  assert.equal(sameMenus([{ name: 'a ', price: '' }, { name: '', price: '' }], [{ name: 'a', price: '' }]), true);
  assert.equal(sameMenus([{ name: 'a', price: '1' }], [{ name: 'a', price: '' }]), false);
});

test('검사: 한 줄 이상, 이름 필수(가격만 있으면 그 줄), 이름 50자·가격 30자(코드 포인트)', () => {
  assert.equal(menuErrors([{ name: ' ', price: '' }]).menus, '시킨 메뉴를 한 줄 이상 적어 주세요.');
  assert.deepEqual(menuErrors([{ name: '국수', price: '' }]), {});
  assert.ok(menuErrors([{ name: '', price: '9,000원' }])['menus.0']);
  assert.deepEqual(menuErrors([{ name: '😀'.repeat(50), price: '😀'.repeat(30) }]), {});
  assert.ok(menuErrors([{ name: 'a'.repeat(51), price: '' }])['menus.0']);
  assert.ok(menuErrors([{ name: 'a', price: 'a'.repeat(31) }])['menuPrice.0']);
  assert.ok(menuErrors([{ name: 'a\tb', price: '' }])['menus.0']);
});

test('읽기 줄은 "이름 · 가격"', () => {
  assert.equal(menuText({ name: '국수', price: '9,000원' }), '국수 · 9,000원');
  assert.equal(menuText({ name: '국수', price: null }), '국수');
});

test('메뉴 이름을 적기 시작하면 전체 메뉴 안내만 풀고, 비었거나 가격만 있으면 그대로', () => {
  const errors = { menus: '시킨 메뉴를 한 줄 이상 적어 주세요.', title: '가게 이름', 'menuPrice.0': '가격은 30자까지예요.' };
  assert.deepEqual(settleMenusError(errors, [{ name: '가', price: '' }]), { title: '가게 이름', 'menuPrice.0': '가격은 30자까지예요.' });
  assert.equal(settleMenusError(errors, [{ name: '  ', price: '' }]), errors);
  assert.equal(settleMenusError(errors, [{ name: '', price: '9,000원' }]), errors);
  const none = { title: '가게 이름' };
  assert.equal(settleMenusError(none, [{ name: '가', price: '' }]), none);
  const blank = [{ name: '', price: '' }];
  assert.equal(menuErrors(blank).menus, '시킨 메뉴를 한 줄 이상 적어 주세요.');
});

test('가격만 적어 뜬 줄 안내는 그 줄 이름을 적으면 바로 풀린다(다른 줄·다른 안내는 그대로)', () => {
  const lines = [{ name: '', price: '9,000원' }, { name: '', price: '7,000원' }];
  const errors = menuErrors(lines);
  assert.equal(errors['menus.0'], MENU_NAME_REQUIRED);
  assert.equal(errors['menus.1'], MENU_NAME_REQUIRED);
  assert.equal(errors.menus, undefined);
  const typed = settleMenusError(errors, [{ name: '가', price: '9,000원' }, lines[1]]);
  assert.deepEqual(typed, { 'menus.1': MENU_NAME_REQUIRED });
  assert.equal(settleMenusError(errors, lines), errors);
  const long = { 'menus.0': '메뉴 이름은 50자까지예요.' };
  assert.equal(settleMenusError(long, [{ name: '가'.repeat(51), price: '' }]), long);
});
