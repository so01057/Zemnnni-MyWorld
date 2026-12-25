/**
 * @작성자 : zemnnni
 * @파일명 : BrokerKeyDialog
 * @작성일 : 2026-12-25
 * @설명 : 토스증권 API 키 관리 창. 증권사는 고르지 않는다(토스 고정).
 *        옛 증권사 키 줄은 "지원하지 않음"으로 보이고 지우기만 된다.
 *        계좌번호는 적지 않는다. 토스가 준 계좌가 둘 이상일 때만 고르는 칸이 보인다
 *        (GET /broker-keys/{id}/accounts, 계좌 종류 이름과 끝 네 자리만 온다).
 */
import { useEffect, useRef, useState } from 'react';
import { Dialog, OnboardingGuide, errorMessage } from '@myworld/ui-common';
import ConfirmDialog from '../common/ConfirmDialog.jsx';
import Field from '../common/Field.jsx';
import BrokerBadge from '../dashboard/BrokerBadge.jsx';
import { ACCOUNT_FALLBACK_NOTICE } from '../dashboard/positionDisplay.js';
import { INVEST_BASIS_NOTE } from '../holdings/manualHolding.js';
import { BROKER_KEY_TOUR_STEPS } from '../tour/tourSteps.js';
import {
  EMPTY_KEY_FORM, accountOptionText, keyBody, needsAccountChoice, selectedAccountSeq, splitKeys, validateKeyForm,
} from './brokerKeyForm.js';
import '../dialogs.css';

const TOSS_DEV_URL = 'https://developers.tossinvest.com';
const NO_ACCOUNTS = { status: 'idle', list: [], message: '' };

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
  const turn = useRef(0);
  const formRef = useRef(null);

  const { supported, unsupported } = splitKeys(keys);
  const set = (key) => (e) => setForm((f) => ({ ...f, [key]: e.target.value }));

  useEffect(() => () => { turn.current += 1; }, []);

  /* 고칠 키의 계좌 목록을 읽는다. 둘 이상이면 고르는 칸이 보인다 */
  const loadAccounts = async (key) => {
    const mine = ++turn.current;
    setAccounts({ status: 'loading', list: [], message: '' });
    try {
      const list = (await investApi.listBrokerKeyAccounts(key.id)) ?? [];
      if (mine !== turn.current) return list;
      setAccounts({ status: 'ready', list, message: '' });
      setAccountSeq(selectedAccountSeq(list, key.accountNo));
      return list;
    } catch (err) {
      if (mine === turn.current) setAccounts({ status: 'failed', list: [], message: errorMessage(err, '계좌 목록을 불러오지 못했습니다.') });
      return [];
    }
  };

  const startEdit = (key) => {
    setEditKey(key);
    setForm({ nickname: key.nickname ?? '', appKey: '', appSecret: '' });
    setErrors({}); setMessage(''); setNotice('');
    loadAccounts(key);
    formRef.current?.querySelector('input')?.focus();
  };

  const reset = () => {
    turn.current += 1;
    setEditKey(null); setForm(EMPTY_KEY_FORM); setErrors({}); setMessage('');
    setAccounts(NO_ACCOUNTS); setAccountSeq('');
  };

  const save = async (e) => {
    e.preventDefault();
    const found = validateKeyForm(form, Boolean(editKey));
    if (Object.keys(found).length > 0) { setErrors(found); setMessage(''); return; }
    setSaving(true); setErrors({}); setMessage(''); setNotice('');
    try {
      if (editKey) {
        const chosen = needsAccountChoice(accounts.list) ? accountSeq : '';
        await investApi.updateBrokerKey(editKey.id, keyBody(form, chosen));
        reset();
        setNotice('키를 고쳤습니다.');
        onChanged?.();
        return;
      }
      const created = await investApi.createBrokerKey(keyBody(form, ''));
      onChanged?.();
      /* 계좌가 둘 이상인 키는 등록에 이어 쓸 계좌를 고르게 한다. 하나뿐이거나 목록을 받지 못하면 여기서 끝난다 */
      const list = created?.id ? await loadAccounts(created) : [];
      if (needsAccountChoice(list)) {
        setEditKey(created);
        setForm({ nickname: created.nickname ?? '', appKey: '', appSecret: '' });
        setNotice('키를 등록했습니다. 계좌가 여러 개라 쓸 계좌를 골라 주세요.');
      } else {
        reset();
        setNotice('키를 등록했습니다.');
      }
    } catch (err) {
      setMessage(errorMessage(err, '저장하지 못했습니다.'));
    } finally {
      setSaving(false);
    }
  };

  const confirmDelete = async () => {
    setDeleting(true); setDeleteError('');
    try {
      await investApi.deleteBrokerKey(deleteTarget.id);
      if (editKey?.id === deleteTarget.id) reset();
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

  return (
    <>
      <Dialog title="토스증권 API 키 관리" onClose={onClose} busy={saving} wide closeButton portal={false}>
        <div className="dlg-body">
          <div className="dlg-note-row">
            <p className="dlg-note">{INVEST_BASIS_NOTE}</p>
            <OnboardingGuide steps={BROKER_KEY_TOUR_STEPS} />
          </div>

          {supported.length > 0 && (
            <section aria-label="등록한 토스증권 키">
              <h3 className="dlg-section-title">등록한 키 <span className="dlg-count">{supported.length}개</span></h3>
              <ul className="bk-list">
                {supported.map((key) => (
                  <li key={key.id} className="bk-item">
                    <div className="bk-item-text">
                      <div className="bk-item-name">
                        <BrokerBadge brokerCode={key.brokerCode} small />
                        <span>{nameOf(key)}</span>
                      </div>
                      <span className="bk-item-masked">{key.appKeyMasked}</span>
                      {key.accountFallback === true && <p className="dlg-hint">{ACCOUNT_FALLBACK_NOTICE}</p>}
                    </div>
                    <div className="bk-item-actions">
                      <button type="button" className="btn-secondary dlg-btn" onClick={() => startEdit(key)}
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
                  <li key={key.id} className="bk-item">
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
            {notice && <p className="dlg-status" role="status">{notice}</p>}
            {!editKey && (
              <>
                <p className="dlg-hint">실시간 잔고·시세·차트를 토스증권 Open API로 받습니다.</p>
                <a className="dlg-link" href={TOSS_DEV_URL} target="_blank" rel="noopener noreferrer">토스 API 키 발급 방법 ↗</a>
              </>
            )}
            {editKey && <p className="dlg-hint">App Key와 App Secret을 비워 두면 지금 값을 그대로 씁니다.</p>}

            <div data-tour="key-nickname">
              <Field label="계좌 명칭" hint="예: 토스 ISA, 토스 연금저축">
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

            {editKey && accounts.status === 'loading' && <p className="dlg-hint" role="status">계좌 목록을 불러오는 중…</p>}
            {editKey && accounts.status === 'failed' && <Alert>{accounts.message}</Alert>}
            {editKey && needsAccountChoice(accounts.list) && (
              <Field label="계좌" hint="이 키로 볼 계좌를 고릅니다.">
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

            <div className="dlg-actions">
              {editKey && <button type="button" className="btn-secondary dlg-btn" aria-disabled={saving} onClick={() => { if (!saving) reset(); }}>취소</button>}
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
