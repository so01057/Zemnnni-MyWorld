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

/* 배당을 아직 넣지 않은 줄 */
const EMPTY_DIVIDEND = { dps: '', frequency: 'QUARTERLY' };

/* 고친 칸(edits, { 줄: { 칸: 값 } })만 rows에 합친 새 값. 다른 줄과 그 줄의 다른 칸은 그대로다 */
export function mergeDividendEdits(rows, edits) {
    const next = { ...rows };
    Object.entries(edits).forEach(([row, fields]) => { next[row] = { ...EMPTY_DIVIDEND, ...next[row], ...fields }; });
    return next;
}

/*
 * 고친 칸을 내 자리에 쓴다. 쓰기 바로 앞에 내 자리를 다시 읽어 합치므로, 화면(shown)이 모르는 줄이나 옛 값으로 알고 있는
 * 줄을 덮지 않는다. 칸을 비운 것도 줄을 빼지 않고 빈 값으로 남긴다. { rows: 화면에 보일 값, saved: 썼는지 }
 */
export function saveDividendEdits(userKey, shown, edits, storage = localStorageOrNull()) {
    const rows = mergeDividendEdits({ ...shown, ...loadDividends(userKey, storage) }, edits);
    return { rows, saved: !!userKey && writeStored(userKey, JSON.stringify(rows), storage) };
}

export function saveUserValue(userKey, value, storage = localStorageOrNull()) {
    if (userKey) writeStored(userKey, value, storage);
}

/* 직접 입력 종목의 keyId는 `MANUAL:<계좌 이름>`이다(서버 dashboard.ManualKeyID) */
const MANUAL_KEY = '_MANUAL:';

/*
 * 옛 배당 값(키 investDividend, 줄은 `<종목코드>_<keyId>`)에서 내 줄만 내 자리로 옮긴다. 내 줄은 내 키 목록에 있는
 * keyId의 것(myKeyIds)과, 종목코드와 계좌 이름이 모두 내 직접 입력 보유 종목과 맞는 것(myManualRows)이다.
 * 남의 줄은 옛 키에 남아 그 사람이 로그인하면 옮겨진다. 내 자리에 이미 있는 줄은 덮지 않고 옛 키에도 그대로 둔다.
 * 직접 넣은 값이라, 내 자리를 다시 읽어 옮긴 줄이 모두 있을 때만 옛 키에서 뺀다. 옮긴 것이 있으면 합친 값을, 없으면
 * null을 돌려준다. null은 "내 값이 없다"가 아니다(다른 탭이 먼저 옮겼을 수 있다). 부르는 쪽은 내 자리를 다시 읽는다
 */
export function claimDividends(userKey, myKeyIds, myManualRows = [], storage = localStorageOrNull()) {
    if (!userKey) return null;
    const old = readStoredJson(DIVIDEND_KEY, null, storage);
    if (!old) return null;
    const ids = new Set(myKeyIds);
    const manualRows = new Set(myManualRows);
    const current = loadDividends(userKey, storage);
    const moved = {};
    const rest = {};
    Object.entries(old).forEach(([row, value]) => {
        const at = row.indexOf('_');
        const mine = manualRows.has(row) || (at >= 0 && ids.has(row.slice(at + 1)));
        (mine && !(row in current) ? moved : rest)[row] = value;
    });
    if (Object.keys(moved).length === 0) return null;
    const merged = { ...current, ...moved };
    writeStored(userKey, JSON.stringify(merged), storage);
    const kept = loadDividends(userKey, storage);
    if (Object.entries(moved).every(([row, value]) => JSON.stringify(kept[row]) === JSON.stringify(value))) {
        if (Object.keys(rest).length > 0) writeStored(DIVIDEND_KEY, JSON.stringify(rest), storage);
        else {
            try {
                storage?.removeItem(DIVIDEND_KEY);
            } catch { /* 남아도 내 자리의 값이 먼저라 다시 옮기지 않는다 */ }
        }
    }
    return merged;
}

/*
 * 내 줄을 가려 옮긴다. 옛 값에 직접 입력 줄이 있으면 직접 입력 보유 종목을 먼저 읽는다.
 * 읽기가 실패하면 오류를 그대로 던지고 아무것도 옮기거나 지우지 않는다(다음에 다시 한다)
 */
export async function claimOwnDividends(userKey, myKeyIds, listManualHoldings, storage = localStorageOrNull()) {
    if (!userKey) return null;
    const old = readStoredJson(DIVIDEND_KEY, null, storage);
    if (!old) return null;
    let manualRows = [];
    if (Object.keys(old).some((row) => row.includes(MANUAL_KEY))) {
        const holdings = (await listManualHoldings()) ?? [];
        manualRows = holdings.map((h) => `${h.stockCode}${MANUAL_KEY}${h.accountLabel}`);
    }
    return claimDividends(userKey, myKeyIds, manualRows, storage);
}
