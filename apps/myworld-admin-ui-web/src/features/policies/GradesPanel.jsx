/**
 * @작성자 : zemnnni
 * @파일명 : GradesPanel
 * @작성일 : 2026-12-09
 * @설명 : 서비스 등급 마스터 목록과 등록·수정·삭제. 우선순위가 클수록 높은 등급이다.
 *        정회원이나 접근 정책이 쓰는 등급은 서버가 삭제를 거절한다(COMMON110).
 */
import { useState } from 'react';
import { errorMessage, formatDateTime, TableWrap } from '@myworld/ui-common';

const EMPTY = { gradeCode: '', gradeName: '', priority: 1, useYn: 'Y' };

export default function GradesPanel({ adminApi, svc, grades, onChanged }) {
  const [editing, setEditing] = useState(null); /* null: 닫힘, 'new': 새 등급, 그 밖: 고치는 등급 코드 */
  const [form, setForm] = useState(EMPTY);
  const [confirmDelete, setConfirmDelete] = useState(null);
  const [message, setMessage] = useState('');

  const set = (key, value) => setForm((f) => ({ ...f, [key]: value }));

  const open = (grade) => {
    setMessage('');
    setConfirmDelete(null);
    if (grade) {
      setEditing(grade.gradeCode);
      setForm({ gradeCode: grade.gradeCode, gradeName: grade.gradeName, priority: grade.priority, useYn: grade.useYn });
    } else {
      setEditing('new');
      setForm({ ...EMPTY, priority: grades.reduce((m, g) => Math.max(m, g.priority), 0) + 1 });
    }
  };

  const submit = async (e) => {
    e.preventDefault();
    setMessage('');
    const body = { ...form, gradeCode: form.gradeCode.trim(), gradeName: form.gradeName.trim(), priority: Number(form.priority) };
    try {
      if (editing === 'new') await adminApi.createGrade(svc, body);
      else await adminApi.updateGrade(svc, editing, body);
      setEditing(null);
      onChanged();
    } catch (err) {
      setMessage(errorMessage(err, '등급을 저장하지 못했습니다.'));
    }
  };

  const remove = async (code) => {
    setMessage('');
    try {
      await adminApi.deleteGrade(svc, code);
      setConfirmDelete(null);
      onChanged();
    } catch (err) {
      setConfirmDelete(null);
      setMessage(errorMessage(err, '등급을 삭제하지 못했습니다.'));
    }
  };

  return (
    <section className="panel">
      <div className="panel-header-row">
        <h2 className="panel-title">등급</h2>
        {!editing && <button className="btn-refresh" onClick={() => open(null)}>+ 새 등급</button>}
      </div>
      <p className="console-desc">우선순위 숫자가 클수록 높은 등급입니다. SERVICE_GRADE 정책은 지정한 등급 이상의 정회원만 통과시킵니다.</p>

      {editing && (
        <form className="policy-form" onSubmit={submit}>
          <div className="form-field">
            <label className="form-label">등급 코드</label>
            <input className="form-input" value={form.gradeCode} onChange={(e) => set('gradeCode', e.target.value)} disabled={editing !== 'new'} required placeholder="VIP" />
          </div>
          <div className="form-field">
            <label className="form-label">이름</label>
            <input className="form-input" value={form.gradeName} onChange={(e) => set('gradeName', e.target.value)} required placeholder="VIP 회원" />
          </div>
          <div className="form-field">
            <label className="form-label">우선순위</label>
            <input type="number" min={1} className="form-input" value={form.priority} onChange={(e) => set('priority', e.target.value)} required />
          </div>
          <div className="form-field">
            <label className="form-label">사용</label>
            <select className="form-select" value={form.useYn} onChange={(e) => set('useYn', e.target.value)}>
              <option value="Y">사용</option>
              <option value="N">사용 안 함</option>
            </select>
          </div>
          <div className="policy-form-actions">
            <button type="submit" className="btn-primary">{editing === 'new' ? '등록' : '저장'}</button>
            <button type="button" className="btn-refresh" onClick={() => setEditing(null)}>취소</button>
          </div>
        </form>
      )}
      {message && <p className="policy-error" role="alert"><span className="notice-icon" aria-hidden="true">!</span>{message}</p>}

      <TableWrap label="회원 등급 목록">
        <table className="user-table">
          <thead><tr><th>코드</th><th>이름</th><th>우선순위</th><th>사용</th><th>수정</th><th></th></tr></thead>
          <tbody>
            {grades.map((g) => (
              <tr key={g.gradeCode}>
                <td className="cell-mono">{g.gradeCode}</td>
                <td className="cell-bold">{g.gradeName}</td>
                <td>{g.priority}</td>
                <td>{g.useYn === 'Y' ? '사용' : '안 함'}</td>
                <td className="cell-muted">{g.modifyDt ? formatDateTime(g.modifyDt) : ''}</td>
                <td className="cell-actions">
                  {confirmDelete === g.gradeCode ? (
                    <>
                      <button className="btn-delete" onClick={() => remove(g.gradeCode)}>삭제 확인</button>
                      <button className="btn-refresh" onClick={() => setConfirmDelete(null)}>취소</button>
                    </>
                  ) : (
                    <>
                      <button className="btn-refresh" onClick={() => open(g)}>수정</button>
                      <button className="btn-delete" onClick={() => { setMessage(''); setConfirmDelete(g.gradeCode); }}>삭제</button>
                    </>
                  )}
                </td>
              </tr>
            ))}
            {grades.length === 0 && <tr><td colSpan={6} className="cell-muted">등록된 등급이 없습니다.</td></tr>}
          </tbody>
        </table>
      </TableWrap>
    </section>
  );
}
