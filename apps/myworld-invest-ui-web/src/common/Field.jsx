/**
 * @작성자 : zemnnni
 * @파일명 : Field
 * @작성일 : 2026-12-25
 * @설명 : 이름표, 입력 칸, 도움말, 그 칸에만 덧붙일 안내(note), 칸 아래 오류를 한 묶음으로 그린다. 모두 aria-describedby로 칸에 잇고
 *        오류가 있으면 aria-invalid를 붙인다. 입력 칸은 children(함수)이 받은 속성을 그대로 펼쳐 그린다.
 */
import { useId } from 'react';

export default function Field({ label, error = '', hint = '', note = '', children }) {
  const id = useId();
  const errorId = `${id}-err`;
  const hintId = `${id}-hint`;
  const noteId = `${id}-note`;
  const describedBy = [error ? errorId : null, hint ? hintId : null, note ? noteId : null].filter(Boolean).join(' ') || undefined;
  return (
    <div className="dlg-field">
      <label className="dlg-label" htmlFor={id}>{label}</label>
      {children({ id, 'aria-describedby': describedBy, 'aria-invalid': error ? true : undefined })}
      {hint && <p className="dlg-hint" id={hintId}>{hint}</p>}
      {note && <p className="dlg-hint" id={noteId}>{note}</p>}
      {error && (
        <p className="dlg-field-error" id={errorId} role="alert">
          <span className="error-notice-icon" aria-hidden="true">!</span>
          <span>{error}</span>
        </p>
      )}
    </div>
  );
}
