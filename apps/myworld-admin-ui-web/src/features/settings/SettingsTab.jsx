/**
 * @작성자 : zemnnni
 * @파일명 : SettingsTab
 * @작성일 : 2026-10-28
 * @설명 : 시스템 설정 탭 — 서비스마다 재기동 없이 바뀌는 설정을 고른 서비스별로 보여 주고 고친다.
 *        서비스는 모두 같은 설정 규격을 따르므로 화면은 공용 SettingsPanel 하나로 그린다.
 */
import { useCallback, useState } from 'react';
import { SettingsPanel } from '@myworld/ui-common';
import { SETTING_SERVICES } from '../../constants.js';

export default function SettingsTab({ adminApi }) {
  const [serviceKey, setServiceKey] = useState(SETTING_SERVICES[0].key);
  const service = SETTING_SERVICES.find((s) => s.key === serviceKey);

  const load = useCallback(() => adminApi.listSettings(service.path), [adminApi, service]);
  const save = useCallback((key, value) => adminApi.updateSetting(service.path, key, value), [adminApi, service]);

  return (
    <div className="panel">
      <div className="settings-tabs" role="tablist">
        {SETTING_SERVICES.map((s) => (
          <button
            key={s.key}
            role="tab"
            aria-selected={s.key === serviceKey}
            className={`settings-tab${s.key === serviceKey ? ' active' : ''}`}
            onClick={() => setServiceKey(s.key)}
          >
            {s.label}
          </button>
        ))}
      </div>
      <SettingsPanel
        key={service.key}
        title={`${service.label} 설정`}
        description="재기동 없이 바로 반영되는 런타임 설정입니다. 저장하면 즉시 적용됩니다."
        load={load}
        save={save}
      />
    </div>
  );
}
