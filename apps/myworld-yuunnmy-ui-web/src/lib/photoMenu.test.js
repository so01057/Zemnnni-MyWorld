import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  NO_MENU, clearedPhotoCount, photoMenuBody, photoMenuOptions, photoMenuSavedText, photoMenuTag, photoMenuValue, photosAfterMenus,
} from './photoMenu.js';

const menus = [{ name: '지어낸 해물짬뽕탕', price: '15,000원' }, { name: '지어낸 짬뽕', price: null }];

test('고르기 목록은 AI가 판단, 시킨 메뉴, 메뉴 아님 순서다', () => {
  assert.deepEqual(photoMenuOptions(menus), [
    { value: '', label: 'AI가 판단' },
    { value: '지어낸 해물짬뽕탕', label: '지어낸 해물짬뽕탕' },
    { value: '지어낸 짬뽕', label: '지어낸 짬뽕' },
    { value: NO_MENU, label: '메뉴 아님(가게·분위기)' },
  ]);
});

test('메뉴가 없거나 빈 이름·같은 이름은 목록에 한 번만', () => {
  assert.deepEqual(photoMenuOptions(null).map((o) => o.value), ['', NO_MENU]);
  assert.deepEqual(photoMenuOptions([{ name: ' 지어낸 국수 ' }, { name: '' }, { name: '지어낸 국수' }]).map((o) => o.value), ['', '지어낸 국수', NO_MENU]);
});

test('지금 값이 목록에 없으면 끝에 그대로 둔다', () => {
  const values = photoMenuOptions(menus, '지어낸 옛 메뉴').map((o) => o.value);
  assert.equal(values.at(-1), '지어낸 옛 메뉴');
  assert.equal(photoMenuOptions(menus, NO_MENU).length, 4);
  assert.equal(photoMenuOptions(menus, '지어낸 짬뽕').length, 4);
});

test('select 값과 PATCH 본문', () => {
  assert.equal(photoMenuValue({ menu: null }), '');
  assert.equal(photoMenuValue({}), '');
  assert.equal(photoMenuValue({ menu: NO_MENU }), NO_MENU);
  assert.deepEqual(photoMenuBody(''), { menu: null });
  assert.deepEqual(photoMenuBody(NO_MENU), { menu: NO_MENU });
  assert.deepEqual(photoMenuBody('지어낸 짬뽕'), { menu: '지어낸 짬뽕' });
  assert.equal('caption' in photoMenuBody('지어낸 짬뽕'), false);
});

test('메뉴를 고치면 빠진 이름을 고른 사진만 AI가 판단으로, 메뉴 아님은 그대로', () => {
  const photos = [
    { photoId: 'p1', menu: '지어낸 해물짬뽕탕' },
    { photoId: 'p2', menu: '지어낸 짬뽕' },
    { photoId: 'p3', menu: NO_MENU },
    { photoId: 'p4', menu: null },
  ];
  const next = photosAfterMenus(photos, [{ name: '지어낸 해물짬뽕탕' }, { name: '지어낸 탕수육' }]);
  assert.deepEqual(next.map((p) => p.menu), ['지어낸 해물짬뽕탕', null, NO_MENU, null]);
  assert.equal(next[0], photos[0]);
  assert.equal(clearedPhotoCount(photos, next), 1);
  assert.equal(clearedPhotoCount(photos, photos), 0);
});

test('짧은 이름이 긴 이름 안에 들어 있어도 글자까지 같아야 남는다', () => {
  const next = photosAfterMenus([{ photoId: 'p1', menu: '지어낸 짬뽕' }], [{ name: '지어낸 짬뽕탕' }]);
  assert.equal(next[0].menu, null);
});

test('사진이 없으면 빈 목록', () => {
  assert.deepEqual(photosAfterMenus(undefined, menus), []);
});

test('초안 보기 표시: 지정한 메뉴, 메뉴 아님, 없으면 null', () => {
  assert.equal(photoMenuTag({ menu: '지어낸 해물짬뽕탕' }), '메뉴: 지어낸 해물짬뽕탕(지정)');
  assert.equal(photoMenuTag({ menu: NO_MENU }), '메뉴 아님(지정)');
  assert.equal(photoMenuTag({ menu: null }), null);
  assert.equal(photoMenuTag(undefined), null);
});

test('고른 뒤 알림 한 줄', () => {
  assert.equal(photoMenuSavedText(0, '지어낸 짬뽕'), '1번째 사진 메뉴를 "지어낸 짬뽕"(으)로 정했어요.');
  assert.equal(photoMenuSavedText(1, NO_MENU), '2번째 사진 메뉴를 "메뉴 아님"(으)로 정했어요.');
  assert.equal(photoMenuSavedText(2, ''), '3번째 사진 메뉴를 "AI가 판단"(으)로 정했어요.');
});
