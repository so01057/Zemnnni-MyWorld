/**
 * @작성자 : zemnnni
 * @파일명 : RevokeKeyDialog
 * @작성일 : 2026-12-31
 * @설명 : 키를 끊기 전에 묻는 창. 실패하면 창에 남아 다시 누를 수 있다
 */
import React, { useId, useRef, useState } from 'react';
import { Dialog, closeUnlessBusy } from '@myworld/ui-common';
import Warning from './Warning.jsx';
import { API_KEYS_PATH, REQUEST_LIMIT_MS, revokeFailure } from './apiKeys.js';

export default function RevokeKeyDialog({ api, apiKey, onClose, onRevoked }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const sending = useRef(false);
  const bodyId = useId();

  const revoke = async () => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setError('');
    let failed = null;
    try {
      await api.delete(`${API_KEYS_PATH}/${apiKey.id}`, { signal: AbortSignal.timeout(REQUEST_LIMIT_MS) });
    } catch (err) {
      failed = revokeFailure(err);
    }
    if (failed === null) {
      onRevoked(apiKey.id);
      return;
    }
    sending.current = false;
    setBusy(false);
    setError(failed);
  };

  return (
    <Dialog
      title="키 끊기"
      onClose={onClose}
      busy={busy}
      describedBy={bodyId}
      actions={(
        <>
          <button type="button" className="dev-btn" aria-disabled={busy} onClick={() => closeUnlessBusy(onClose, busy)?.()}>취소</button>
          <button type="button" className="dev-btn dev-btn-danger" aria-disabled={busy} onClick={revoke}>{busy ? '끊는 중…' : '끊기'}</button>
        </>
      )}
    >
      <div className="dev-form">
        <p className="dev-text" id={bodyId}><strong>{apiKey.name}</strong> 키를 끊을까요? 이 키를 쓰던 곳에서는 바로 통하지 않고, 되돌릴 수 없어요.</p>
        {error && <Warning role="alert">{error}</Warning>}
      </div>
    </Dialog>
  );
}
