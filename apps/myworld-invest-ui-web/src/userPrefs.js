/**
 * @작성자 : zemnnni
 * @파일명 : userPrefs
 * @작성일 : 2026-12-27
 * @설명 : 이 브라우저에 남기는 invest 값을 사용자마다 나눈다(T-107). 키는 ui-common userStorageKey가 만든 것을 받고,
 *        키가 null(사용자를 모름)이면 읽지도 쓰지도 않는다.
 */
import { localStorageOrNull, readStored, readStoredInt, readStoredJson, writeStored } from './safeStorage.js';

export const DIVIDEND_KEY = 'investDividend';
export const STEALTH_KEY = 'investStealth';
export const INTERVAL_KEY = 'investInterval';
export const DEFAULT_INTERVAL = 5;

/* 사용자를 나누기 전의 값을 지금 사용자에게 처음 한 번 옮긴다. 이미 제 값이 있으면 옛 값은 버린다 */
function adoptOld(oldKey, userKey, storage) {
    const old = readStored(oldKey, storage);
    if (old === null) return;
    if (readStored(userKey, storage) === null && !writeStored(userKey, old, storage)) return;
    try {
        storage?.removeItem(oldKey);
    } catch { /* 못 지우면 다음에 다시 한다 */ }
}

export function loadStealth(userKey, storage = localStorageOrNull()) {
    if (!userKey) return false;
    adoptOld(STEALTH_KEY, userKey, storage);
    return readStored(userKey, storage) === 'Y';
}

export function loadInterval(userKey, storage = localStorageOrNull()) {
    if (!userKey) return DEFAULT_INTERVAL;
    adoptOld(INTERVAL_KEY, userKey, storage);
    return readStoredInt(userKey, DEFAULT_INTERVAL, storage);
}

export function loadDividends(userKey, storage = localStorageOrNull()) {
    return userKey ? readStoredJson(userKey, {}, storage) : {};
}

export function saveUserValue(userKey, value, storage = localStorageOrNull()) {
    if (userKey) writeStored(userKey, value, storage);
}

/*
 * 옛 배당 값(키 investDividend, 줄은 `<종목코드>_<keyId>`)에서 내 keyId의 줄만 내 자리로 옮긴다. 남의 줄은 옛 키에 남아
 * 그 사람이 로그인하면 옮겨진다. 직접 넣은 값이라, 내 자리에 쓰지 못하면 옛 키를 건드리지 않는다.
 * 옮길 것이 있으면 합친 값을, 없으면 null을 돌려준다. 같은 줄이 이미 내 자리에 있으면 내 자리의 값이 남는다
 */
export function claimDividends(userKey, myKeyIds, storage = localStorageOrNull()) {
    if (!userKey) return null;
    const old = readStoredJson(DIVIDEND_KEY, null, storage);
    if (!old) return null;
    const ids = new Set(myKeyIds);
    const mine = {};
    const rest = {};
    Object.entries(old).forEach(([row, value]) => {
        const at = row.indexOf('_');
        (at >= 0 && ids.has(row.slice(at + 1)) ? mine : rest)[row] = value;
    });
    if (Object.keys(mine).length === 0) return null;
    const merged = { ...mine, ...loadDividends(userKey, storage) };
    if (writeStored(userKey, JSON.stringify(merged), storage)) {
        if (Object.keys(rest).length > 0) writeStored(DIVIDEND_KEY, JSON.stringify(rest), storage);
        else {
            try {
                storage?.removeItem(DIVIDEND_KEY);
            } catch { /* 남아도 다음에 같은 값을 다시 합칠 뿐이다 */ }
        }
    }
    return merged;
}
