/**
 * @파일명 : AccessGate
 * @설명 : 정회원이 아닌 사람의 사용 신청 화면. GET access/requests/me 결과(lib/access accessView)에 따라
 *        신청 폼(NONE), 승인 대기(PENDING: 보낸 한 줄·신청 시각·다시 확인·고쳐 보내기),
 *        지난 결과와 다시 신청(REJECTED·REVOKED)을 보인다. note는 React 텍스트로만 넣는다.
 */
import { useEffect, useId, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { NOTE_MAX, accessView, noteError, noteLength, pastResultText, requestedAt } from '../lib/access.js';
import { errorText } from '../lib/messages.js';
import { Notice } from './Notice.jsx';

function NoteForm({ access, initial = '', submitLabel, onApplied, onAlreadyApproved, onCancel, autoFocus = false }) {
  const id = useId();
  const inputRef = useRef(null);
  const [note, setNote] = useState(initial);
  const [touched, setTouched] = useState(false);
  const [busy, setBusy] = useState(false);
  const [serverError, setServerError] = useState(null);
  const localError = noteError(note);
  const shownError = (touched && localError) || (serverError && errorText(serverError));

  const submit = async (e) => {
    e.preventDefault();
    setTouched(true);
    setServerError(null);
    if (localError) { inputRef.current?.focus(); return; }
    setBusy(true);
    try {
      const request = await access.apply(note.trim());
      onApplied(request);
    } catch (err) {
      setBusy(false);
      if (err?.code === 'ACCESS002') { onAlreadyApproved(); return; }
      setServerError(err);
      /* 처리 중 disabled였던 입력칸으로 포커스를 돌려 BODY로 빠지지 않게 한다 */
      requestAnimationFrame(() => inputRef.current?.focus());
    }
  };

  /* 한글 조합 중 Enter는 글자를 확정할 뿐 보내지 않는다 */
  const onKeyDown = (e) => {
    if (e.key === 'Enter' && (e.nativeEvent.isComposing || e.keyCode === 229)) e.preventDefault();
  };

  return (
    <form className="access-form" onSubmit={submit} noValidate>
      <div className="field">
        <label className="field-label" htmlFor={id}>누구인지 한 줄</label>
        <input
          ref={inputRef}
          id={id}
          autoFocus={autoFocus}
          className="input"
          type="text"
          value={note}
          disabled={busy}
          autoComplete="off"
          enterKeyHint="send"
          placeholder="예) 리뷰 노트를 소개받은 친구예요"
          aria-invalid={shownError ? true : undefined}
          aria-describedby={`${id}-foot`}
          onChange={(e) => { setNote(e.target.value.replace(/[\r\n]+/g, ' ')); setServerError(null); }}
          onBlur={() => setTouched(true)}
          onKeyDown={onKeyDown}
        />
        <div className="field-foot" id={`${id}-foot`}>
          {shownError
            ? <span className="field-error" role="alert"><span aria-hidden="true">! </span>{shownError}</span>
            : <span className="field-hint">관리자가 알아볼 수 있게 이름이나 관계를 적어 주세요.</span>}
          <span className="field-count">{noteLength(note)}/{NOTE_MAX}</span>
        </div>
      </div>
      <div className="form-actions">
        <button type="submit" className="btn btn-primary" disabled={busy}>{busy ? '보내는 중…' : submitLabel}</button>
        {onCancel && <button type="button" className="btn btn-secondary" disabled={busy} onClick={onCancel}>그만두기</button>}
      </div>
    </form>
  );
}

export function AccessGate({ me, access, refreshing, onApplied, onRecheck }) {
  const view = accessView(me);
  const [editing, setEditing] = useState(false);
  const editButtonRef = useRef(null);
  const request = me?.request;
  const headingRef = useRef(null);
  const lastSeen = useRef(null);

  /* 신청을 보내거나 다시 확인하면 누른 버튼이 사라지거나 막힌다. 포커스가 BODY로 빠졌으면 제목으로 옮긴다(처음 열 때는 두지 않는다) */
  useEffect(() => {
    const seen = [view, me, refreshing, editing];
    const first = lastSeen.current === null;
    const same = !first && seen.every((v, i) => v === lastSeen.current[i]);
    lastSeen.current = seen;
    if (first || same) return;
    const active = document.activeElement;
    if (!active || active === document.body) headingRef.current?.focus();
  }, [view, me, refreshing, editing]);

  const applied = (req) => { setEditing(false); onApplied(req); };

  if (view === 'pending') {
    return (
      <section className="card access-card" aria-busy={refreshing}>
        {refreshing && <ProgressBar label="신청 상태 다시 확인 중" />}
        <h1 className="page-title" tabIndex={-1} ref={headingRef}>관리자 승인을 기다리고 있어요</h1>
        <p className="muted">승인되면 바로 리뷰 노트를 쓸 수 있어요. 승인 뒤 "다시 확인"을 눌러 주세요.</p>
        <dl className="access-detail">
          <div><dt>보낸 한 줄</dt><dd className="access-note">{request?.note ?? ''}</dd></div>
          <div><dt>신청 시각</dt><dd>{requestedAt(request) || '—'}</dd></div>
        </dl>
        {editing ? (
          <NoteForm
            access={access}
            initial={request?.note ?? ''}
            submitLabel="고쳐 보내기"
            autoFocus
            onApplied={applied}
            onAlreadyApproved={onRecheck}
            onCancel={() => { setEditing(false); requestAnimationFrame(() => editButtonRef.current?.focus()); }}
          />
        ) : (
          <div className="form-actions">
            <button type="button" className="btn btn-primary" disabled={refreshing} onClick={onRecheck}>
              {refreshing ? '확인하는 중…' : '다시 확인'}
            </button>
            <button type="button" className="btn btn-secondary" ref={editButtonRef} onClick={() => setEditing(true)}>한 줄 고치기</button>
          </div>
        )}
      </section>
    );
  }

  const past = view === 'reapply' ? pastResultText(me) : '';
  return (
    <section className="card access-card">
      <h1 className="page-title" tabIndex={-1} ref={headingRef}>리뷰 노트 사용 신청</h1>
      <p>리뷰 노트는 관리자가 승인한 사람만 쓸 수 있어요. 누구인지 한 줄로 적어 신청해 주세요.</p>
      {past && <Notice tone="info">{past}</Notice>}
      <NoteForm access={access} submitLabel="신청하기" onApplied={applied} onAlreadyApproved={onRecheck} />
    </section>
  );
}
