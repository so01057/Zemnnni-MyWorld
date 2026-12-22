import { test } from 'node:test';
import assert from 'node:assert/strict';
import { clearFlash, peekFlash, setFlash } from './flash.js';

test('알림은 비울 때까지 같은 값을 읽고, 비우면 없다', () => {
  assert.equal(peekFlash(), null);
  setFlash('지웠어요.', '경고');
  assert.deepEqual(peekFlash(), { text: '지웠어요.', warning: '경고' });
  assert.deepEqual(peekFlash(), { text: '지웠어요.', warning: '경고' });
  clearFlash();
  assert.equal(peekFlash(), null);
  setFlash('지웠어요.');
  assert.deepEqual(peekFlash(), { text: '지웠어요.', warning: '' });
  setFlash('');
  assert.equal(peekFlash(), null);
});
