/**
 * @작성자 : zemnnni
 * @파일명 : IconsTab
 * @작성일 : 2026-10-28
 * @설명 : 웹앱 아이콘 관리 탭 — 앱별로 아이콘 하나를 올리면 그 앱을 쓰는 모든 사용자에게 동일하게 적용된다
 */
import { useCallback, useEffect, useState } from 'react';
import { IconUploader, errorMessage } from '@myworld/ui-common';
import { GATEWAY_URL, ICON_APPS } from '../../constants.js';
import { appIconPath } from '../../api/adminApi.js';

export default function IconsTab({ adminApi, accessToken }) {
  const [iconStates, setIconStates] = useState({});
  const [uploaderApp, setUploaderApp] = useState(null);

  const fetchAppIcons = useCallback(async () => {
    const entries = await Promise.all(ICON_APPS.map(async ({ key }) => {
      try {
        return [key, await adminApi.getAppIcon(key)];
      } catch {
        return [key, { appKey: key, uploaded: false }];
      }
    }));
    setIconStates(Object.fromEntries(entries));
  }, [adminApi]);

  useEffect(() => { fetchAppIcons(); }, [fetchAppIcons]);

  const handleReset = async (appKey) => {
    if (!window.confirm('기본 아이콘으로 되돌리시겠습니까?')) return;
    try {
      await adminApi.resetAppIcon(appKey);
      fetchAppIcons();
    } catch (err) {
      alert(errorMessage(err, '삭제 중 오류가 발생했습니다.'));
    }
  };

  return (
    <>
      <div className="panel">
        <h3 className="panel-title">웹앱 아이콘 관리</h3>
        <p className="console-desc">
          여기서 앱별로 아이콘을 하나 설정하면, 사용자가 개별로 아이콘을 올리지 않아도 홈 화면 설치 시 이 아이콘이 적용됩니다.
        </p>
        <div className="icon-app-grid">
          {ICON_APPS.map(({ key, label }) => {
            const state = iconStates[key];
            return (
              <div key={key} className="panel health-panel">
                <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                  <div className="icon-app-preview">
                    {state?.uploaded ? (
                      <img src={state.iconUrl192} alt={`${label} 아이콘`} style={{ width: 48, height: 48, borderRadius: 10 }} />
                    ) : (
                      <span style={{ fontSize: '1.5rem' }}>🖼️</span>
                    )}
                  </div>
                  <div>
                    <p className="health-name">{label}</p>
                    <p className="health-desc">{state?.uploaded ? '커스텀 아이콘 적용 중' : '기본 아이콘 사용 중'}</p>
                  </div>
                </div>
                <div className="health-status-row">
                  <button className="btn-secondary" onClick={() => setUploaderApp(key)}>아이콘 변경</button>
                  {state?.uploaded && (
                    <button className="btn-secondary" onClick={() => handleReset(key)}>기본으로 되돌리기</button>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      </div>

      {uploaderApp && (
        <IconUploader
          gatewayUrl={GATEWAY_URL}
          accessToken={accessToken}
          appKey={uploaderApp}
          apiUrl={`${GATEWAY_URL}${appIconPath(uploaderApp)}`}
          title={`${ICON_APPS.find((a) => a.key === uploaderApp)?.label ?? ''} 전역 아이콘 설정`}
          onClose={() => { setUploaderApp(null); fetchAppIcons(); }}
        />
      )}
    </>
  );
}
