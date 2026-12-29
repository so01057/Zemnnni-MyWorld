import { test } from 'node:test';
import assert from 'node:assert/strict';
import { clearUserStorage, isClearedUserKey, userStorageKey } from './userStorage.js';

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

/* 저장소 흉내. 값은 모두 지어낸 것이다 */
function memoryStorage(initial) {
  const data = new Map(Object.entries(initial));
  return {
    data,
    get length() { return data.size; },
    key: (i) => [...data.keys()][i] ?? null,
    removeItem: (key) => { data.delete(key); },
  };
}

const MINE = { 'investDividend:user-a': '1', 'investStealth:user-a': 'Y', 'yuunnmy:feedback:r1:user-a': '글' };
const OTHERS = {
  'investDividend:user-b': '2',
  /* 내 id로 끝나지만 다른 사용자다 */
  'investStealth:other-user-a': 'N',
  /* 사용자 id가 없는 키: 기기 설정과 나누기 전의 값 */
  mwThemeMode: 'DARK',
  investDividend: '3',
  'user-a': '4',
};

test('두 저장소에서 내 값만 지운다', () => {
  const win = { localStorage: memoryStorage({ ...MINE, ...OTHERS }), sessionStorage: memoryStorage({ ...MINE, ...OTHERS }) };
  clearUserStorage('user-a', win);
  for (const storage of [win.localStorage, win.sessionStorage]) {
    assert.deepEqual(Object.fromEntries(storage.data), OTHERS);
  }
  assert.equal(isClearedUserKey('investDividend:user-a'), true);
  assert.equal(isClearedUserKey('investDividend:user-b'), false);
  assert.equal(isClearedUserKey('investStealth:other-user-a'), false);
  assert.equal(isClearedUserKey('investDividend'), false);
  assert.equal(isClearedUserKey(null), false);
});

test('사용자를 모르면 아무것도 지우지 않는다', () => {
  for (const unknown of ['', null, undefined]) {
    const win = { localStorage: memoryStorage({ ...MINE, 'k:null': '1', 'k:undefined': '2', 'k:': '3' }) };
    clearUserStorage(unknown, win);
    assert.equal(win.localStorage.data.size, 6, String(unknown));
  }
});

test('저장소를 못 써도 던지지 않고, 쓸 수 있는 저장소는 지운다', () => {
  const win = {
    get localStorage() { throw new Error('SecurityError'); },
    sessionStorage: memoryStorage({ ...MINE }),
  };
  clearUserStorage('user-c', win);
  clearUserStorage('user-a', win);
  assert.equal(win.sessionStorage.data.size, 0);
  assert.doesNotThrow(() => clearUserStorage('user-a', undefined));
  assert.doesNotThrow(() => clearUserStorage('user-a', { localStorage: null }));
});
