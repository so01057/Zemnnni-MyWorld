import { test } from 'node:test';
import assert from 'node:assert/strict';
import { errorText } from './messages.js';

test('errorText: 서버 안내는 그대로, 연결 실패와 그 밖은 고정 문구', () => {
  assert.equal(errorText({ detail: '대상을 찾을 수 없습니다.' }), '대상을 찾을 수 없습니다.');
  assert.equal(errorText(new TypeError('Failed to fetch')), '서버에 연결할 수 없어요.');
  assert.equal(errorText({ status: 500 }), '잠시 뒤 다시 해 주세요.');
  assert.equal(errorText(undefined), '잠시 뒤 다시 해 주세요.');
});
