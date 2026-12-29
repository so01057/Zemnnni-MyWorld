/**
 * @작성자 : zemnnni
 * @파일명 : WithdrawalDialog
 * @작성일 : 2026-12-07
 * @설명 : 회원 본인 탈퇴 창. 무엇이 사라지는지, 비밀번호가 필요한지, 확인 문구는 서버(GET /api/v1/users/me/withdrawal)가 정하고
 *        이 창은 그대로 보여 준 뒤 POST로 탈퇴한다. 성공하면 이 주소의 브라우저 저장소에서 그 사용자의 값을 지우고(clearUserStorage)
 *        onWithdrawn을 부른다(앱은 토큰을 비우고 로그인 화면으로 보낸다).
 *        document.body에 포털로 그리고, 열린 동안 body의 다른 자식(앱 루트 등)을 inert·aria-hidden으로 막는다.
 *        포커스는 열 때 대화상자 안으로(안내를 받으면 첫 입력칸), Tab은 안에서 돌고, 닫으면 연 자리로 돌아간다.
 *        처리 중에는 입력·버튼이 disabled가 되므로 제출 직전 포커스를 대화상자 자체로 옮겨 둔다(실패하면 입력칸으로 돌아온다).
 *        넣은 값이 틀린 것이 아닌 실패(AUTH050, 연결 끊김, 5xx, 429)는 입력칸을 틀린 칸으로 보이지 않는다(withdrawalFailure.js).
 *        제출 오류 문구는 다음 제출까지 남기고, 입력을 고치면 aria-invalid만 푼다(고친 값은 아직 틀렸다고 알 수 없다).
 *
 * Props:
 *   api          — createApiClient로 만든 클라이언트 (useAuthSession의 api)
 *   onClose      — 닫기
 *   onWithdrawn  — 탈퇴 성공 후 호출
 */
import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { errorMessage } from './api/client.js';
import { clearUserStorage } from './auth/userStorage.js';
import { withdrawalFailure } from './withdrawalFailure.js';
import { focusableIn, createBackdropPress, focusAfterFailure, handleModalEscape, holdFocusOnDialog, inertSiblings, initialFocusIndex, returnFocusTarget, trapTabIndex } from './modalFocus.js';
import { hostToastIn } from './toastElement.js';
import './themeTokens.css';
import './withdrawalDialog.css';

