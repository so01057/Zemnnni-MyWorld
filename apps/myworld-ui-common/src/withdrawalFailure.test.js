import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ApiError } from './api/client.js';
import { withdrawalFailure } from './withdrawalFailure.js';

test('AUTH050: 남은 시간을 분으로 올려 말하고, 비밀번호는 지우되 틀린 칸으로 보이지 않는다', () => {
  const paused = (retryAfter) => withdrawalFailure(new ApiError({ status: 429, code: 'AUTH050', detail: '지어낸 서버 문구', retryAfter }));
  assert.deepEqual(paused(61), { message: '비밀번호를 여러 번 틀려 지금은 확인할 수 없어요. 2분 뒤 다시 시도해 주세요.', rejected: false, clearPassword: true });
  assert.match(paused(60).message, / 1분 뒤 /);
  assert.match(paused(1).message, / 1분 뒤 /);
  for (const unknown of [null, undefined, 0]) assert.match(paused(unknown).message, /없어요\. 잠시 뒤 다시/, String(unknown));
});

test('AUTH048: 서버 글을 그대로 보이고 입력칸은 틀린 칸으로 보이지 않는다', () => {
  const detail = '지금은 처리할 수 없어요. 잠시 뒤 다시 시도해 주세요.';
  assert.deepEqual(withdrawalFailure(new ApiError({ status: 503, code: 'AUTH048', detail })), { message: detail, rejected: false, clearPassword: false });
});

test('연결 끊김, 다른 5xx, 코드 없는 429: 글은 전과 같고 입력칸은 틀린 칸으로 보이지 않는다', () => {
  for (const status of [500, 502, 503, 504, 429]) {
    assert.deepEqual(withdrawalFailure(new ApiError({ status })), { message: '탈퇴하지 못했습니다.', rejected: false, clearPassword: false }, String(status));
  }
  assert.deepEqual(withdrawalFailure(new ApiError({ status: 500, code: 'MADE002', detail: '지어낸 서버 문구' })), { message: '지어낸 서버 문구', rejected: false, clearPassword: false });
  assert.deepEqual(withdrawalFailure(new TypeError('Failed to fetch')), { message: '서버에 연결할 수 없습니다.', rejected: false, clearPassword: false });
});

test('서버가 넣은 값을 거절한 실패는 전과 같다: 서버 글이나 기본 글이고 입력칸을 틀린 칸으로 보인다', () => {
  assert.deepEqual(withdrawalFailure(new ApiError({ status: 401, code: 'MADE001', detail: '지어낸 서버 문구' })), { message: '지어낸 서버 문구', rejected: true, clearPassword: false });
  assert.deepEqual(withdrawalFailure(new ApiError({ status: 400 })), { message: '탈퇴하지 못했습니다.', rejected: true, clearPassword: false });
});
