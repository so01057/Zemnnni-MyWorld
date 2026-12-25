import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { localStorageOrNull, readStored, readStoredInt, readStoredJson, writeStored } from './safeStorage.js';

/* Chrome에서 쿠키를 전부 막으면 window.localStorage 게터가 이 예외를 던진다 */
function blockedWindow() {
    const win = {};
    Object.defineProperty(win, 'localStorage', {
        get() {
            const error = new Error("Failed to read the 'localStorage' property from 'Window': Access is denied for this document.");
            error.name = 'SecurityError';
            throw error;
        },
    });
    return win;
}

/* 게터는 되는데 읽기·쓰기가 예외를 던지는 저장소(용량 초과, 사생활 모드 등) */
const throwingStorage = {
    getItem() { throw new Error('denied'); },
    setItem() { throw new Error('quota'); },
};

function fakeStorage(initial = {}) {
    const data = { ...initial };
    return { data, getItem: (key) => (key in data ? data[key] : null), setItem: (key, value) => { data[key] = String(value); } };
}

test('저장소 게터가 예외를 던지면 null을 돌려준다', () => {
    assert.equal(localStorageOrNull(blockedWindow()), null);
    assert.equal(localStorageOrNull(undefined), null);
    assert.equal(localStorageOrNull({ localStorage: null }), null);
});

test('저장소를 쓸 수 있으면 그대로 돌려준다', () => {
    const storage = fakeStorage();
    assert.equal(localStorageOrNull({ localStorage: storage }), storage);
});

test('저장소를 못 쓰면 읽기는 값이 없는 것으로 본다', () => {
    const blocked = localStorageOrNull(blockedWindow());
    assert.equal(readStored('investStealth', blocked), null);
    assert.equal(readStored('investStealth', throwingStorage), null);
    assert.equal(readStoredInt('investInterval', 5, blocked), 5);
    assert.equal(readStoredInt('investInterval', 5, throwingStorage), 5);
    assert.deepEqual(readStoredJson('investDividend', {}, blocked), {});
    assert.deepEqual(readStoredJson('investDividend', {}, throwingStorage), {});
});

test('저장소를 못 쓰면 쓰기는 예외 없이 건너뛴다', () => {
    assert.doesNotThrow(() => writeStored('investStealth', 'Y', localStorageOrNull(blockedWindow())));
    assert.doesNotThrow(() => writeStored('investStealth', 'Y', throwingStorage));
});

test('저장소를 쓸 수 있으면 전과 같이 읽고 쓴다', () => {
    const storage = fakeStorage({ investInterval: '10', investStealth: 'Y', investDividend: '{"A":{"dps":"1"}}' });
    assert.equal(readStored('investStealth', storage), 'Y');
    assert.equal(readStoredInt('investInterval', 5, storage), 10);
    assert.equal(readStoredInt('investInterval', 5, fakeStorage({ investInterval: '0' })), 0);
    assert.deepEqual(readStoredJson('investDividend', {}, storage), { A: { dps: '1' } });
    writeStored('investInterval', '30', storage);
    assert.equal(storage.data.investInterval, '30');
});

test('깨진 값은 기본값으로 읽는다', () => {
    const storage = fakeStorage({ investInterval: 'abc', investDividend: '{broken' });
    assert.equal(readStoredInt('investInterval', 5, storage), 5);
    assert.deepEqual(readStoredJson('investDividend', {}, storage), {});
    assert.deepEqual(readStoredJson('investDividend', {}, fakeStorage({ investDividend: 'null' })), {});
});

test('화면 코드는 localStorage를 직접 부르지 않는다', () => {
    const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
    assert.doesNotMatch(app, /\b(localStorage|sessionStorage)\b/);
});
