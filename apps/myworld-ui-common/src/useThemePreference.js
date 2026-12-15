import { useCallback, useEffect, useMemo, useState } from 'react';
import { createPreferencesFetcher, createThemeModeController, getSafeLocalStorage, THEME_STORAGE_KEY } from './themeMode.js';
import './themeTokens.css';

/**
 * @파일명 : useThemePreference
 * @설명 : 계정 단위 테마 설정(GET/PUT /api/v1/users/me/preferences의 themeModeCd)을 읽고 바꾼다.
 *         <html>에는 늘 실제 값 data-theme="light|dark"와 color-scheme을 붙인다. SYSTEM이면
 *         prefers-color-scheme을 따르고 시스템 설정이 바뀌면 바로 따라간다.
 *         로그인 전(accessToken 없음)에는 마지막 캐시 값(없으면 SYSTEM)으로, 서버 호출이 실패하거나
 *         필드가 없으면 SYSTEM으로 동작하며 오류를 화면에 띄우지 않는다. 브라우저가 저장소를 막으면
 *         캐시 없이 SYSTEM으로 시작한다.
 *
 * @param options.accessToken 지금 토큰. 비어 있으면 서버를 부르지 않는다
 * @param options.api         createApiClient 결과(선택). 주면 그 클라이언트로 부른다
 * @param options.gatewayUrl  api가 없을 때 직접 fetch할 게이트웨이 주소
 * @returns { mode: 'SYSTEM'|'LIGHT'|'DARK', resolved: 'light'|'dark', setMode }
 */
export function useThemePreference({ accessToken, api, gatewayUrl = '', storageKey = THEME_STORAGE_KEY } = {}) {
  const [controller] = useState(() => createThemeModeController({
    root: document.documentElement,
    storage: getSafeLocalStorage(window),
    matchMedia: window.matchMedia?.bind(window),
    storageKey,
  }));
  const [state, setState] = useState(controller.getState);

  useEffect(() => {
    const unsubscribe = controller.subscribe(setState);
    setState(controller.getState());
    return unsubscribe;
  }, [controller]);

  useEffect(() => controller.watchSystem(), [controller]);

  const preferences = useMemo(
    () => (accessToken ? createPreferencesFetcher({ api, gatewayUrl, accessToken }) : null),
    [accessToken, api, gatewayUrl],
  );

  useEffect(() => {
    if (preferences) controller.syncFromServer(preferences);
  }, [controller, preferences]);

  const setMode = useCallback((mode) => controller.setMode(mode, preferences), [controller, preferences]);

  return { mode: state.mode, resolved: state.resolved, setMode };
}
