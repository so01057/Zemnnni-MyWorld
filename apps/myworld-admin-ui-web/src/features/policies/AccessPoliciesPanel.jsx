/**
 * @작성자 : zemnnni
 * @파일명 : AccessPoliciesPanel
 * @작성일 : 2026-12-09
 * @설명 : 경로별 접근 정책 목록과 등록·수정·삭제. 서비스의 DynamicAccessPolicyFilter가 이 목록을 순서대로 맞춰 본다.
 *        저장하면 서버가 캐시를 바로 갱신하고, 다른 레플리카는 캐시 TTL(30초) 안에 따라온다.
 */
import { useState } from 'react';
import { errorMessage, TableWrap } from '@myworld/ui-common';
import { ACCESS_LEVELS, HTTP_METHODS } from '../../constants.js';

const EMPTY = { pathPattern: '', httpMethod: 'ANY', accessLevel: 'SERVICE_MEMBER', requiredGrade: '', description: '', useYn: 'Y', sortOrder: 1 };

export default function AccessPoliciesPanel({ adminApi, svc, grades, policies, onChanged }) {
  const [editing, setEditing] = useState(null); /* null: 닫힘, 'new': 새 정책, 그 밖: 고치는 policyId */
  const [form, setForm] = useState(EMPTY);
  const [confirmDelete, setConfirmDelete] = useState(null);
  const [message, setMessage] = useState('');
  const [refreshed, setRefreshed] = useState(false);

  const set = (key, value) => setForm((f) => ({ ...f, [key]: value }));

  const open = (policy) => {
    setMessage('');
    setConfirmDelete(null);
    if (policy) {
      setEditing(policy.policyId);
      setForm({
        pathPattern: policy.pathPattern, httpMethod: policy.httpMethod, accessLevel: policy.accessLevel,
        requiredGrade: policy.requiredGrade ?? '', description: policy.description ?? '', useYn: policy.useYn, sortOrder: policy.sortOrder,
      });
    } else {
      setEditing('new');
      setForm({ ...EMPTY, sortOrder: policies.reduce((m, p) => Math.max(m, p.sortOrder), 0) + 1 });
    }
  };

  const submit = async (e) => {
    e.preventDefault();
    setMessage('');
    const body = {
      ...form,
      pathPattern: form.pathPattern.trim(),
      requiredGrade: form.accessLevel === 'SERVICE_GRADE' ? form.requiredGrade || null : null,
      sortOrder: Number(form.sortOrder),
    };
    try {
      if (editing === 'new') await adminApi.createPolicy(svc, body);
      else await adminApi.updatePolicy(svc, editing, body);
      setEditing(null);
      onChanged();
    } catch (err) {
      setMessage(errorMessage(err, '정책을 저장하지 못했습니다.'));
    }
  };

  const remove = async (id) => {
    setMessage('');
    try {
      await adminApi.deletePolicy(svc, id);
      setConfirmDelete(null);
      onChanged();
    } catch (err) {
      setConfirmDelete(null);
      setMessage(errorMessage(err, '정책을 삭제하지 못했습니다.'));
    }
  };

  const refresh = async () => {
    setMessage('');
    try {
      await adminApi.refreshPolicies(svc);
      setRefreshed(true);
      setTimeout(() => setRefreshed(false), 2000);
    } catch (err) {
      setMessage(errorMessage(err, '캐시를 갱신하지 못했습니다.'));
    }
  };

  /* 관리 경로의 문을 낮추면 이 화면의 다음 요청부터 누구나 관리 API를 부를 수 있다 */
  const opensAdmin = form.pathPattern.includes('/admin') && form.accessLevel !== 'ADMIN';

  return (
    <section className="panel">
      <div className="panel-header-row">
        <h2 className="panel-title">접근 정책</h2>
        <div className="policy-form-actions">
          <button className="btn-refresh" onClick={refresh}>{refreshed ? '반영됨' : '캐시 즉시 반영'}</button>
          {!editing && <button className="btn-refresh" onClick={() => open(null)}>+ 새 정책</button>}
        </div>
      </div>
      <p className="console-desc">요청 경로와 메서드에 맞는 정책 중 순서가 가장 앞선 것이 적용됩니다. 저장하면 바로 반영됩니다.</p>

      {editing && (
        <form className="policy-form" onSubmit={submit}>
          <div className="form-field policy-wide">
            <label className="form-label">경로 패턴</label>
            <input className="form-input policy-mono" value={form.pathPattern} onChange={(e) => set('pathPattern', e.target.value)} required placeholder={`/api/v1/${svc}/**`} />
          </div>
          <div className="form-field">
            <label className="form-label">메서드</label>
            <select className="form-select" value={form.httpMethod} onChange={(e) => set('httpMethod', e.target.value)}>
              {HTTP_METHODS.map((m) => <option key={m} value={m}>{m}</option>)}
            </select>
          </div>
          <div className="form-field policy-wide">
            <label className="form-label">접근 레벨</label>
            <select className="form-select" value={form.accessLevel} onChange={(e) => set('accessLevel', e.target.value)}>
              {ACCESS_LEVELS.map((l) => <option key={l.value} value={l.value}>{l.label}</option>)}
            </select>
          </div>
          {form.accessLevel === 'SERVICE_GRADE' && (
            <div className="form-field">
              <label className="form-label">필요 등급</label>
              <select className="form-select" value={form.requiredGrade} onChange={(e) => set('requiredGrade', e.target.value)} required>
                <option value="">등급 선택</option>
                {grades.map((g) => <option key={g.gradeCode} value={g.gradeCode}>{g.gradeName} ({g.gradeCode})</option>)}
              </select>
            </div>
          )}
          <div className="form-field">
            <label className="form-label">순서</label>
            <input type="number" min={1} className="form-input" value={form.sortOrder} onChange={(e) => set('sortOrder', e.target.value)} required />
          </div>
          <div className="form-field">
            <label className="form-label">사용</label>
            <select className="form-select" value={form.useYn} onChange={(e) => set('useYn', e.target.value)}>
              <option value="Y">사용</option>
              <option value="N">사용 안 함</option>
            </select>
          </div>
          <div className="form-field policy-wide">
            <label className="form-label">설명</label>
            <input className="form-input" value={form.description} onChange={(e) => set('description', e.target.value)} />
          </div>
          {opensAdmin && (
            <p className="policy-warn policy-wide">관리 경로를 ADMIN보다 낮추면 관리자가 아닌 사람도 이 서비스의 관리 API를 부를 수 있습니다.</p>
          )}
          <div className="policy-form-actions policy-wide">
            <button type="submit" className="btn-primary">{editing === 'new' ? '등록' : '저장'}</button>
            <button type="button" className="btn-refresh" onClick={() => setEditing(null)}>취소</button>
          </div>
        </form>
      )}
      {message && <p className="policy-error" role="alert"><span className="notice-icon" aria-hidden="true">!</span>{message}</p>}

      <TableWrap label="접근 정책 목록" stickyFirst={false}>
        <table className="user-table">
          <thead><tr><th>순서</th><th>메서드</th><th>경로</th><th>접근 레벨</th><th>필요 등급</th><th>사용</th><th>설명</th><th></th></tr></thead>
          <tbody>
            {policies.map((p) => (
              <tr key={p.policyId} className={p.useYn === 'Y' ? '' : 'row-off'}>
                <td>{p.sortOrder}</td>
                <td className="cell-mono">{p.httpMethod}</td>
                <td className="cell-mono">{p.pathPattern}</td>
                <td><span className="badge-level">{p.accessLevel}</span></td>
                <td className="cell-mono">{p.requiredGrade ?? ''}</td>
                <td>{p.useYn === 'Y' ? '사용' : '안 함'}</td>
                <td className="cell-muted">{p.description}</td>
                <td className="cell-actions">
                  {confirmDelete === p.policyId ? (
                    <>
                      <button className="btn-delete" onClick={() => remove(p.policyId)}>삭제 확인</button>
                      <button className="btn-refresh" onClick={() => setConfirmDelete(null)}>취소</button>
                    </>
                  ) : (
                    <>
                      <button className="btn-refresh" onClick={() => open(p)}>수정</button>
                      <button className="btn-delete" onClick={() => { setMessage(''); setConfirmDelete(p.policyId); }}>삭제</button>
                    </>
                  )}
                </td>
              </tr>
            ))}
            {policies.length === 0 && <tr><td colSpan={8} className="cell-muted">등록된 정책이 없습니다.</td></tr>}
          </tbody>
        </table>
      </TableWrap>
    </section>
  );
}
