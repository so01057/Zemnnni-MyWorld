/**
 * @작성자 : zemnnni
 * @파일명 : usePlanSettings
 * @작성일 : 2026-12-28
 * @설명 : 개인화 설정(pl_user_settings) 훅. 읽기, 저장 차례, 되돌리기는 settingsStore.js가, 보내기는 settingsLeave.js가 맡고 여기서는 화면 상태와 로그인에 잇는다.
 *        옵션 패널은 저장이 끝나기 전에 닫힐 수 있어, 실패는 패널 안이 아니라 화면 위에 뜨는 공통 toast(onSaveFailed)로 알린다.
 *        저장소는 사람(userId)마다 새로 만든다. 로그아웃했거나 사람이 바뀐 뒤에는 앞사람의 저장소가 읽거나 보내지 않고 화면도 바꾸지 않는다.
 *        url은 직접 보낼 PATCH /settings의 온전한 주소다.
 */
import { useEffect, useMemo, useRef, useState } from 'react';
import { UNKNOWN_SETTINGS, readSettings, settingsPayload } from './planSettings.js';
import { limited, patchSettings, watchLeave } from './settingsLeave.js';
import { createSettingsStore } from './settingsStore.js';

export function usePlanSettings({ api, accessToken, userId, url, onSaveFailed }) {
  const [settings, setSettings] = useState({ ...UNKNOWN_SETTINGS, unread: false });
  const session = useRef(null);
  session.current = { accessToken, userId };

  const store = useMemo(() => {
    const isMine = () => Boolean(session.current.accessToken) && session.current.userId === userId;
    const request = async (call) => {
      if (!isMine()) throw Object.assign(new Error('로그인이 끝나 설정을 저장하지 못했습니다.'), { status: 401 });
      return readSettings(await limited(call));
    };
    const patch = async (body, signal) => {
      try {
        return await patchSettings({ url, token: session.current.accessToken, body, signal });
      } catch (error) {
        if (error.status !== 401 || !isMine()) throw error;
        /* 토큰이 만료됐으면 저장되지 않은 것이니, 토큰을 다시 받아 보내는 공용 클라이언트에 맡긴다 */
        return api('/settings', { method: 'PATCH', body, signal });
      }
    };
    return createSettingsStore({
      read: () => request((signal) => api('/settings', { signal })),
      send: (edit) => request((signal) => patch(JSON.stringify(settingsPayload(edit)), signal)),
      onChange: (next) => { if (session.current.userId === userId) setSettings(next); },
      onSaveFailed,
    });
  }, [api, onSaveFailed, url, userId]);

  useEffect(() => {
    if (!accessToken) return undefined;
    store.load();
    const unwatch = watchLeave(store);
    return () => {
      unwatch();
      store.stop();
    };
  }, [accessToken, store]);

  return { settings, changeSetting: store.change, saveSettings: store.save };
}
