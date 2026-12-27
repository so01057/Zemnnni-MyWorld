import { test } from 'node:test';
import assert from 'node:assert/strict';
import { userStorageKey } from './userStorage.js';

const token = (payload) => `header.${Buffer.from(JSON.stringify(payload)).toString('base64url')}.signature`;

test('키 뒤에 토큰의 사용자를 붙여, 두 사람의 키가 다르다', () => {
  assert.equal(userStorageKey('investStealth', token({ sub: 'user-a' })), 'investStealth:user-a');
  assert.equal(userStorageKey('investStealth', token({ sub: 'user-b' })), 'investStealth:user-b');
  assert.equal(userStorageKey('investStealth', token({ sub: 7 })), 'investStealth:7');
});

test('사용자를 읽지 못하면 키가 없다', () => {
  for (const bad of ['', null, undefined, 'made-up', token({}), token({ sub: '' })]) {
    assert.equal(userStorageKey('investStealth', bad), null, String(bad));
  }
});
