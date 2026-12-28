/**
 * @작성자 : zemnnni
 * @파일명 : usePlanSettings
 * @작성일 : 2026-12-28
 * @설명 : 개인화 설정(pl_user_settings) 훅. 읽기, 저장 차례, 되돌리기는 settingsStore.js가 맡고 여기서는 화면 상태와 실패 안내(toast)를 잇는다.
 *        옵션 패널은 저장이 끝나기 전에 닫힐 수 있어, 패널 안이 아니라 화면 위에 뜨는 공통 toast로 알린다.
 */
import { useEffect, useMemo, useState } from 'react';
import { showToast } from '@myworld/ui-common';
import { UNKNOWN_SETTINGS } from './planSettings.js';
import { createSettingsStore } from './settingsStore.js';

export function usePlanSettings(api, accessToken) {
  const [settings, setSettings] = useState({ ...UNKNOWN_SETTINGS, unread: false });
  const store = useMemo(() => createSettingsStore({ api, onChange: setSettings, onSaveFailed: showToast }), [api]);

  useEffect(() => {
    if (!accessToken) return undefined;
    store.load();
    return store.stop;
  }, [accessToken, store]);

  return { settings, changeSetting: store.change, saveSettings: store.save };
}
