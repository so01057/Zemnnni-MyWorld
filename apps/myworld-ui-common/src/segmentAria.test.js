import { test } from 'node:test';
import assert from 'node:assert/strict';
import { segmentAria } from './segmentAria.js';

test('prop이 없으면 어느 조각에도 속성을 붙이지 않는다', () => {
  for (const key of ['y', 'mo', 'd', 'h', 'mi']) assert.deepEqual(segmentAria(key), {});
  assert.deepEqual(segmentAria('y', { id: undefined, ariaInvalid: undefined, ariaDescribedBy: undefined }), {});
});

test('id는 연도 조각에만 붙는다', () => {
  assert.deepEqual(segmentAria('y', { id: 'publishDate' }), { id: 'publishDate' });
  for (const key of ['mo', 'd', 'h', 'mi']) assert.deepEqual(segmentAria(key, { id: 'publishDate' }), {});
});

test('aria-invalid와 aria-describedby는 모든 조각에 붙는다', () => {
  const props = { id: 'publishDate', ariaInvalid: 'true', ariaDescribedBy: 'publishDate-error' };
  assert.deepEqual(segmentAria('y', props), { id: 'publishDate', 'aria-invalid': 'true', 'aria-describedby': 'publishDate-error' });
  for (const key of ['mo', 'd', 'h', 'mi']) {
    assert.deepEqual(segmentAria(key, props), { 'aria-invalid': 'true', 'aria-describedby': 'publishDate-error' });
  }
});

test('aria-invalid는 true를 문자열로 바꾸고 false는 붙이지 않는다', () => {
  assert.deepEqual(segmentAria('d', { ariaInvalid: true }), { 'aria-invalid': 'true' });
  assert.deepEqual(segmentAria('d', { ariaInvalid: false }), {});
  assert.deepEqual(segmentAria('d', { ariaInvalid: 'false' }), { 'aria-invalid': 'false' });
});
