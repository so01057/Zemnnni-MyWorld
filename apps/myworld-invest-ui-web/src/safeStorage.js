/* 브라우저 저장소(localStorage)를 안전하게 읽고 쓴다.
   쿠키를 전부 막은 브라우저는 window.localStorage를 읽는 것만으로 SecurityError를 던진다. 화면이 첫 렌더에서
   그 예외를 맞으면 통째로 빈 화면이 된다. 못 쓰면 값이 없는 것으로 보고(읽기는 null, 쓰기는 건너뜀) 계속 그린다 */
import { isClearedUserKey } from '@myworld/ui-common/userStorage';

export function localStorageOrNull(win = globalThis.window) {
    try {
        return win?.localStorage ?? null;
    } catch {
        return null;
    }
}

export function readStored(key, storage = localStorageOrNull()) {
    try {
        return storage?.getItem(key) ?? null;
    } catch {
        return null;
    }
}

/* 썼으면 true. 탈퇴해 지운 사용자의 값은 늦게 온 답이 있어도 다시 쓰지 않는다 */
export function writeStored(key, value, storage = localStorageOrNull()) {
    if (isClearedUserKey(key)) return false;
    try {
        storage?.setItem(key, value);
        return !!storage;
    } catch { /* 저장소를 못 쓰면 이 화면에서만 기억한다 */
        return false;
    }
}

/* 저장된 JSON 객체를 읽는다. 없거나 깨졌으면 fallback */
export function readStoredJson(key, fallback, storage = localStorageOrNull()) {
    try {
        const parsed = JSON.parse(readStored(key, storage) ?? 'null');
        return parsed && typeof parsed === 'object' ? parsed : fallback;
    } catch {
        return fallback;
    }
}

/* 저장된 정수를 읽는다. 없거나 숫자가 아니면 fallback */
export function readStoredInt(key, fallback, storage = localStorageOrNull()) {
    const parsed = parseInt(readStored(key, storage) ?? '', 10);
    return Number.isFinite(parsed) ? parsed : fallback;
}
