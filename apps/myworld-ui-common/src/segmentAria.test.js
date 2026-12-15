import { test } from 'node:test';
import assert from 'node:assert/strict';
import { SEGMENT_NAMES, groupAria, segmentAria } from './segmentAria.js';

const KEYS = ['y', 'mo', 'd', 'h', 'mi'];
const named = (key, extra = {}) => ({ 'aria-label': SEGMENT_NAMES[key], ...extra });

test('조각 5개는 연도·월·일·시·분으로 이름 붙는다', () => {
  assert.deepEqual(KEYS.map((key) => segmentAria(key)['aria-label']), ['연도', '월', '일', '시', '분']);
});

test('prop이 없으면 조각에 이름 말고는 속성을 붙이지 않는다', () => {
  for (const key of KEYS) assert.deepEqual(segmentAria(key), named(key));
  assert.deepEqual(segmentAria('y', { id: undefined, ariaInvalid: undefined, ariaDescribedBy: undefined }), named('y'));
});

test('id는 연도 조각에만 붙는다', () => {
  assert.deepEqual(segmentAria('y', { id: 'publishDate' }), named('y', { id: 'publishDate' }));
  for (const key of ['mo', 'd', 'h', 'mi']) assert.deepEqual(segmentAria(key, { id: 'publishDate' }), named(key));
});

test('aria-invalid와 aria-describedby는 모든 조각에 붙는다', () => {
  const props = { id: 'publishDate', ariaInvalid: 'true', ariaDescribedBy: 'publishDate-error' };
  assert.deepEqual(segmentAria('y', props), named('y', { id: 'publishDate', 'aria-invalid': 'true', 'aria-describedby': 'publishDate-error' }));
  for (const key of ['mo', 'd', 'h', 'mi']) {
    assert.deepEqual(segmentAria(key, props), named(key, { 'aria-invalid': 'true', 'aria-describedby': 'publishDate-error' }));
  }
});

test('aria-invalid는 true를 문자열로 바꾸고 false는 붙이지 않는다', () => {
  assert.deepEqual(segmentAria('d', { ariaInvalid: true }), named('d', { 'aria-invalid': 'true' }));
  assert.deepEqual(segmentAria('d', { ariaInvalid: false }), named('d'));
  assert.deepEqual(segmentAria('d', { ariaInvalid: 'false' }), named('d', { 'aria-invalid': 'false' }));
});

test('group: aria-labelledby만 받으면 그 이름의 group이 된다', () => {
  assert.deepEqual(groupAria({ ariaLabelledBy: 'publishDate-label' }), { role: 'group', 'aria-labelledby': 'publishDate-label' });
});

test('group: aria-label만 받으면 그 이름의 group이 된다', () => {
  assert.deepEqual(groupAria({ ariaLabel: '발행일' }), { role: 'group', 'aria-label': '발행일' });
});

test('group: 이름이 없으면 role도 이름도 붙이지 않는다', () => {
  assert.deepEqual(groupAria(), {});
  assert.deepEqual(groupAria({ ariaLabelledBy: undefined, ariaLabel: '' }), {});
});

test('group: 오류 속성은 group에 붙이지 않는다', () => {
  const attrs = groupAria({ ariaLabelledBy: 'x-label', ariaInvalid: 'true', ariaDescribedBy: 'x-error' });
  assert.equal(attrs['aria-invalid'], undefined);
  assert.equal(attrs['aria-describedby'], undefined);
});

test('names를 넘기면 그 이름이 조각 이름이 된다', () => {
  const names = { y: 'Year', mo: 'Month', d: 'Day', h: 'Hour', mi: 'Minute' };
  assert.deepEqual(KEYS.map((key) => segmentAria(key, { names })['aria-label']), ['Year', 'Month', 'Day', 'Hour', 'Minute']);
  assert.deepEqual(segmentAria('y', { id: 'publishDate', names }), { 'aria-label': 'Year', id: 'publishDate' });
});
