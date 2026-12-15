import test from 'node:test';
import assert from 'node:assert/strict';
import { isDrawableImageSrc } from './imageSrc.js';

test('https 주소와 data 주소는 그린다', () => {
  assert.equal(isDrawableImageSrc('https://example.invalid/x.png'), true);
  assert.equal(isDrawableImageSrc('data:image/png;base64,AAAA'), true);
});

test('상대 경로, /로 시작하는 경로, 빈 값은 그리지 않는다', () => {
  assert.equal(isDrawableImageSrc('./a.png'), false);
  assert.equal(isDrawableImageSrc('a.png'), false);
  assert.equal(isDrawableImageSrc('/a.png'), false);
  assert.equal(isDrawableImageSrc(''), false);
  assert.equal(isDrawableImageSrc(undefined), false);
});

test('http 주소는 그리지 않는다', () => {
  assert.equal(isDrawableImageSrc('http://example.invalid/x.png'), false);
});
