/**
 * @작성자 : zemnnni
 * @파일명 : themeMode
 * @작성일 : 2026-12-14
 * @설명 : 계정 단위 테마 설정(themeModeCd: SYSTEM|LIGHT|DARK)을 실제 화면 값(light|dark)으로 풀고
 *        <html>에 data-theme와 color-scheme을 붙이는 순수 로직. React와 CSS를 가져오지 않아
 *        node:test로 바로 시험한다. 화면 쪽 훅은 useThemePreference.js가 이것을 감싼다.
 */

export const THEME_MODES = ['SYSTEM', 'LIGHT', 'DARK'];
export const DEFAULT_THEME_MODE = 'SYSTEM';
export const THEME_STORAGE_KEY = 'mwThemeMode';
export const THEME_PREFERENCES_PATH = '/api/v1/users/me/preferences';
const DARK_QUERY = '(prefers-color-scheme: dark)';

export function normalizeThemeMode(value) {
  return THEME_MODES.includes(value) ? value : DEFAULT_THEME_MODE;
}

export function resolveThemeMode(mode, systemDark) {
  const normalized = normalizeThemeMode(mode);
  if (normalized === 'DARK') return 'dark';
  if (normalized === 'LIGHT') return 'light';
  return systemDark ? 'dark' : 'light';
}

export function applyResolvedTheme(resolved, root) {
  if (!root) return;
  root.setAttribute('data-theme', resolved);
  root.style.colorScheme = resolved;
}

/**
 * window.localStorage를 안전하게 꺼낸다. 브라우저가 사이트 저장소를 막으면(쿠키 전체 차단 등)
 * 게터 자체가 SecurityError를 던지므로, 그때는 null을 돌려 저장소 없이 동작하게 한다.
 */
export function getSafeLocalStorage(win = globalThis.window) {
  try {
    return win?.localStorage ?? null;
  } catch {
    return null;
  }
}

export function readCachedThemeMode(storage, key = THEME_STORAGE_KEY) {
  try {
    return normalizeThemeMode(storage?.getItem(key));
  } catch {
    return DEFAULT_THEME_MODE;
  }
}

export function writeCachedThemeMode(storage, mode, key = THEME_STORAGE_KEY) {
  try {
    storage?.setItem(key, mode);
  } catch { /* 저장소를 못 쓰면(사생활 보호 모드 등) 캐시 없이 동작한다 */ }
}

/* 저장 실패는 삼킨다. 화면에는 고른 값이 이미 적용돼 있고, 다음 로그인 때 서버 값으로 다시 맞춘다 */
export async function saveThemeMode(preferences, mode) {
  try {
    await preferences.save(normalizeThemeMode(mode));
    return true;
  } catch {
    return false;
  }
}

/**
 * 서버 설정을 읽고 쓰는 두 함수. api(createApiClient 결과)를 주면 그 클라이언트의 주소·토큰·401 재시도를
 * 그대로 쓰고, 없으면 gatewayUrl과 accessToken으로 직접 fetch한다(useAccentColor와 같은 방식).
 */
export function createPreferencesFetcher({ api, gatewayUrl = '', accessToken, fetchImpl } = {}) {
  if (api) {
    return {
      load: () => api.get(THEME_PREFERENCES_PATH),
      save: (mode) => api.put(THEME_PREFERENCES_PATH, { themeModeCd: mode }),
    };
  }
  const doFetch = fetchImpl || ((...args) => fetch(...args));
  const url = `${gatewayUrl}${THEME_PREFERENCES_PATH}`;
  return {
    load: async () => {
      const res = await doFetch(url, { headers: { Authorization: `Bearer ${accessToken}` } });
      if (!res.ok) throw new Error(`preferences ${res.status}`);
      const body = await res.json();
      return body && typeof body === 'object' && 'data' in body ? body.data : body;
    },
    save: async (mode) => {
      const res = await doFetch(url, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${accessToken}` },
        body: JSON.stringify({ themeModeCd: mode }),
      });
      if (!res.ok) throw new Error(`preferences ${res.status}`);
    },
  };
}

/**
 * 테마 상태 한 벌. 처음에는 캐시 값으로 바로 칠하고, watchSystem으로 시스템 설정 변화를 듣고, 서버 값이 오면 바꾼다.
 *
 * root       — 속성을 붙일 요소(보통 document.documentElement)
 * storage    — localStorage. 마지막 모드를 캐시한다
 * matchMedia — window.matchMedia. 없으면 시스템은 라이트로 본다
 */
export function createThemeModeController({ root, storage, matchMedia, storageKey = THEME_STORAGE_KEY } = {}) {
  const mql = typeof matchMedia === 'function' ? matchMedia(DARK_QUERY) : null;
  const listeners = new Set();
  const initialMode = readCachedThemeMode(storage, storageKey);
  let state = { mode: initialMode, resolved: resolveThemeMode(initialMode, Boolean(mql?.matches)) };
  applyResolvedTheme(state.resolved, root);

  const commit = (mode) => {
    const resolved = resolveThemeMode(mode, Boolean(mql?.matches));
    applyResolvedTheme(resolved, root);
    if (mode === state.mode && resolved === state.resolved) return;
    state = { mode, resolved };
    listeners.forEach((listener) => listener(state));
  };
  let localChanges = 0;

  return {
    getState: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    /* 성공한 값만 캐시한다. 실패면 이번 화면만 SYSTEM으로 두고 캐시는 마지막 성공 값을 지킨다.
       응답을 기다리는 사이 사용자가 직접 바꿨으면 그 값을 지킨다 */
    async syncFromServer(preferences) {
      const changesBefore = localChanges;
      let mode = DEFAULT_THEME_MODE;
      try {
        const data = await preferences.load();
        mode = normalizeThemeMode(data?.themeModeCd);
        writeCachedThemeMode(storage, mode, storageKey);
      } catch { /* 로그인 만료·네트워크 오류·서버 오류 모두 화면에는 알리지 않는다 */ }
      if (changesBefore !== localChanges) return state.mode;
      commit(mode);
      return mode;
    },
    setMode(mode, preferences) {
      const next = normalizeThemeMode(mode);
      localChanges += 1;
      writeCachedThemeMode(storage, next, storageKey);
      commit(next);
      return preferences ? saveThemeMode(preferences, next) : Promise.resolve(false);
    },
    /* 시스템 설정 변화를 듣기 시작한다. 돌려준 함수로 멈춘다 */
    watchSystem() {
      if (!mql?.addEventListener) return () => {};
      const onSystemChange = () => commit(state.mode);
      mql.addEventListener('change', onSystemChange);
      return () => mql.removeEventListener('change', onSystemChange);
    },
  };
}

/**
 * 앱 index.html <head>에 인라인으로 넣는 첫 칠하기 스크립트. 번들이 뜨기 전에 캐시 값으로
 * data-theme와 color-scheme을 붙여 첫 화면 깜빡임을 줄인다. 저장소가 막혀 캐시를 못 읽어도
 * prefers-color-scheme으로 칠한다.
 */
export function themeBootScript(storageKey = THEME_STORAGE_KEY) {
  const key = JSON.stringify(String(storageKey));
  return `(function(){var m=null;try{m=localStorage.getItem(${key});}catch(e){}try{var d=m==='DARK'||(m!=='LIGHT'&&window.matchMedia&&window.matchMedia('${DARK_QUERY}').matches);var t=d?'dark':'light';var r=document.documentElement;r.setAttribute('data-theme',t);r.style.colorScheme=t;}catch(e){}})();`;
}

export const THEME_BOOT_SCRIPT = themeBootScript();
