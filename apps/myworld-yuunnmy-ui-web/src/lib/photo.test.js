import { test } from 'node:test';
import assert from 'node:assert/strict';
import { isHeifType, previewState } from './photo.js';

test('HEIC·HEIF type을 대소문자·매개변수와 상관없이 알아본다', () => {
  assert.equal(isHeifType('image/heic'), true);
  assert.equal(isHeifType('IMAGE/HEIF'), true);
  assert.equal(isHeifType('image/heic; charset=binary'), true);
  assert.equal(isHeifType('image/png'), false);
  assert.equal(isHeifType(''), false);
  assert.equal(isHeifType(undefined), false);
});

test('받는 중·그림·HEIC·실패를 가른다', () => {
  assert.equal(previewState({ src: null, failed: false }), 'loading');
  assert.equal(previewState({ src: null, failed: true }), 'failed');
  assert.equal(previewState({ src: 'blob:x', type: 'image/png' }), 'image');
  assert.equal(previewState({ src: 'blob:x', type: 'image/heic' }), 'heic');
  assert.equal(previewState({ src: 'blob:x', type: 'image/heic', decodeFailed: true }), 'heic');
  assert.equal(previewState({ src: 'blob:x', type: 'image/jpeg', decodeFailed: true }), 'failed');
  assert.equal(previewState({ src: 'blob:x', type: '', decodeFailed: true }), 'failed');
});
