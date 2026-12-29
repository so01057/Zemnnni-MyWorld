import { test } from 'node:test';
import assert from 'node:assert/strict';
import { INTERVAL_KEY, STEALTH_KEY, loadInterval, loadStealth, saveUserValue } from './userPrefs.js';
import { clearUserStorage } from '@myworld/ui-common/userStorage';

function fakeStorage(initial = {}) {
    const data = new Map(Object.entries(initial));
    return {
        data,
        getItem: (k) => data.get(k) ?? null,
        setItem: (k, v) => data.set(k, v),
        removeItem: (k) => data.delete(k),
    };
}

const userKey = (key, user) => `${key}:${user}`;

test('두 사람이 번갈아 들어와도 값이 섞이지 않고, 원래 주인에게는 남는다', () => {
    const storage = fakeStorage();
    const [a, b] = ['user-a', 'user-b'];
    saveUserValue(userKey(STEALTH_KEY, a), 'Y', storage);
    saveUserValue(userKey(INTERVAL_KEY, a), '30', storage);
    assert.equal(loadStealth(userKey(STEALTH_KEY, b), storage), false);
    assert.equal(loadInterval(userKey(INTERVAL_KEY, b), storage), 5);
    saveUserValue(userKey(INTERVAL_KEY, b), '10', storage);
    assert.equal(loadStealth(userKey(STEALTH_KEY, a), storage), true);
    assert.equal(loadInterval(userKey(INTERVAL_KEY, a), storage), 30);
});

test('몰컴 모드와 갱신 주기의 옛 값은 처음 온 사용자에게 한 번만 옮긴다', () => {
    const storage = fakeStorage({ [STEALTH_KEY]: 'Y', [INTERVAL_KEY]: '10' });
    assert.equal(loadStealth(userKey(STEALTH_KEY, 'user-a'), storage), true);
    assert.equal(loadInterval(userKey(INTERVAL_KEY, 'user-a'), storage), 10);
    assert.ok(!storage.data.has(STEALTH_KEY));
    assert.ok(!storage.data.has(INTERVAL_KEY));
    assert.equal(loadStealth(userKey(STEALTH_KEY, 'user-b'), storage), false);
    assert.equal(loadInterval(userKey(INTERVAL_KEY, 'user-b'), storage), 5);
});

test('사용자를 모르면 읽지도 쓰지도 않는다', () => {
    const storage = fakeStorage({ [STEALTH_KEY]: 'Y' });
    saveUserValue(null, 'Y', storage);
    assert.equal(loadStealth(null, storage), false);
    assert.equal(loadInterval(null, storage), 5);
    assert.deepEqual([...storage.data], [[STEALTH_KEY, 'Y']]);
});

test('저장소를 못 쓰는 브라우저: 예외 없이 기본값이고, 내 자리에 못 쓰면 옛 값을 지우지 않는다', () => {
    const blocked = { getItem() { throw new Error('x'); }, setItem() { throw new Error('x'); }, removeItem() { throw new Error('x'); } };
    for (const storage of [blocked, null]) {
        assert.equal(loadStealth(userKey(STEALTH_KEY, 'user-a'), storage), false);
        assert.equal(loadInterval(userKey(INTERVAL_KEY, 'user-a'), storage), 5);
        assert.doesNotThrow(() => saveUserValue(userKey(INTERVAL_KEY, 'user-a'), '10', storage));
    }
    const full = fakeStorage({ [STEALTH_KEY]: 'Y' });
    full.setItem = () => { throw new Error('quota'); };
    loadStealth(userKey(STEALTH_KEY, 'user-a'), full);
    assert.equal(full.data.get(STEALTH_KEY), 'Y');
});

/* 값을 지운 것은 페이지 끝까지 남으므로 이 파일의 다른 시험이 쓰지 않는 사용자로 본다 */
test('탈퇴해 지운 사용자의 키에는 다시 쓰지 않고, 옮기지 못한 옛 값도 지우지 않는다', () => {
    const storage = fakeStorage({ [STEALTH_KEY]: 'Y' });
    clearUserStorage('user-gone', {});
    saveUserValue(userKey(INTERVAL_KEY, 'user-gone'), '30', storage);
    loadStealth(userKey(STEALTH_KEY, 'user-gone'), storage);
    assert.deepEqual([...storage.data], [[STEALTH_KEY, 'Y']]);
    saveUserValue(userKey(INTERVAL_KEY, 'user-next'), '10', storage);
    assert.equal(storage.data.get(userKey(INTERVAL_KEY, 'user-next')), '10');
});
