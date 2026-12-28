/**
 * @작성자 : zemnnni
 * @파일명 : userPrefs
 * @작성일 : 2026-12-27
 * @설명 : 이 브라우저에 남기는 invest 값을 사용자마다 나눈다(T-107). 키는 ui-common userStorageKey가 만든 것을 받고,
 *        키가 null(사용자를 모름)이면 읽지도 쓰지도 않는다.
 */
import { localStorageOrNull, readStored, readStoredInt, writeStored } from './safeStorage.js';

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

export function saveUserValue(userKey, value, storage = localStorageOrNull()) {
    if (userKey) writeStored(userKey, value, storage);
}
