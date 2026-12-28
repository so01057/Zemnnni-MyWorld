/**
 * @작성자 : zemnnni
 * @파일명 : usePlanSettings
 * @작성일 : 2026-12-28
 * @설명 : 개인화 설정(pl_user_settings) 훅. 읽기, 저장 차례, 되돌리기는 settingsStore.js가, 떠날 때 보내기는 settingsLeave.js가 맡고 여기서는 화면 상태와 잇는다.
 *        옵션 패널은 저장이 끝나기 전에 닫힐 수 있어, 실패는 패널 안이 아니라 화면 위에 뜨는 공통 toast(onSaveFailed)로 알린다.
 *        url은 떠날 때 직접 보낼 PUT /settings의 온전한 주소다.
 */
import { useEffect, useMemo, useState } from 'react';
import { UNKNOWN_SETTINGS } from './planSettings.js';
import { putOnLeave, watchLeave } from './settingsLeave.js';
import { createSettingsStore } from './settingsStore.js';

export function usePlanSettings({ api, accessToken, url, onSaveFailed }) {
  const [settings, setSettings] = useState({ ...UNKNOWN_SETTINGS, unread: false });
  const store = useMemo(() => createSettingsStore({ api, onChange: setSettings, onSaveFailed }), [api, onSaveFailed]);

  useEffect(() => {
    if (!accessToken) return undefined;
    store.load();
    const unwatch = watchLeave(store, (body, signal) => putOnLeave({ url, token: accessToken, body, signal }));
    return () => {
      unwatch();
      store.stop();
    };
  }, [accessToken, store, url]);

  return { settings, changeSetting: store.change, saveSettings: store.save };
}
