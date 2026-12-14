import { test } from 'node:test';
import assert from 'node:assert/strict';
import { initialListState, LIST_ERROR_NOTICE, listReducer, NOT_FOUND_NOTICE, postFailure } from './loadState.js';

const describe = () => '서버 오류';

test('없는 글(404)은 오류가 아닌 안내와 목록 버튼이다', () => {
  const s = postFailure({ status: 404 }, describe);
  assert.equal(s.notFound, true);
  assert.equal(s.title, '글을 찾을 수 없어요');
  assert.equal(s.body, '주소가 바뀌었거나 삭제된 글이에요.');
  assert.equal(s.action, '글 목록 보기');
});

test('404가 아닌 오류는 부르는 쪽 설명을 쓰고 목록 버튼은 그대로다', () => {
  const s = postFailure({ status: 500 }, describe);
  assert.equal(s.notFound, false);
  assert.equal(s.body, '서버 오류');
  assert.equal(s.action, NOT_FOUND_NOTICE.action);
});

test('목록을 못 불러오면 failed, 다시 시도하면 attempt 가 올라 다시 부른다', () => {
  const failed = listReducer(listReducer(initialListState, { type: 'request' }), { type: 'failed' });
  assert.equal(failed.failed, true);
  assert.equal(failed.loading, false);
  assert.equal(LIST_ERROR_NOTICE.action, '다시 시도');

  const retried = listReducer(failed, { type: 'retry' });
  assert.equal(retried.failed, false);
  assert.equal(retried.loading, true);
  assert.equal(retried.attempt, failed.attempt + 1);
});

test('다시 시도가 성공하면 목록을 새로 채운다', () => {
  const page = { page: 0, hasNext: false, items: [{ slug: 'a' }] };
  const s = listReducer({ ...initialListState, failed: true, items: [{ slug: 'old' }] }, { type: 'loaded', page });
  assert.deepEqual(s.items, [{ slug: 'a' }]);
  assert.equal(s.failed, false);
});

test('더 보기는 뒤에 붙인다', () => {
  const first = listReducer(initialListState, { type: 'loaded', page: { page: 0, hasNext: true, items: [{ slug: 'a' }] } });
  const next = listReducer(first, { type: 'loaded', append: true, page: { page: 1, hasNext: false, items: [{ slug: 'b' }] } });
  assert.deepEqual(next.items.map((p) => p.slug), ['a', 'b']);
  assert.equal(next.page.page, 1);
});
