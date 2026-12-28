/**
 * @작성자 : zemnnni
 * @파일명 : usePlanSettings
 * @작성일 : 2026-12-28
 * @설명 : 개인화 설정(pl_user_settings) 훅. 읽기, 저장 차례, 되돌리기는 settingsStore.js가, 떠날 때는 settingsLeave.js가 맡고 여기서는 화면 상태와 로그인에 잇는다.
 *        옵션 패널은 저장이 끝나기 전에 닫힐 수 있어, 실패는 패널 안이 아니라 화면 위에 뜨는 공통 toast(onSaveFailed)로 알린다.
 *        저장소는 사람(userId)마다 새로 만든다. 로그아웃했거나 사람이 바뀐 뒤에는 앞사람의 저장소가 읽거나 보내지 않고 화면도 바꾸지 않는다.
 *        저장은 처음 보낼 때, 토큰을 다시 받은 뒤, 떠날 때 모두 공용 클라이언트로 keepalive를 켜서 보낸다. 부르는 즉시 요청이 나간다.
 */
import { useEffect, useMemo, useRef, useState } from 'react';
import { UNKNOWN_SETTINGS, readSettings, settingsPayload } from './planSettings.js';
import { limited, watchLeave } from './settingsLeave.js';
import { createSettingsStore } from './settingsStore.js';

export function usePlanSettings({ api, accessToken, userId, onSaveFailed }) {
  const [settings, setSettings] = useState({ ...UNKNOWN_SETTINGS, unread: false, known: false });
  const session = useRef(null);
  session.current = { accessToken, userId };

  const store = useMemo(() => {
    const isMine = () => Boolean(session.current.accessToken) && session.current.userId === userId;
    const request = async (options, limitMs) => {
      if (!isMine()) throw Object.assign(new Error('로그인이 끝나 설정을 저장하지 못했어요.'), { status: 401 });
      return readSettings(await limited((signal) => api('/settings', { ...options, signal }), limitMs));
    };
    return createSettingsStore({
      read: (limitMs) => request({}, limitMs),
      send: (edit) => request({ method: 'PATCH', body: JSON.stringify(settingsPayload(edit)), keepalive: true }),
      onChange: (next) => { if (session.current.userId === userId) setSettings(next); },
      onSaveFailed,
    });
  }, [api, onSaveFailed, userId]);

  useEffect(() => {
    if (!accessToken) return undefined;
    /* 새 토큰을 받았는데 확인되지 않은 바꿈이 있으면 바로 보낸다. 늦게 401을 받은 저장은 토큰을 한 번 더 받으러 가므로, 그사이 떠나면 사라질 수 있다 */
    store.leave();
    store.load();
    const unwatch = watchLeave(store);
    return () => {
      unwatch();
      store.stop();
    };
  }, [accessToken, store]);

  return { settings, changeSetting: store.change, saveSettings: store.save };
}
