import { useState, useEffect, useCallback } from 'react';
import { DEFAULT_ACCENT_COLOR } from './theme.js';

/**
 * 테마 포인트 컬러 상태 - myworld-auth의 UserPreference.accentColor(전역, 4개 앱 공용 API)와
 * 동기화한다. 로그인 시 서버 값을 가져와 로컬 캐시(빠른 첫 렌더용)를 덮어쓰고,
 * 변경 시에는 로컬을 먼저 갱신한 뒤 서버에 반영한다(통신 실패해도 로컬 설정은 유지).
 *
 * storageKey는 앱마다 달라야 한다(예: 'planAccentColor', 'investAccentColor') - 로그인 전
 * 첫 렌더에 쓸 로컬 캐시가 앱끼리 서로 덮어쓰지 않도록.
 */
export function useAccentColor(gatewayUrl, accessToken, storageKey) {
  const [accentColor, setAccentColor] = useState(() => localStorage.getItem(storageKey) || DEFAULT_ACCENT_COLOR);

  useEffect(() => {
    if (!accessToken) return;
    fetch(`${gatewayUrl}/api/v1/users/me/preferences`, {
      headers: { Authorization: `Bearer ${accessToken}` },
    })
      .then((res) => (res.ok ? res.json() : null))
      .then((json) => {
        if (json?.data?.accentColor) {
          setAccentColor(json.data.accentColor);
          localStorage.setItem(storageKey, json.data.accentColor);
        }
      })
      .catch(() => { /* 통신 실패 시 로컬 캐시 유지 */ });
  }, [accessToken, gatewayUrl, storageKey]);

  const changeAccentColor = useCallback((color) => {
    setAccentColor(color);
    localStorage.setItem(storageKey, color);
    if (!accessToken) return;
    fetch(`${gatewayUrl}/api/v1/users/me/preferences`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${accessToken}` },
      body: JSON.stringify({ accentColor: color }),
    }).catch(() => { /* 통신 실패 시 로컬 설정만 유지 */ });
  }, [accessToken, gatewayUrl, storageKey]);

  return [accentColor, changeAccentColor];
}
