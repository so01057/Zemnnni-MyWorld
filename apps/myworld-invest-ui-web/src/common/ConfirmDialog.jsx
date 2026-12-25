/**
 * @작성자 : zemnnni
 * @파일명 : ConfirmDialog
 * @작성일 : 2026-12-25
 * @설명 : 지우기 같은 되돌릴 수 없는 일을 한 번 더 묻는 작은 창. 공통 Dialog 위에 그린다.
 *        본문(children)은 글자로만 그린다. 사용자가 적은 이름을 넣어도 HTML로 읽히지 않는다.
 */
import { useId } from 'react';
import { Dialog } from '@myworld/ui-common';
import '../dialogs.css';

export default function ConfirmDialog({ title, confirmLabel = '지우기', busy = false, error = '', onConfirm, onCancel, children }) {
  const bodyId = useId();
  return (
    <Dialog
      title={title}
      onClose={onCancel}
      busy={busy}
      describedBy={bodyId}
      portal={false}
      actions={(
        <>
          <button type="button" className="btn-secondary dlg-btn" aria-disabled={busy} onClick={() => { if (!busy) onCancel(); }}>취소</button>
          <button type="button" className="dlg-btn dlg-btn-danger" disabled={busy} onClick={onConfirm}>
            {busy ? '지우는 중…' : confirmLabel}
          </button>
        </>
      )}
    >
      <p className="dlg-confirm-text" id={bodyId}>{children}</p>
      {error && <p className="dlg-alert" role="alert"><span className="error-notice-icon" aria-hidden="true">!</span><span>{error}</span></p>}
    </Dialog>
  );
}
