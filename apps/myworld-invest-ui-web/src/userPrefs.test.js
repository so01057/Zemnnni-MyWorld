import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
    DIVIDEND_KEY, INTERVAL_KEY, STEALTH_KEY, claimDividends, claimOwnDividends, loadDividends, loadInterval, loadStealth, saveDividendEdits, saveUserValue,
} from './userPrefs.js';

function fakeStorage(initial = {}) {
    const data = new Map(Object.entries(initial));
    return {
        data,
        getItem: (k) => data.get(k) ?? null,
        setItem: (k, v) => data.set(k, v),
        removeItem: (k) => data.delete(k),
    };
}

const ENTRY_A = { dps: '100', frequency: 'QUARTERLY' };
const ENTRY_B = { dps: '2', frequency: 'MONTHLY' };
const OLD = JSON.stringify({ '000001_key-a': ENTRY_A, FAKE_key_b: ENTRY_B });
const userKey = (key, user) => `${key}:${user}`;

test('두 사람이 번갈아 들어와도 값이 섞이지 않고, 원래 주인에게는 남는다', () => {
    const storage = fakeStorage();
    const [a, b] = ['user-a', 'user-b'];
    saveUserValue(userKey(STEALTH_KEY, a), 'Y', storage);
    saveUserValue(userKey(INTERVAL_KEY, a), '30', storage);
    saveUserValue(userKey(DIVIDEND_KEY, a), JSON.stringify({ '000001_key-a': ENTRY_A }), storage);
    assert.equal(loadStealth(userKey(STEALTH_KEY, b), storage), false);
    assert.equal(loadInterval(userKey(INTERVAL_KEY, b), storage), 5);
    assert.deepEqual(loadDividends(userKey(DIVIDEND_KEY, b), storage), {});
    saveUserValue(userKey(INTERVAL_KEY, b), '10', storage);
    assert.equal(loadStealth(userKey(STEALTH_KEY, a), storage), true);
    assert.equal(loadInterval(userKey(INTERVAL_KEY, a), storage), 30);
    assert.deepEqual(loadDividends(userKey(DIVIDEND_KEY, a), storage), { '000001_key-a': ENTRY_A });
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

test('옛 배당 값은 내 keyId의 줄만 옮기고 옛 키에서 뺀다. 남의 줄은 남아 그 사람에게 옮겨진다', () => {
    const storage = fakeStorage({ [DIVIDEND_KEY]: OLD });
    const [a, b] = [userKey(DIVIDEND_KEY, 'user-a'), userKey(DIVIDEND_KEY, 'user-b')];
    assert.deepEqual(claimDividends(a, ['key-a'], [], storage), { '000001_key-a': ENTRY_A });
    assert.deepEqual(loadDividends(a, storage), { '000001_key-a': ENTRY_A });
    assert.deepEqual(JSON.parse(storage.data.get(DIVIDEND_KEY)), { FAKE_key_b: ENTRY_B });
    assert.deepEqual(claimDividends(b, ['key_b'], [], storage), { FAKE_key_b: ENTRY_B });
    assert.ok(!storage.data.has(DIVIDEND_KEY));
    assert.deepEqual(loadDividends(a, storage), { '000001_key-a': ENTRY_A });
});

test('내 자리에 이미 값이 있으면 옛 값으로 덮지 않고, 옮기지 않은 줄은 옛 키에 남는다', async () => {
    const a = userKey(DIVIDEND_KEY, 'user-a');
    const mine = JSON.stringify({ '000001_key-a': ENTRY_B, '000001_MANUAL:지어낸 일반': ENTRY_B });
    const old = JSON.stringify({ '000001_key-a': ENTRY_A, '000001_MANUAL:지어낸 일반': ENTRY_A });
    const storage = fakeStorage({ [DIVIDEND_KEY]: old, [a]: mine });
    const holdings = async () => [{ stockCode: '000001', accountLabel: '지어낸 일반' }];
    assert.equal(await claimOwnDividends(a, ['key-a'], holdings, storage), null);
    assert.equal(storage.data.get(a), mine);
    assert.equal(storage.data.get(DIVIDEND_KEY), old);
});

test('직접 입력 줄은 종목코드와 계좌 이름이 모두 맞을 때만 옮긴다', async () => {
    const a = userKey(DIVIDEND_KEY, 'user-a');
    const storage = fakeStorage({ [DIVIDEND_KEY]: JSON.stringify({
        '000001_MANUAL:지어낸 일반': ENTRY_A,
        '000002_MANUAL:지어낸 일반': ENTRY_B,
        '000001_MANUAL:지어낸 연금': ENTRY_B,
        'FAKE_MANUAL:지어낸 일반_2': ENTRY_B,
    }) });
    const holdings = async () => [{ stockCode: '000001', accountLabel: '지어낸 일반' }, { stockCode: 'FAKE', accountLabel: '지어낸 일반' }];
    assert.deepEqual(await claimOwnDividends(a, [], holdings, storage), { '000001_MANUAL:지어낸 일반': ENTRY_A });
    assert.deepEqual(Object.keys(JSON.parse(storage.data.get(DIVIDEND_KEY))),
        ['000002_MANUAL:지어낸 일반', '000001_MANUAL:지어낸 연금', 'FAKE_MANUAL:지어낸 일반_2']);
});

test('직접 입력 종목을 읽지 못하면 아무것도 옮기거나 지우지 않는다', async () => {
    const a = userKey(DIVIDEND_KEY, 'user-a');
    const old = JSON.stringify({ '000001_key-a': ENTRY_A, '000001_MANUAL:지어낸 일반': ENTRY_B });
    const storage = fakeStorage({ [DIVIDEND_KEY]: old });
    const failing = async () => { throw new Error('made up'); };
    await assert.rejects(claimOwnDividends(a, ['key-a'], failing, storage));
    assert.deepEqual([...storage.data], [[DIVIDEND_KEY, old]]);
});

test('옛 값에 직접 입력 줄이 없으면 직접 입력 종목을 읽지 않는다', async () => {
    const storage = fakeStorage({ [DIVIDEND_KEY]: OLD });
    let reads = 0;
    await claimOwnDividends(userKey(DIVIDEND_KEY, 'user-a'), ['key-a'], async () => { reads += 1; return []; }, storage);
    assert.equal(reads, 0);
});

test('키 목록을 받지 못했거나 사용자를 모르면 옛 배당 값을 건드리지 않는다', () => {
    const storage = fakeStorage({ [DIVIDEND_KEY]: OLD });
    assert.equal(claimDividends(userKey(DIVIDEND_KEY, 'user-a'), [], [], storage), null);
    assert.equal(claimDividends(null, ['key-a'], [], storage), null);
    assert.deepEqual(loadDividends(null, storage), {});
    saveUserValue(null, 'Y', storage);
    assert.equal(loadStealth(null, storage), false);
    assert.equal(loadInterval(null, storage), 5);
    assert.deepEqual([...storage.data], [[DIVIDEND_KEY, OLD]]);
});

test('저장소를 못 쓰는 브라우저: 예외 없이 기본값이고, 내 자리에 못 쓰면 옛 값을 지우지 않는다', () => {
    const blocked = { getItem() { throw new Error('x'); }, setItem() { throw new Error('x'); }, removeItem() { throw new Error('x'); } };
    const key = userKey(DIVIDEND_KEY, 'user-a');
    for (const storage of [blocked, null]) {
        assert.equal(loadStealth(userKey(STEALTH_KEY, 'user-a'), storage), false);
        assert.equal(loadInterval(userKey(INTERVAL_KEY, 'user-a'), storage), 5);
        assert.deepEqual(loadDividends(key, storage), {});
        assert.equal(claimDividends(key, ['key-a'], [], storage), null);
        assert.doesNotThrow(() => saveUserValue(key, '{}', storage));
    }
    const full = fakeStorage({ [DIVIDEND_KEY]: OLD, [STEALTH_KEY]: 'Y' });
    full.setItem = () => { throw new Error('quota'); };
    assert.deepEqual(claimDividends(key, ['key-a'], [], full), { '000001_key-a': ENTRY_A });
    loadStealth(userKey(STEALTH_KEY, 'user-a'), full);
    assert.equal(full.data.get(DIVIDEND_KEY), OLD);
    assert.equal(full.data.get(STEALTH_KEY), 'Y');
});

test('옛 줄이 모두 내 것이어도, 내 자리에 남은 것을 확인하지 못하면 옛 키를 지우지 않는다', () => {
    const key = userKey(DIVIDEND_KEY, 'user-a');
    const old = JSON.stringify({ '000001_key-a': ENTRY_A, '000002_key-a': ENTRY_B });
    const throwing = fakeStorage({ [DIVIDEND_KEY]: old });
    throwing.setItem = () => { throw new Error('quota'); };
    const silent = fakeStorage({ [DIVIDEND_KEY]: old });
    silent.setItem = () => {};
    for (const storage of [throwing, silent]) {
        assert.deepEqual(claimDividends(key, ['key-a'], [], storage), JSON.parse(old));
        assert.deepEqual([...storage.data], [[DIVIDEND_KEY, old]]);
    }
});

test('고친 칸을 저장할 때 화면에 보이던 옛 값이 저장된 값을 덮지 않는다', () => {
    const key = userKey(DIVIDEND_KEY, 'user-a');
    const storage = fakeStorage({ [key]: JSON.stringify({ '000001_key-a': ENTRY_B, '000002_key-a': ENTRY_B }) });
    const shown = { '000001_key-a': ENTRY_A, '000002_key-a': ENTRY_A };
    const { rows } = saveDividendEdits(key, shown, { '000001_key-a': { dps: '7' } }, storage);
    const expected = { '000001_key-a': { ...ENTRY_B, dps: '7' }, '000002_key-a': ENTRY_B };
    assert.deepEqual(rows, expected);
    assert.deepEqual(loadDividends(key, storage), expected);
});
