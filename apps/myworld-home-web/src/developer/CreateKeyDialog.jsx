/**
 * @작성자 : zemnnni
 * @파일명 : CreateKeyDialog
 * @작성일 : 2026-12-31
 * @설명 : 키를 만들고, 만든 키의 원문을 한 번 보이는 창. 두 단계를 창 하나로 그려 닫으면 포커스가 창을 연 단추로 돌아간다.
 *        비밀번호와 원문은 이 컴포넌트의 상태에만 있다. 비밀번호는 보내면서 지우고, 원문은 창이 닫히면 함께 사라진다.
 *        원문이 보이는 동안에는 바탕 누름과 Escape로 닫지 않는다. 다시 볼 수 없는 값이라 "닫기"로만 닫는다.
 *
 * Props:
 *   scopes         — 고를 수 있는 일(서버의 목록 그대로)
 *   onClose        — 만들지 않고 닫기
 *   onCreatedClose — 만든 키를 본 뒤 닫기
 *   onLost         — 답을 받지 못해 키가 만들어졌는지 모를 때
 */
import React, { useEffect, useId, useRef, useState } from 'react';
import { Dialog } from '@myworld/ui-common';
import { API_URL } from '../config.js';
import CopyBlock from './CopyBlock.jsx';
import Warning from './Warning.jsx';
import { API_KEYS_PATH, REQUEST_LIMIT_MS, checkForm, createFailure, ignoreHeldEnter, initialScopes, sendExample } from './apiKeys.js';

export default function CreateKeyDialog({ api, scopes, onClose, onCreatedClose, onLost }) {
  const [name, setName] = useState('');
  const [chosen, setChosen] = useState(() => initialScopes(scopes));
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  /* { field: 'name' | 'scopes' | 'password' | null, message } */
  const [failure, setFailure] = useState(null);
  const [created, setCreated] = useState(null);
  const id = useId();
  const sending = useRef(false);
  const formRef = useRef(null);
  const nameRef = useRef(null);
  const scopeRef = useRef(null);
  const passwordRef = useRef(null);
  const errorRef = useRef(null);
  const copyRef = useRef(null);

  useEffect(() => {
    if (!failure) return;
    const target = { name: nameRef, scopes: scopeRef, password: passwordRef }[failure.field] ?? errorRef;
    target.current?.focus();
  }, [failure]);

  useEffect(() => { if (created) copyRef.current?.focus(); }, [created]);

  const submit = async (e) => {
    e.preventDefault();
    /* 상태는 다음 그리기에 바뀌므로 거듭 누른 것은 ref로 막는다 */
    if (sending.current) return;
    const invalid = checkForm({ name, chosen, password });
    if (invalid) {
      setFailure(invalid);
      return;
    }
    sending.current = true;
    /* 곧 잠길 칸에서 포커스가 창 밖으로 빠지지 않게 창 자체로 옮긴다 */
    formRef.current.closest('[role="dialog"]').focus();
    setBusy(true);
    setFailure(null);
    setPassword('');
    try {
      const answer = await api.post(API_KEYS_PATH, { name: name.trim(), scopes: chosen, password }, { signal: AbortSignal.timeout(REQUEST_LIMIT_MS) });
      if (answer?.key) setCreated({ name: answer.name, key: answer.key });
      else onLost();
    } catch (err) {
      const failed = createFailure(err);
      if (failed.lost) onLost();
      else setFailure(failed);
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };

  if (created) {
    /* 창이 그대로 남아 제목과 경고가 저절로 읽히지 않는다. 포커스를 받는 복사 단추의 설명으로 읽힌다. 원문은 넣지 않는다 */
    const titleId = `${id}-done-title`;
    const onceId = `${id}-done-once`;
    return (
      <Dialog title={<span id={titleId}>키를 만들었어요</span>} actions={<button type="button" className="dev-btn" onClick={onCreatedClose}>닫기</button>}>
        <div className="dev-form">
          <p className="dev-key-name">{created.name}</p>
          <Warning id={onceId}>이 창을 닫으면 다시 볼 수 없어요.</Warning>
          <CopyBlock text={created.key} label="키 복사" buttonRef={copyRef} describedBy={`${titleId} ${onceId}`} />
          <h3 className="dev-subtitle">알림 보내기 예시</h3>
          <CopyBlock text={sendExample(API_URL, created.key)} label="예시 복사" />
        </div>
      </Dialog>
    );
  }

  const failedAt = (field) => failure?.field === field;
  const errorId = (field) => `${id}-${field}-error`;
  const errorProps = (field) => (failedAt(field) ? { 'aria-invalid': true, 'aria-describedby': errorId(field) } : {});
  const errorLine = (field) => failedAt(field) && <Warning id={errorId(field)} role="alert">{failure.message}</Warning>;
  const toggle = (scope) => setChosen((now) => (now.includes(scope) ? now.filter((s) => s !== scope) : [...now, scope]));

  return (
    <Dialog title="새 키 만들기" onClose={onClose} busy={busy}>
      <form ref={formRef} onSubmit={submit} onKeyDown={ignoreHeldEnter} noValidate>
        <fieldset className="dev-form" disabled={busy}>
          <div className="dev-field">
            <label htmlFor={`${id}-name`}>이름</label>
            <input
              id={`${id}-name`} ref={nameRef} className="dev-input" type="text" autoComplete="off" required
              placeholder="예: 집 PC 백업" value={name} onChange={(e) => setName(e.target.value)} {...errorProps('name')}
            />
            {errorLine('name')}
          </div>
          <fieldset className="dev-field" aria-describedby={failedAt('scopes') ? errorId('scopes') : undefined}>
            <legend>할 수 있는 일</legend>
            {scopes.map((s, i) => (
              <label key={s.scope} className="dev-check">
                <input type="checkbox" ref={i === 0 ? scopeRef : undefined} checked={chosen.includes(s.scope)} onChange={() => toggle(s.scope)} />
                <span>{s.description}</span>
              </label>
            ))}
            {errorLine('scopes')}
          </fieldset>
          <div className="dev-field">
            <label htmlFor={`${id}-password`}>지금 비밀번호</label>
            <input
              id={`${id}-password`} ref={passwordRef} className="dev-input" type="password" autoComplete="current-password" required
              value={password} onChange={(e) => setPassword(e.target.value)} {...errorProps('password')}
            />
            {errorLine('password')}
          </div>
          {failedAt(null) && <Warning ref={errorRef} role="alert" tabIndex={-1}>{failure.message}</Warning>}
          <p className="dev-hint">키가 만들어지면 알림으로 알려 드려요.</p>
          <div className="dev-actions">
            <button type="button" className="dev-btn" onClick={onClose}>취소</button>
            <button type="submit" className="dev-btn dev-btn-primary">{busy ? '만드는 중…' : '만들기'}</button>
          </div>
        </fieldset>
      </form>
    </Dialog>
  );
}
