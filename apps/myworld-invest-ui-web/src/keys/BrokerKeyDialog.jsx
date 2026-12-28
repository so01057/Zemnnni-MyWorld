/**
 * @작성자 : zemnnni
 * @파일명 : BrokerKeyDialog
 * @작성일 : 2026-12-25
 * @설명 : 토스증권 API 키 관리 창. 증권사는 고르지 않는다(토스 고정).
 *        옛 증권사 키 줄은 "지원하지 않음"으로 보이고 지우기만 된다.
 *        계좌번호는 적지 않는다. 토스가 준 계좌가 둘 이상일 때만 고르는 칸이 보인다
 *        (GET /broker-keys/{id}/accounts, 계좌 종류 이름과 끝 네 자리만 온다).
 *        목록의 명칭을 누르면 그 자리에서 명칭만 바로 고친다(PATCH /broker-keys/{id}/nickname. Enter 저장, Escape 취소).
 *        키를 저장한 뒤에는 계좌 목록 조회로 토스가 받는 키인지 확인한다(keyCheck.js). 확인하는 동안에도 창을 닫을 수 있고,
 *        닫거나 다른 키로 옮기면 요청을 끊는다. 확인하지 못한 키는 창이 열려 있는 동안 기억해 다음 저장 때 다시 확인한다.
 *        누른 버튼이 사라지는 자리(명칭 고치기 저장·취소, 키 고치기 취소, 지우기)는 포커스를 남은 자리로 옮긴다.
 */
import { useEffect, useRef, useState } from 'react';
import { Dialog, OnboardingGuide, errorMessage, prefersReducedMotion } from '@myworld/ui-common';
import ConfirmDialog from '../common/ConfirmDialog.jsx';
import Field from '../common/Field.jsx';
import BrokerBadge from '../dashboard/BrokerBadge.jsx';
import { ACCOUNT_FALLBACK_NOTICE } from '../dashboard/positionDisplay.js';
import { INVEST_BASIS_NOTE } from '../holdings/manualHolding.js';
import { BROKER_KEY_TOUR_STEPS } from '../tour/tourSteps.js';
import {
  EMPTY_KEY_FORM, KEY_CHECKING, accountOptionText, changesCredentials, keyBody, keyCheckNotice, keyCheckWarning, keyFailure,
  needsAccountChoice, nicknameError, nicknameOf, selectedAccountSeq, splitKeys, validateKeyForm,
} from './brokerKeyForm.js';
import { checkKey } from './keyCheck.js';
import { focusAfterRemoval, focusWhenShown, usePendingFocus } from '../common/focusAfter.js';
import '../dialogs.css';

const TOSS_DEV_URL = 'https://developers.tossinvest.com';
const NO_ACCOUNTS = { status: 'idle', list: [], message: '' };

const ACCOUNTS_FAILED = '계좌 목록을 불러오지 못했습니다.';

function Alert({ children }) {
  return (
    <p className="dlg-alert" role="alert">
      <span className="error-notice-icon" aria-hidden="true">!</span>
      <span>{children}</span>
    </p>
  );
}

