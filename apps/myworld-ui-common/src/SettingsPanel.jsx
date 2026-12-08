/**
 * @파일명 : SettingsPanel
 * @설명 : 서비스 설정 화면 공용 컴포넌트. 모든 서비스가 같은 규격(GET {base}/admin/settings,
 *        PUT {base}/admin/settings/{key} {value})으로 설정을 내주므로, 각 앱의 운영 관리 화면과
 *        관리자 포털이 이것 하나로 그린다. 값 검사는 서버가 하고, 화면은 서버 메시지를 그대로 보인다.
 *        valueType: INT(숫자, minValue~maxValue), YN(켜기/끄기, 누르면 바로 저장), TEXT. 없으면 TEXT.
 *        키(comment.rate.per_minute 같은 것)는 API 주소에만 쓰고 화면에는 설명만 보인다.
 */
import { useCallback, useEffect, useState } from 'react';
import { errorMessage } from './api/client.js';
import { formatDateTime } from './format/date.js';
import './settingsPanel.css';

export default function SettingsPanel({ load, save, title = '설정', description }) {
  const [items, setItems] = useState(null);
  const [loadError, setLoadError] = useState('');

  const refresh = useCallback(async () => {
    setLoadError('');
    try {
      setItems((await load()) ?? []);
    } catch (err) {
      setItems([]);
      setLoadError(errorMessage(err, '설정을 불러오지 못했습니다.'));
    }
  }, [load]);

  useEffect(() => { refresh(); }, [refresh]);

  const replace = (next) => setItems((list) => list.map((it) => (it.key === next.key ? next : it)));

  return (
    <section className="settings-panel">
      <h2 className="settings-panel-title">{title}</h2>
      {description && <p className="settings-panel-desc">{description}</p>}
      {items === null && <p className="settings-panel-desc">불러오는 중...</p>}
      {loadError && <p className="settings-error">{loadError}</p>}
      {items?.length === 0 && !loadError && <p className="settings-panel-desc">등록된 설정이 없습니다.</p>}
      <ul className="settings-list">
        {items?.map((it) => <SettingRow key={it.key} item={it} save={save} onSaved={replace} />)}
      </ul>
    </section>
  );
}

function SettingRow({ item, save, onSaved }) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(item.value);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const type = item.valueType || 'TEXT';
  const modified = item.modifyText || (item.modifyDt ? formatDateTime(item.modifyDt) : '');

  const submit = async (value) => {
    setBusy(true);
    setError('');
    try {
      const saved = await save(item.key, value);
      onSaved(saved && saved.key ? saved : { ...item, value });
      setEditing(false);
    } catch (err) {
      setError(errorMessage(err, '저장하지 못했습니다.'));
    } finally {
      setBusy(false);
    }
  };

  const range = type === 'INT' && item.minValue != null && item.maxValue != null
    ? `${item.minValue}~${item.maxValue}${item.unit ?? ''}` : '';

  return (
    <li className="settings-row">
      <div className="settings-row-head">
        <div className="settings-row-text">
          <p className="settings-name">{item.description || item.key}</p>
          {range && <p className="settings-hint">허용 범위 {range}</p>}
        </div>
        {type === 'YN' ? (
          <button
            type="button"
            role="switch"
            aria-checked={item.value === 'Y'}
            aria-label={item.description || item.key}
            className={`settings-switch${item.value === 'Y' ? ' on' : ''}`}
            disabled={busy}
            onClick={() => submit(item.value === 'Y' ? 'N' : 'Y')}
          >
            <span className="settings-switch-track"><span className="settings-switch-knob" /></span>
            <span className="settings-switch-text">{item.value === 'Y' ? '켜짐' : '꺼짐'}</span>
          </button>
        ) : editing ? (
          <form className="settings-edit" onSubmit={(e) => { e.preventDefault(); submit(draft); }}>
            <input
              className="settings-input"
              inputMode={type === 'INT' ? 'numeric' : undefined}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              aria-label={item.description || item.key}
              autoFocus
            />
            {item.unit && <span className="settings-unit">{item.unit}</span>}
            <button type="submit" className="settings-btn primary" disabled={busy}>저장</button>
            <button type="button" className="settings-btn" onClick={() => { setEditing(false); setError(''); }}>취소</button>
          </form>
        ) : (
          <div className="settings-edit">
            <span className="settings-value">{item.value}{item.unit && <span className="settings-unit">{item.unit}</span>}</span>
            <button type="button" className="settings-btn" onClick={() => { setDraft(item.value); setEditing(true); }}>수정</button>
          </div>
        )}
      </div>
      {error && <p className="settings-error">{error}</p>}
      {modified && <p className="settings-meta">마지막 수정 {modified}{item.modifier ? ` · ${item.modifier}` : ''}</p>}
    </li>
  );
}