export default function WithdrawalDialog({ api, onClose, onWithdrawn }) {
  const [info, setInfo] = useState(null);
  const [loadError, setLoadError] = useState('');
  const [password, setPassword] = useState('');
  const [confirmText, setConfirmText] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [backdropPress] = useState(createBackdropPress);
  const [error, setError] = useState('');
  /* 제출 실패 뒤 입력을 아직 고치지 않았는지. 고치면 false가 되어 aria-invalid가 풀린다 */
  const [invalid, setInvalid] = useState(false);
  const titleId = useId();
  const errorId = useId();
  const backdropRef = useRef(null);
  const dialogRef = useRef(null);
  const passwordRef = useRef(null);
  const confirmRef = useRef(null);
  const errorRef = useRef(null);
  const [failures, setFailures] = useState(0);
  /* 첫 렌더 때 포커스를 가진 요소가 이 창을 연 자리다. 메뉴와 함께 사라질 수 있어 조상까지 잡아 둔다 */
  const [openerChain] = useState(() => {
    const chain = [];
    for (let el = document.activeElement; el && el !== document.body; el = el.parentElement) chain.push(el);
    return chain;
  });

  useEffect(() => {
    let cancelled = false;
    api.get('/api/v1/users/me/withdrawal')
      .then((data) => { if (!cancelled) setInfo(data); })
      .catch((err) => { if (!cancelled) setLoadError(errorMessage(err, '탈퇴 안내를 불러오지 못했습니다.')); });
    return () => { cancelled = true; };
  }, [api]);

  useLayoutEffect(() => {
    const backdrop = backdropRef.current;
    if (!backdrop) return undefined;
    const releaseToast = hostToastIn(dialogRef.current);
    const releaseInert = inertSiblings([...document.body.children], backdrop);
    return () => {
      releaseToast();
      releaseInert();
    };
  }, []);

  useEffect(() => {
    dialogRef.current?.focus();
    return () => {
      const target = returnFocusTarget(openerChain);
      if (target instanceof HTMLElement) target.focus();
    };
  }, [openerChain]);

  /* 안내를 받아 입력칸이 생기면, 사용자가 아직 포커스를 옮기지 않았을 때만 첫 입력칸으로 보낸다 */
  useEffect(() => {
    const dialog = dialogRef.current;
    if (!info || !dialog || document.activeElement !== dialog) return;
    const items = focusableIn(dialog);
    const at = initialFocusIndex(items);
    if (at >= 0) items[at].focus();
  }, [info]);

  /* 제출이 실패하면 처리 중 disabled로 body에 빠진 포커스를 고칠 입력칸(없으면 오류 문구)으로 되돌린다 */
  useEffect(() => {
    if (failures === 0) return;
    focusAfterFailure([passwordRef.current, confirmRef.current, errorRef.current]);
  }, [failures]);

  useEffect(() => {
    /* capture 단계에서 먼저 받아 전파를 멈춘다. 처리 중에는 닫지 않지만 뒤 화면으로도 넘기지 않는다 */
    const onKey = (e) => { handleModalEscape(e, submitting ? null : onClose); };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [onClose, submitting]);

  const ready = info && confirmText.trim() === info.confirmText && (!info.passwordRequired || password);

  const trapTab = (e) => {
    const dialog = dialogRef.current;
    if (e.key !== 'Tab' || !dialog) return;
    const items = focusableIn(dialog);
    if (items.length === 0) { e.preventDefault(); dialog.focus(); return; }
    const next = trapTabIndex(items.length, items.indexOf(document.activeElement), e.shiftKey);
    if (next < 0) return;
    e.preventDefault();
    items[next].focus();
  };

  const submit = async (e) => {
    e.preventDefault();
    if (!ready || submitting) return;
    /* 곧 disabled가 될 입력·버튼에서 포커스가 body로 빠지지 않게 대화상자 자체로 옮긴다 */
    holdFocusOnDialog(dialogRef.current, document.activeElement);
    setSubmitting(true);
    setError('');
    setInvalid(false);
    /* 성공한 뒤에는 토큰이 비었거나 바뀌었을 수 있어 보내기 전에 읽어 둔다 */
    const userId = api.userId();
    try {
      await api.post('/api/v1/users/me/withdrawal', { password: info.passwordRequired ? password : null, confirmText }, { credentials: 'include' });
      clearUserStorage(userId);
      onWithdrawn();
    } catch (err) {
      const failure = withdrawalFailure(err);
      setError(failure.message);
      setInvalid(failure.rejected);
      if (failure.clearPassword) setPassword('');
      setSubmitting(false);
      /* 입력이 틀린 것이 아니면 포커스를 입력칸으로 옮기지 않는다. 대화상자에 남는다 */
      if (failure.rejected) setFailures((n) => n + 1);
    }
  };

  return createPortal(
    <div className="myworld-withdrawal-backdrop" data-modal-layer ref={backdropRef} onMouseDown={backdropPress.onMouseDown} onMouseUp={backdropPress.onMouseUp} onClick={(e) => backdropPress.onClick(e, submitting ? null : onClose)}>
      <form className="myworld-withdrawal-dialog" role="dialog" aria-modal="true" aria-labelledby={titleId}
            tabIndex={-1} ref={dialogRef} onKeyDown={trapTab} onSubmit={submit}>
        <h2 id={titleId} className="myworld-withdrawal-title">회원 탈퇴</h2>
        {loadError && <p className="myworld-withdrawal-error"><ErrorIcon />{loadError}</p>}
        {!info && !loadError && <p className="myworld-withdrawal-desc">불러오는 중…</p>}
        {info && (
          <>
            <ul className="myworld-withdrawal-list">
              {info.consequences.map((line) => <li key={line}>{line}</li>)}
            </ul>
            {info.passwordRequired && (
              <label className="myworld-withdrawal-field">
                <span>비밀번호</span>
                <input type="password" autoComplete="current-password" value={password} ref={passwordRef}
                       aria-invalid={invalid ? true : undefined} aria-describedby={error ? errorId : undefined}
                       onChange={(e) => { setPassword(e.target.value); setInvalid(false); }} disabled={submitting} />
              </label>
            )}
            <label className="myworld-withdrawal-field">
              <span>확인을 위해 <strong>{info.confirmText}</strong>를 입력하세요</span>
              <input type="text" value={confirmText} ref={confirmRef}
                     aria-invalid={invalid && !info.passwordRequired ? true : undefined}
                     aria-describedby={error && !info.passwordRequired ? errorId : undefined}
                     onChange={(e) => { setConfirmText(e.target.value); setInvalid(false); }}
                     placeholder={info.confirmText} disabled={submitting} />
            </label>
          </>
        )}
        {error && <p className="myworld-withdrawal-error" id={errorId} ref={errorRef} role="alert" tabIndex={-1}><ErrorIcon />{error}</p>}
        {/* 포커스가 대화상자 자체로 가면 제출 버튼의 "처리 중…"이 읽히지 않으니 숨은 status로 알린다 */}
        <p className="myworld-withdrawal-status" role="status">{submitting ? '처리 중…' : ''}</p>
        <div className="myworld-withdrawal-actions">
          <button type="button" className="myworld-withdrawal-cancel" onClick={onClose} disabled={submitting}>취소</button>
          <button type="submit" className="myworld-withdrawal-submit" disabled={!ready || submitting}>
            {submitting ? '처리 중…' : '탈퇴하기'}
          </button>
        </div>
      </form>
    </div>,
    document.body,
  );
}

function ErrorIcon() {
  return <span className="myworld-withdrawal-error-icon" aria-hidden="true">!</span>;
}
