/**
 * @작성자 : zemnnni
 * @파일명 : WithdrawalDialog
 * @작성일 : 2026-12-07
 * @설명 : 회원 본인 탈퇴 창. 무엇이 사라지는지, 비밀번호가 필요한지, 확인 문구는 서버(GET /api/v1/users/me/withdrawal)가 정하고
 *        이 창은 그대로 보여 준 뒤 POST로 탈퇴한다. 성공하면 onWithdrawn을 부른다(앱은 토큰을 비우고 로그인 화면으로 보낸다).
 *
 * Props:
 *   api          — createApiClient로 만든 클라이언트 (useAuthSession의 api)
 *   onClose      — 닫기
 *   onWithdrawn  — 탈퇴 성공 후 호출
 */
import { useEffect, useState } from 'react';
import { errorMessage } from './api/client.js';
import './withdrawalDialog.css';

export default function WithdrawalDialog({ api, onClose, onWithdrawn }) {
  const [info, setInfo] = useState(null);
  const [loadError, setLoadError] = useState('');
  const [password, setPassword] = useState('');
  const [confirmText, setConfirmText] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    let cancelled = false;
    api.get('/api/v1/users/me/withdrawal')
      .then((data) => { if (!cancelled) setInfo(data); })
      .catch((err) => { if (!cancelled) setLoadError(errorMessage(err, '탈퇴 안내를 불러오지 못했습니다.')); });
    return () => { cancelled = true; };
  }, [api]);

  useEffect(() => {
    const onKey = (e) => { if (e.key === 'Escape' && !submitting) onClose(); };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose, submitting]);

  const ready = info && confirmText.trim() === info.confirmText && (!info.passwordRequired || password);

  const submit = async (e) => {
    e.preventDefault();
    if (!ready || submitting) return;
    setSubmitting(true);
    setError('');
    try {
      await api.post('/api/v1/users/me/withdrawal', { password: info.passwordRequired ? password : null, confirmText }, { credentials: 'include' });
      onWithdrawn();
    } catch (err) {
      setError(errorMessage(err, '탈퇴하지 못했습니다.'));
      setSubmitting(false);
    }
  };

  return (
    <div className="myworld-withdrawal-backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget && !submitting) onClose(); }}>
      <form className="myworld-withdrawal-dialog" role="dialog" aria-modal="true" aria-labelledby="myworld-withdrawal-title" onSubmit={submit}>
        <h2 id="myworld-withdrawal-title" className="myworld-withdrawal-title">회원 탈퇴</h2>
        {loadError && <p className="myworld-withdrawal-error">{loadError}</p>}
        {!info && !loadError && <p className="myworld-withdrawal-desc">불러오는 중…</p>}
        {info && (
          <>
            <ul className="myworld-withdrawal-list">
              {info.consequences.map((line) => <li key={line}>{line}</li>)}
            </ul>
            {info.passwordRequired && (
              <label className="myworld-withdrawal-field">
                <span>비밀번호</span>
                <input type="password" autoComplete="current-password" value={password}
                       onChange={(e) => setPassword(e.target.value)} disabled={submitting} />
              </label>
            )}
            <label className="myworld-withdrawal-field">
              <span>확인을 위해 <strong>{info.confirmText}</strong>를 입력하세요</span>
              <input type="text" value={confirmText} onChange={(e) => setConfirmText(e.target.value)}
                     placeholder={info.confirmText} disabled={submitting} />
            </label>
          </>
        )}
        {error && <p className="myworld-withdrawal-error">{error}</p>}
        <div className="myworld-withdrawal-actions">
          <button type="button" className="myworld-withdrawal-cancel" onClick={onClose} disabled={submitting}>취소</button>
          <button type="submit" className="myworld-withdrawal-submit" disabled={!ready || submitting}>
            {submitting ? '처리 중…' : '탈퇴하기'}
          </button>
        </div>
      </form>
    </div>
  );
}
