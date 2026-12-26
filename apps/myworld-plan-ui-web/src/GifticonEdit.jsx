/**
 * @작성자 : zemnnni
 * @파일명 : GifticonEdit
 * @작성일 : 2026-12-26
 * @설명 : 기프티콘의 이름과 만료일을 고치는 창. 손대지 않은 칸은 늘 지금 값을 보이고, 저장할 때는 손댄 칸만 넘긴다.
 *        그래야 다른 멤버가 그사이 고친 값을 지우지 않는다.
 *
 * Props:
 *   gifticon       지금 상태의 한 줄
 *   onSave(edits)  손댄 칸만 담은 { title?, expireDate? }를 저장하고, 실패했으면 까닭(글)을 돌려준다. 성공하면 부모가 이 창을 닫는다
 *   onClose()
 */
import { useId, useState } from 'react';
import { createPortal } from 'react-dom';
import AlbumWarning from './AlbumWarning.jsx';
import ExpiryField from './ExpiryField.jsx';
import { TITLE_MAX } from './gifticon.js';
import PlanModal from './PlanModal.jsx';
import { useBackClose } from './useBackClose.js';

const EXPIRY_ID = 'gifticon-edit-expiry';

export default function GifticonEdit({ gifticon, onSave, onClose }) {
  const [typedTitle, setTypedTitle] = useState(null); /* null이면 손대지 않았다. 지운 것은 '' */
  const [typedExpiry, setTypedExpiry] = useState(null); /* null이면 손대지 않았다. 비운 것은 { day: null, state: 'empty' } */
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const titleId = useId();
  const title = typedTitle ?? gifticon.title ?? '';
  const expiry = typedExpiry ?? { day: gifticon.expireDate, state: gifticon.expireDate ? 'full' : 'empty' };

  useBackClose(() => {
    if (saving) return false;
    onClose();
    return true;
  });

  const submit = async (e) => {
    e.preventDefault();
    if (saving) return;
    if (expiry.state === 'partial') {
      document.getElementById(EXPIRY_ID)?.querySelector('input')?.focus();
      return;
    }
    setSaving(true);
    setError('');
    const message = await onSave({
      ...(typedTitle !== null && { title: typedTitle.trim() || null }),
      ...(typedExpiry && { expireDate: typedExpiry.day }),
    });
    setSaving(false);
    if (message) setError(message);
  };

  return createPortal(
    <PlanModal title="이름·만료일 고치기" busy={saving} onClose={onClose}>
      <form onSubmit={submit}>
        <div className="form-row">
          <label className="form-label" htmlFor={titleId}>이름 (선택)</label>
          <input id={titleId} type="text" className="form-input" maxLength={TITLE_MAX} autoComplete="off" value={title} onChange={(e) => setTypedTitle(e.target.value)} />
        </div>
        <div className="form-row">
          <span className="form-label" aria-hidden="true">만료일 (선택)</span>
          <ExpiryField id={EXPIRY_ID} label="만료일 (선택)" day={expiry.day} state={expiry.state} onChange={(day, state) => setTypedExpiry({ day, state })} />
        </div>
        {error && <AlbumWarning className="album-upload-warning">{error}</AlbumWarning>}
        <div className="myworld-dialog-actions">
          <button type="button" className="btn-secondary" aria-disabled={saving} onClick={() => { if (!saving) onClose(); }}>취소</button>
          <button type="submit" className="btn-primary" aria-disabled={saving} aria-busy={saving}>{saving ? '저장 중…' : '저장'}</button>
        </div>
      </form>
    </PlanModal>,
    document.querySelector('.app-layout'),
  );
}
