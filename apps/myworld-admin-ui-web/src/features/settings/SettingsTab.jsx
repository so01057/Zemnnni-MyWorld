/**
 * @작성자 : zemnnni
 * @파일명 : SettingsTab
 * @작성일 : 2026-10-28
 * @설명 : 시스템 설정 탭 — 재기동 없이 런타임에 바뀌는 값(리프레시 토큰 만료일 등) 조회·수정
 */
import { useCallback, useEffect, useState } from 'react';
import { errorMessage, formatDateTime } from '@myworld/ui-common';

export default function SettingsTab({ adminApi }) {
  const [settings, setSettings] = useState([]);
  const [loading, setLoading] = useState(false);
  const [editingKey, setEditingKey] = useState(null);
  const [draftValue, setDraftValue] = useState('');
  const [saveError, setSaveError] = useState('');

  const fetchSettings = useCallback(async () => {
    setLoading(true);
    try {
      setSettings((await adminApi.listSettings()) ?? []);
    } catch {
      setSettings([]);
    } finally {
      setLoading(false);
    }
  }, [adminApi]);

  useEffect(() => { fetchSettings(); }, [fetchSettings]);

  const startEdit = (setting) => {
    setEditingKey(setting.key);
    setDraftValue(setting.value);
    setSaveError('');
  };

  const save = async (key) => {
    setSaveError('');
    try {
      await adminApi.updateSetting(key, draftValue);
      setEditingKey(null);
      fetchSettings();
    } catch (err) {
      setSaveError(errorMessage(err, '저장에 실패했습니다.'));
    }
  };

  return (
    <div className="panel">
      <h3 className="panel-title">시스템 설정</h3>
      <p className="console-desc">
        재기동 없이 바로 반영되는 런타임 설정입니다. 저장하면 즉시 적용됩니다.
      </p>
      {loading ? (
        <p className="console-desc">불러오는 중...</p>
      ) : (
        <div className="icon-app-grid">
          {settings.map((setting) => (
            <div key={setting.key} className="panel health-panel">
              <div>
                <p className="health-name">{setting.description || setting.key}</p>
                <p className="health-desc" style={{ fontFamily: 'monospace' }}>{setting.key}</p>
              </div>
              {editingKey === setting.key ? (
                <div className="health-status-row" style={{ flexWrap: 'wrap', gap: 8 }}>
                  <input
                    className="form-input"
                    style={{ maxWidth: 140 }}
                    value={draftValue}
                    onChange={(e) => setDraftValue(e.target.value)}
                    autoFocus
                  />
                  <button className="btn-primary" onClick={() => save(setting.key)}>저장</button>
                  <button className="btn-secondary" onClick={() => setEditingKey(null)}>취소</button>
                  {saveError && <p style={{ color: '#E03131', fontSize: '0.8rem', width: '100%', margin: 0 }}>{saveError}</p>}
                </div>
              ) : (
                <div className="health-status-row">
                  <span className="health-name" style={{ fontSize: '1.1rem' }}>{setting.value}</span>
                  <button className="btn-secondary" onClick={() => startEdit(setting)}>수정</button>
                </div>
              )}
              {setting.modifier && (
                <p className="health-desc">마지막 수정: {setting.modifier} · {formatDateTime(setting.modifyDt)}</p>
              )}
            </div>
          ))}
          {settings.length === 0 && <p className="console-desc">등록된 설정이 없습니다.</p>}
        </div>
      )}
    </div>
  );
}