export default function BrokerKeyDialog({ keys, investApi, onClose, onChanged, onOpenManual }) {
  const [form, setForm] = useState(EMPTY_KEY_FORM);
  const [editKey, setEditKey] = useState(null); /* null = 새 키, 그 밖 = 고칠 키 */
  const [errors, setErrors] = useState({});
  const [message, setMessage] = useState('');
  const [notice, setNotice] = useState('');
  const [saving, setSaving] = useState(false);
  const [accounts, setAccounts] = useState(NO_ACCOUNTS);
  const [accountSeq, setAccountSeq] = useState('');
  const [deleteTarget, setDeleteTarget] = useState(null);
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState('');
  const [rename, setRename] = useState(null); /* null 또는 { id, value, saving, error } */
  const [checking, setChecking] = useState(false);
  const [checkNote, setCheckNote] = useState(''); /* 확인하는 중, 다시 확인한 결과 */
  /* 이 창이 열려 있는 동안 확인되지 않은 키 { 키 id: 경고 글 }. 확인이 끝나기 전에는 빈 글이다 */
  const [unconfirmed, setUnconfirmed] = useState({});
  const [failedChecks, setFailedChecks] = useState(0);
  const request = useRef(null); /* 지금 읽는 계좌 목록을 끊는 AbortController */
  const closed = useRef(false);
  const latestForm = useRef(form);
  latestForm.current = form;
  const checkRef = useRef(null); /* 확인 결과 묶음: 경고, "다시 확인", 그 결과 한 줄 */
  const formRef = useRef(null);
  const bodyRef = useRef(null);
  const setPendingFocus = usePendingFocus();
  const within = (selector) => bodyRef.current?.querySelector(selector) ?? null;
  const focusNext = (selector) => setPendingFocus(focusWhenShown(() => within(selector)));

  const { supported, unsupported } = splitKeys(keys);
  const set = (key) => (e) => setForm((f) => ({ ...f, [key]: e.target.value }));

  /* 창을 닫으면 확인 요청도 끊는다. 늦게 온 결과는 checkKey가 stale로 준다 */
  useEffect(() => {
    closed.current = false;
    return () => { closed.current = true; request.current?.abort(); };
  }, []);

  /* 확인하지 못했다는 글이 나올 때마다 창 안에서 경고와 "다시 확인"의 결과까지 모두 보이게 한다. 포커스는 옮기지 않는다 */
  useEffect(() => {
    if (failedChecks === 0) return;
    checkRef.current?.scrollIntoView({ block: 'nearest', behavior: prefersReducedMotion() ? 'auto' : 'smooth' });
  }, [failedChecks]);

  const forget = (id) => setUnconfirmed((map) => Object.fromEntries(Object.entries(map).filter(([key]) => key !== id)));

  const stopReading = () => {
    request.current?.abort();
    request.current = null;
    setChecking(false); setCheckNote('');
  };

  /*
   * 키의 계좌 목록을 읽는다. 둘 이상이면 고르는 칸이 보인다. 앞서 읽던 것은 끊는다.
   * 읽히면 토스가 받는 키이므로 "확인 안 됨"을 지운다. 실패를 알리는 일은 부르는 쪽이 한다.
   */
  const readAccounts = async (key) => {
    stopReading();
    const mine = new AbortController();
    request.current = mine;
    setAccounts({ status: 'loading', list: [], message: '' });
    const result = await checkKey((signal) => investApi.listBrokerKeyAccounts(key.id, { signal }), { signal: mine.signal });
    if (result.stale) return result;
    request.current = null;
    setAccounts(result.ok ? { status: 'ready', list: result.list, message: '' } : NO_ACCOUNTS);
    if (result.ok) {
      setAccountSeq(selectedAccountSeq(result.list, key.accountNo));
      forget(key.id);
    }
    return result;
  };

  /* 같은 키를 다시 본 것이면(again) 앞서 알게 된 "거절"을 "지금은 확인하지 못함"으로 덮지 않는다 */
  const failCheck = (key, result, again) => {
    setUnconfirmed((map) => ({ ...map, [key.id]: (again && !result.rejected && map[key.id]) || keyCheckWarning(result) }));
    setFailedChecks((n) => n + 1);
  };

  const startEdit = async (key) => {
    setEditKey(key);
    setForm({ nickname: key.nickname ?? '', appKey: '', appSecret: '' });
    setErrors({}); setMessage(''); setNotice('');
    formRef.current?.querySelector('input')?.focus();
    const wasUnconfirmed = key.id in unconfirmed;
    const result = await readAccounts(key);
    if (result.stale || result.ok) return;
    if (wasUnconfirmed) failCheck(key, result, true);
    else setAccounts({ status: 'failed', list: [], message: result.timedOut ? ACCOUNTS_FAILED : errorMessage(result.error, ACCOUNTS_FAILED) });
  };

  const reset = () => {
    stopReading();
    setEditKey(null); setForm(EMPTY_KEY_FORM); setErrors({}); setMessage('');
    setAccounts(NO_ACCOUNTS); setAccountSeq('');
  };

  /* 취소 버튼은 누르면 사라진다. 고치던 키의 "고치기" 버튼으로 돌아간다 */
  const cancelEdit = () => {
    if (editKey) focusNext(`[data-key-edit="${editKey.id}"]`);
    reset();
  };

  /* 명칭 바로 고치기 */
  const startRename = (key) => {
    setRename({ id: key.id, value: key.nickname ?? '', saving: false, error: '' });
    focusNext(`[data-key-rename-input="${key.id}"]`);
  };
  const endRename = (id) => {
    setRename(null);
    focusNext(`[data-key-name="${id}"]`);
  };
  const saveRename = async () => {
    if (!rename || rename.saving) return;
    const { id } = rename;
    const tooLong = nicknameError(rename.value);
    if (tooLong) { setRename((r) => ({ ...r, error: tooLong })); return; }
    setRename((r) => ({ ...r, saving: true, error: '' }));
    try {
      await investApi.updateBrokerKeyNickname(id, nicknameOf(rename.value));
      onChanged?.();
      endRename(id);
    } catch (err) {
      setRename((r) => (r?.id === id ? { ...r, saving: false, error: err?.fields?.nickname || errorMessage(err, '명칭을 고치지 못했습니다.') } : r));
    }
  };
  const renameKeyDown = (e) => {
    if (e.nativeEvent.isComposing) return;
    if (e.key === 'Enter') { e.preventDefault(); saveRename(); }
    /* Escape는 창을 닫지 않고 명칭 고치기만 그만둔다(Dialog는 이미 쓰인 Escape를 건너뛴다) */
    if (e.key === 'Escape') { e.preventDefault(); if (!rename?.saving) endRename(rename.id); }
  };

  /* 저장한 키를 그대로 고치기 상태로 둔다(App Key·App Secret 칸은 비운다) */
  const keepEditing = (key, nickname) => {
    setEditKey(key);
    setForm({ nickname: key.nickname ?? nickname, appKey: '', appSecret: '' });
  };

  /*
   * 저장된 키를 토스에 확인한다. 저장은 끝났으므로 그동안 창을 닫을 수 있고, 확인될 때까지 "확인 안 됨"으로 기억한다.
   * 확인하는 사이 사용자가 칸을 고쳤으면(지금 폼이 baseline과 다르면) 성공해도 폼을 비우지 않는다.
   */
  const confirmKey = async (key, cause, { nicknameChanged = false, baseline } = {}) => {
    if (cause !== 'recheck') setUnconfirmed((map) => ({ ...map, [key.id]: '' }));
    const reading = readAccounts(key);
    setChecking(true);
    setCheckNote(KEY_CHECKING);
    const result = await reading;
    if (result.stale) return;
    setChecking(false);
    setCheckNote(result.ok ? '' : keyCheckNotice(cause, false, nicknameChanged));
    if (!result.ok) { failCheck(key, result, cause === 'recheck'); return; }
    if (cause === 'created' && needsAccountChoice(result.list)) {
      setNotice('키를 등록했습니다. 계좌가 여러 개라 쓸 계좌를 골라 주세요.');
      return;
    }
    const now = latestForm.current;
    const touched = Object.keys(EMPTY_KEY_FORM).some((field) => now[field] !== baseline[field]);
    if (!touched) reset();
    setNotice(keyCheckNotice(cause, true, nicknameChanged));
  };

  const save = async (e) => {
    e.preventDefault();
    if (saving) return;
    const found = validateKeyForm(form, Boolean(editKey));
    if (Object.keys(found).length > 0) { setErrors(found); setMessage(''); return; }
    stopReading();
    setSaving(true); setErrors({}); setMessage(''); setNotice('');
    const chosen = editKey && needsAccountChoice(accounts.list) ? accountSeq : '';
    const body = keyBody(form, chosen);
    let saved;
    try {
      saved = editKey ? (await investApi.updateBrokerKey(editKey.id, body)) ?? editKey : await investApi.createBrokerKey(body);
    } catch (err) {
      const shown = ['nickname', 'appKey', 'appSecret', ...(chosen ? ['accountNo'] : [])];
      const failure = keyFailure(err?.fields, errorMessage(err, '저장하지 못했습니다.'), shown);
      setErrors(failure.fields);
      setMessage(failure.message);
      return;
    } finally {
      setSaving(false);
    }
    onChanged?.();
    if (closed.current) return;
    const credentials = changesCredentials(body);
    const cause = !editKey ? 'created' : credentials ? 'edited' : 'recheck';
    /* 확인된 키의 명칭·계좌만 바꾸면 토스를 부르지 않는다 */
    if (!saved?.id || (cause === 'recheck' && !(editKey.id in unconfirmed))) {
      reset();
      setNotice(editKey ? '키를 고쳤습니다.' : '키를 등록했습니다.');
      return;
    }
    keepEditing(saved, body.nickname);
    await confirmKey(saved, cause, {
      nicknameChanged: Boolean(editKey) && body.nickname !== nicknameOf(editKey.nickname),
      baseline: { nickname: saved.nickname ?? body.nickname, appKey: '', appSecret: '' },
    });
  };

  /* "다시 확인": 칸에 적은 값은 보내지 않고 저장된 키만 다시 본다. 성공하면 버튼이 사라지므로 포커스를 창 자체에 둔다 */
  const recheck = () => {
    if (checking) return;
    setNotice('');
    setPendingFocus(focusAfterRemoval(
      () => within('[data-key-recheck]'),
      () => bodyRef.current?.closest('[role="dialog"]') ?? null,
    ));
    confirmKey(editKey, 'recheck', { baseline: { nickname: editKey.nickname ?? '', appKey: '', appSecret: '' } });
  };

  const confirmDelete = async () => {
    setDeleting(true); setDeleteError('');
    try {
      const { id } = deleteTarget;
      await investApi.deleteBrokerKey(id);
      if (editKey?.id === id) reset();
      forget(id);
      if (rename?.id === id) setRename(null);
      /* 확인 창을 연 "지우기" 버튼은 줄과 함께 사라진다. 줄이 없어지면 포커스를 창 자체에 둔다 */
      setPendingFocus(focusAfterRemoval(
        () => within(`[data-key-row="${id}"]`),
        () => bodyRef.current?.closest('[role="dialog"]') ?? null,
      ));
      setDeleteTarget(null);
      onChanged?.();
    } catch (err) {
      setDeleteError(errorMessage(err, '지우지 못했습니다.'));
    } finally {
      setDeleting(false);
    }
  };

  const askDelete = (key) => { setDeleteError(''); setDeleteTarget(key); };
  const nameOf = (key) => key.nickname || '이름 없는 키';
  const warning = editKey ? unconfirmed[editKey.id] : '';

  return (
    <>
      <Dialog title="토스증권 API 키 관리" onClose={onClose} busy={saving} wide closeButton portal={false} escapeCapture={false}>
        <div className="dlg-root dlg-body" ref={bodyRef}>
          <div className="dlg-note-row">
            <p className="dlg-note">{INVEST_BASIS_NOTE}</p>
            <OnboardingGuide steps={BROKER_KEY_TOUR_STEPS} />
          </div>

          {supported.length > 0 && (
            <section aria-label="등록한 토스증권 키">
              <h3 className="dlg-section-title">등록한 키 <span className="dlg-count">{supported.length}개</span></h3>
              <ul className="bk-list">
                {supported.map((key) => (
                  <li key={key.id} className="bk-item" data-key-row={key.id}>
                    <div className="bk-item-text">
                      {rename?.id === key.id ? (
                        <div className="bk-rename">
                          <input
                            type="text" className="dlg-input" autoComplete="off" placeholder="계좌 명칭 입력"
                            aria-label={`${nameOf(key)} 명칭`}
                            aria-invalid={rename.error ? true : undefined}
                            aria-describedby={rename.error ? `bk-rename-error-${key.id}` : undefined}
                            data-key-rename-input={key.id}
                            value={rename.value}
                            onChange={(e) => setRename((r) => ({ ...r, value: e.target.value }))}
                            onKeyDown={renameKeyDown}
                          />
                          <div className="bk-rename-actions">
                            <button type="button" className="btn-secondary dlg-btn" aria-disabled={rename.saving}
                              onClick={() => { if (!rename.saving) endRename(key.id); }}>취소</button>
                            <button type="button" className="btn-primary dlg-btn" aria-disabled={rename.saving} onClick={saveRename}>
                              {rename.saving ? '저장 중…' : '명칭 저장'}
                            </button>
                          </div>
                          {rename.error && (
                            <p className="dlg-field-error" id={`bk-rename-error-${key.id}`} role="alert">
                              <span className="error-notice-icon" aria-hidden="true">!</span>
                              <span>{rename.error}</span>
                            </p>
                          )}
                        </div>
                      ) : (
                        <div className="bk-item-name">
                          <BrokerBadge brokerCode={key.brokerCode} small />
                          <button type="button" className="bk-name-btn" data-key-name={key.id} onClick={() => startRename(key)}
                            aria-label={`${nameOf(key)} 명칭 고치기`}>
                            <span className={key.nickname ? 'bk-name-text' : 'bk-name-text bk-name-empty'}>{key.nickname || '명칭 없음'}</span>
                            <span className="bk-name-hint" aria-hidden="true">명칭 고치기</span>
                          </button>
                        </div>
                      )}
                      <span className="bk-item-masked">{key.appKeyMasked}</span>
                      {unconfirmed[key.id] && <span className="bk-unsupported">확인 안 됨</span>}
                      {key.accountFallback === true && <p className="dlg-hint">{ACCOUNT_FALLBACK_NOTICE}</p>}
                    </div>
                    <div className="bk-item-actions">
                      <button type="button" className="btn-secondary dlg-btn" data-key-edit={key.id} onClick={() => startEdit(key)}
                        aria-label={`${nameOf(key)} 고치기`}>고치기</button>
                      <button type="button" className="dlg-btn dlg-btn-danger" onClick={() => askDelete(key)}
                        aria-label={`${nameOf(key)} 지우기`}>지우기</button>
                    </div>
                  </li>
                ))}
              </ul>
            </section>
          )}

          {unsupported.length > 0 && (
            <section aria-label="지원하지 않는 증권사 키">
              <h3 className="dlg-section-title">지원하지 않는 증권사 키 <span className="dlg-count">{unsupported.length}개</span></h3>
              <p className="dlg-hint">이 증권사는 더 지원하지 않습니다. 키를 지우고 종목을 직접 입력해 주세요.</p>
              <ul className="bk-list">
                {unsupported.map((key) => (
                  <li key={key.id} className="bk-item" data-key-row={key.id}>
                    <div className="bk-item-text">
                      <div className="bk-item-name">
                        <BrokerBadge brokerCode={key.brokerCode} small />
                        <span>{nameOf(key)}</span>
                      </div>
                      <span className="bk-unsupported">지원하지 않음</span>
                    </div>
                    <div className="bk-item-actions">
                      <button type="button" className="dlg-btn dlg-btn-danger" onClick={() => askDelete(key)}
                        aria-label={`${nameOf(key)} 지우기`}>지우기</button>
                    </div>
                  </li>
                ))}
              </ul>
              {onOpenManual && (
                <div className="dlg-toolbar">
                  <button type="button" className="btn-secondary dlg-btn" onClick={onOpenManual}>보유 종목 직접 입력</button>
                </div>
              )}
            </section>
          )}

          <form className="dlg-form" noValidate onSubmit={save} ref={formRef}>
            <h3 className="dlg-section-title">{editKey ? '키 고치기' : '새 토스증권 키 등록'}</h3>
            <p className="dlg-status" role="status">{notice}</p>
            {!editKey && (
              <>
                <p className="dlg-hint">실시간 잔고·시세·차트를 토스증권 Open API로 받습니다.</p>
                <a className="dlg-link" href={TOSS_DEV_URL} target="_blank" rel="noopener noreferrer">토스 API 키 발급 방법 ↗</a>
              </>
            )}
            {editKey && <p className="dlg-hint">App Key와 App Secret을 비워 두면 지금 값을 그대로 씁니다.</p>}

            <div data-tour="key-nickname">
              <Field label="계좌 명칭" error={errors.nickname} hint="예: 토스 ISA, 토스 연금저축">
                {(field) => <input {...field} type="text" className="dlg-input" autoComplete="off" value={form.nickname} onChange={set('nickname')} />}
              </Field>
            </div>
            <div className="dlg-form" data-tour="key-appkey">
              <Field label="App Key" error={errors.appKey}>
                {(field) => (
                  <input {...field} type="text" className="dlg-input" autoComplete="off" spellCheck={false}
                    placeholder={editKey ? '바꿀 때만 적습니다' : ''} value={form.appKey} onChange={set('appKey')} />
                )}
              </Field>
              <Field label="App Secret" error={errors.appSecret}>
                {(field) => (
                  <input {...field} type="password" className="dlg-input" autoComplete="off"
                    placeholder={editKey ? '바꿀 때만 적습니다' : ''} value={form.appSecret} onChange={set('appSecret')} />
                )}
              </Field>
            </div>

            {editKey && !checking && accounts.status === 'loading' && <p className="dlg-hint" role="status">계좌 목록을 불러오는 중…</p>}
            {editKey && accounts.status === 'failed' && <Alert>{accounts.message}</Alert>}
            {editKey && needsAccountChoice(accounts.list) && (
              <Field label="계좌" error={errors.accountNo} hint="이 키로 볼 계좌를 고릅니다.">
                {(field) => (
                  <select {...field} className="dlg-input" value={accountSeq} onChange={(e) => setAccountSeq(e.target.value)}>
                    {accounts.list.map((account) => (
                      <option key={account.accountSeq} value={account.accountSeq}>{accountOptionText(account)}</option>
                    ))}
                  </select>
                )}
              </Field>
            )}

            {message && <Alert>{message}</Alert>}
            <div className="bk-check" ref={checkRef}>
              {warning && (
                <div className="bk-warning">
                  <Alert>{warning}</Alert>
                  <button type="button" className="btn-secondary dlg-btn" data-key-recheck="" aria-disabled={checking} onClick={recheck}>다시 확인</button>
                </div>
              )}
              <p className="dlg-status" role="status">{checkNote}</p>
            </div>

            <div className="dlg-actions">
              {editKey && <button type="button" className="btn-secondary dlg-btn" aria-disabled={saving} onClick={() => { if (!saving) cancelEdit(); }}>취소</button>}
              <button type="submit" className="btn-primary dlg-btn" disabled={saving}>
                {saving ? '저장 중…' : editKey ? '고친 내용 저장' : '등록'}
              </button>
            </div>
          </form>
        </div>
      </Dialog>
      {deleteTarget && (
        <ConfirmDialog
          title="이 키를 지울까요?"
          busy={deleting}
          error={deleteError}
          onConfirm={confirmDelete}
          onCancel={() => setDeleteTarget(null)}
        >
          {`${nameOf(deleteTarget)} 키를 지웁니다. 이 키로 보던 계좌는 대시보드에서 빠집니다.`}
        </ConfirmDialog>
      )}
    </>
  );
}
