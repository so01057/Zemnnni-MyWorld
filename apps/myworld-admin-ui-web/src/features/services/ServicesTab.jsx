/**
 * @작성자 : zemnnni
 * @파일명 : ServicesTab
 * @작성일 : 2026-10-28
 * @설명 : 서비스 관리 탭 — 포털에 노출되는 서비스 등록·수정·삭제
 */
import { useCallback, useEffect, useState } from 'react';
import { errorMessage, TableWrap } from '@myworld/ui-common';

const EMPTY_FORM = { serviceKey: '', name: '', description: '', url: '', icon: '', category: '', sortOrder: 0, visibleYn: 'Y', status: 'ACTIVE' };

const TEXT_FIELDS = [
  { key: 'serviceKey', label: '서비스 키', placeholder: 'invest', required: true },
  { key: 'name', label: '서비스 이름', placeholder: 'myworld Invest', required: true },
  { key: 'url', label: 'URL', placeholder: 'https://invest.zemnnni.com', required: true },
  { key: 'icon', label: '아이콘 (이모지)', placeholder: '📈' },
  { key: 'category', label: '카테고리', placeholder: 'finance' },
];

export default function ServicesTab({ adminApi }) {
  const [services, setServices] = useState([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(null);
  const [editingSvc, setEditingSvc] = useState(null);
  const [form, setForm] = useState(EMPTY_FORM);

  const fetchServices = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      setServices((await adminApi.listServices()) ?? []);
    } catch (err) {
      setError(errorMessage(err, '서비스 목록을 불러오지 못했습니다.'));
    } finally {
      setLoading(false);
    }
  }, [adminApi]);

  useEffect(() => { fetchServices(); }, [fetchServices]);

  const setField = (key, value) => setForm((prev) => ({ ...prev, [key]: value }));

  const openNewSvc = () => {
    setEditingSvc(null);
    setForm({ ...EMPTY_FORM, sortOrder: services.length });
  };

  const openEditSvc = (s) => {
    setEditingSvc(s);
    setForm({ serviceKey: s.serviceKey, name: s.name, description: s.description || '', url: s.url, icon: s.icon || '', category: s.category || '', sortOrder: s.sortOrder, visibleYn: s.visibleYn, status: s.status });
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    const body = { ...form, sortOrder: Number(form.sortOrder) };
    try {
      if (editingSvc) await adminApi.updateService(editingSvc.id, body);
      else await adminApi.createService(body);
      setEditingSvc(null);
      fetchServices();
    } catch (err) {
      alert(errorMessage(err, '저장에 실패했습니다.'));
    }
  };

  const handleDelete = async (id) => {
    if (!window.confirm('서비스를 삭제하시겠습니까?')) return;
    try {
      await adminApi.deleteService(id);
      fetchServices();
    } catch (err) {
      alert(errorMessage(err, '삭제에 실패했습니다.'));
    }
  };

  return (
    <div className="panel-grid">
      <section className="panel">
        <h2 className="panel-title">{editingSvc ? '서비스 수정' : '서비스 등록'}</h2>
        <form onSubmit={handleSubmit} className="form-stack">
          {TEXT_FIELDS.map((f) => (
            <div className="form-field" key={f.key}>
              <label className="form-label">{f.label}</label>
              <input className="form-input" placeholder={f.placeholder} value={form[f.key]} onChange={(e) => setField(f.key, e.target.value)} required={!!f.required} />
            </div>
          ))}
          <div className="form-field">
            <label className="form-label">설명</label>
            <textarea className="form-input" rows={2} value={form.description} onChange={(e) => setField('description', e.target.value)} />
          </div>
          <div className="form-field">
            <label className="form-label">정렬 순서</label>
            <input type="number" className="form-input" value={form.sortOrder} onChange={(e) => setField('sortOrder', e.target.value)} />
          </div>
          <div className="form-field">
            <label className="form-label">상태</label>
            <select className="form-select" value={form.status} onChange={(e) => setField('status', e.target.value)}>
              <option value="ACTIVE">ACTIVE</option>
              <option value="MAINTENANCE">MAINTENANCE</option>
              <option value="COMING_SOON">COMING_SOON</option>
            </select>
          </div>
          <div className="form-field">
            <label className="form-label">노출 여부</label>
            <select className="form-select" value={form.visibleYn} onChange={(e) => setField('visibleYn', e.target.value)}>
              <option value="Y">노출</option>
              <option value="N">숨김</option>
            </select>
          </div>
          <div style={{ display: 'flex', gap: 8 }}>
            <button type="submit" className="btn-primary" style={{ flex: 1 }}>{editingSvc ? '저장' : '등록'}</button>
            {editingSvc && <button type="button" className="btn-secondary" onClick={() => setEditingSvc(null)}>취소</button>}
          </div>
        </form>
      </section>

      <section className="panel">
        <div className="panel-header-row">
          <h2 className="panel-title">서비스 목록</h2>
          <button className="btn-refresh" onClick={fetchServices}>새로고침</button>
        </div>
        {loading ? (
          <div className="state-box">불러오는 중...</div>
        ) : error ? (
          <div className="state-box">{error}</div>
        ) : (
          <TableWrap label="서비스 목록">
            <table className="user-table">
              <thead><tr><th>아이콘</th><th>키</th><th>이름</th><th>상태</th><th>노출</th><th></th></tr></thead>
              <tbody>
                {services.map((s) => (
                  <tr key={s.id}>
                    <td style={{ fontSize: '1.3rem', textAlign: 'center' }}>{s.icon}</td>
                    <td className="cell-mono">{s.serviceKey}</td>
                    <td className="cell-bold"><a href={s.url} target="_blank" rel="noopener noreferrer" style={{ color: 'inherit' }}>{s.name}</a></td>
                    <td><span className={`badge-status ${s.status === 'ACTIVE' ? 'active' : 'locked'}`}><span className="badge-dot" />{s.status}</span></td>
                    <td><span style={{ color: s.visibleYn === 'Y' ? '#12B76A' : '#F04438', fontWeight: 600, whiteSpace: 'nowrap' }}>{s.visibleYn === 'Y' ? '노출' : '숨김'}</span></td>
                    <td>
                      <div className="row-actions">
                        <button className="btn-refresh" onClick={() => openEditSvc(s)}>수정</button>
                        <button className="btn-delete" onClick={() => handleDelete(s.id)}>삭제</button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </TableWrap>
        )}
        {!editingSvc && <button className="btn-primary" style={{ marginTop: 12, width: '100%' }} onClick={openNewSvc}>+ 새 서비스 등록</button>}
      </section>
    </div>
  );
}
