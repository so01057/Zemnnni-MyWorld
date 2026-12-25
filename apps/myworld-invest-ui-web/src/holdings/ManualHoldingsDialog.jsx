/**
 * @작성자 : zemnnni
 * @파일명 : ManualHoldingsDialog
 * @작성일 : 2026-12-25
 * @설명 : 보유 종목 직접 입력 관리 창. 목록에서 더하기·고치기·지우기(지우기는 한 번 더 묻는다)를 한다.
 *        입력 검사와 서버 오류를 칸에 잇는 판단은 manualHolding.js에 있다.
 *        묶음 이름·메모·종목 이름은 사용자가 적은 글자 그대로 온다. 모두 글자 노드로만 그리고
 *        HTML로 꽂거나 주소(href)·스타일(style) 속성에 넣지 않는다.
 */
import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { Dialog, errorMessage } from '@myworld/ui-common';
import ConfirmDialog from '../common/ConfirmDialog.jsx';
import Field from '../common/Field.jsx';
import {
  EMPTY_HOLDING_FORM, HOLDINGS_EMPTY_NOTE, INVEST_BASIS_NOTE, LABEL_MAX,
  avgPriceLabel, avgPriceText, groupByLabel, holdingFormOf, labelsOf, quantityText, saveFailure,
  stockOfSearchItem, validateHolding,
} from './manualHolding.js';
import '../dialogs.css';

function Alert({ children }) {
  return (
    <p className="dlg-alert" role="alert">
      <span className="error-notice-icon" aria-hidden="true">!</span>
      <span>{children}</span>
    </p>
  );
}

/* 목록. 사용자가 적은 값은 모두 글자로만 그린다 */
export function HoldingList({ rows, onEdit, onDelete }) {
  const groups = groupByLabel(rows);
  if (groups.length === 0) return <p className="dlg-empty">{HOLDINGS_EMPTY_NOTE}</p>;
  return (
    <div className="mh-groups">
      {groups.map((group) => (
        <section key={group.label} className="mh-group" aria-label={`${group.label} 묶음`}>
          <h3 className="mh-group-title">{group.label}</h3>
          <ul className="mh-list">
            {group.items.map((row) => (
              <li key={row.id} className="mh-item">
                <div className="mh-item-text">
                  <div className="mh-item-name">{row.stockName || row.stockCode}</div>
                  <div className="mh-item-meta">
                    <span>{row.stockCode}</span>
                    {row.market && <span>{row.market}</span>}
                    <span>{quantityText(row.quantity)}</span>
                    <span>평균 {avgPriceText(row.avgPrice, row.currency)}</span>
                  </div>
                  {row.memo && <p className="mh-item-memo">{row.memo}</p>}
                </div>
                <div className="mh-item-actions">
                  <button type="button" className="btn-secondary dlg-btn" onClick={() => onEdit(row)}
                    aria-label={`${row.stockName || row.stockCode} 고치기`}>고치기</button>
                  <button type="button" className="dlg-btn dlg-btn-danger" onClick={() => onDelete(row)}
                    aria-label={`${row.stockName || row.stockCode} 지우기`}>지우기</button>
                </div>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

/* 종목 고르기: 대시보드의 종목 검색과 같은 검색(GET /stocks/search)을 쓴다 */
function StockPicker({ investApi, stock, error, onPick }) {
  const [query, setQuery] = useState('');
  const [results, setResults] = useState(null);
  const [searching, setSearching] = useState(false);
  const timer = useRef(null);
  const latest = useRef(0);
  const listId = useId();

  useEffect(() => () => clearTimeout(timer.current), []);

  const search = (value) => {
    setQuery(value);
    clearTimeout(timer.current);
    const q = value.trim();
    if (!q) { setResults(null); setSearching(false); return; }
    setSearching(true);
    const turn = ++latest.current;
    timer.current = setTimeout(async () => {
      let found = [];
      try { found = (await investApi.searchStocks(q, 8)) ?? []; } catch { found = []; }
      if (turn !== latest.current) return;
      setResults(found);
      setSearching(false);
    }, 300);
  };

  if (stock) {
    return (
      <Field label="종목" error={error}>
        {(field) => (
          <div className="mh-stock-chosen">
            <div className="mh-stock-chosen-text">
              <span className="mh-item-name">{stock.name}</span>
              <span className="mh-item-meta">
                <span>{stock.stockCode}</span>
                {stock.market && <span>{stock.market}</span>}
                <span>{stock.currency === 'KRW' ? '원화' : '달러'}</span>
              </span>
            </div>
            <button type="button" className="btn-secondary dlg-btn" {...field} onClick={() => onPick(null)}>종목 바꾸기</button>
          </div>
        )}
      </Field>
    );
  }

  return (
    <Field label="종목" error={error} hint="종목 이름이나 코드로 찾아 고릅니다. 예: 삼성전자 · NVDA · 005930">
      {(field) => (
        <>
          <input
            {...field}
            type="text"
            className="dlg-input"
            role="combobox"
            aria-expanded={results !== null}
            aria-controls={listId}
            aria-autocomplete="list"
            autoComplete="off"
            placeholder="종목 검색"
            value={query}
            onChange={(e) => search(e.target.value)}
          />
          <div id={listId} className="mh-stock-results" role="listbox" aria-label="검색 결과">
            {searching && <p className="dlg-hint" role="status">찾는 중…</p>}
            {!searching && results !== null && results.length === 0 && <p className="dlg-hint" role="status">검색 결과가 없습니다</p>}
            {!searching && (results ?? []).map((item) => (
              <button
                key={item.stockCode}
                type="button"
                role="option"
                aria-selected="false"
                className="mh-stock-option"
                onClick={() => { onPick(stockOfSearchItem(item)); setQuery(''); setResults(null); }}
              >
                <span className="mh-item-name">{item.nameKr || item.nameEn || item.stockCode}</span>
                <span className="mh-item-meta"><span>{item.stockCode}</span>{item.market && <span>{item.market}</span>}</span>
              </button>
            ))}
          </div>
        </>
      )}
    </Field>
  );
}

function HoldingForm({ investApi, initial, editing, labels, saving, errors, message, onSubmit, onCancel }) {
  const [form, setForm] = useState(initial);
  const labelListId = useId();
  const set = (key) => (e) => setForm((f) => ({ ...f, [key]: e.target.value }));

  return (
    <form className="dlg-form" noValidate onSubmit={(e) => { e.preventDefault(); onSubmit(form); }}>
      <Field label="묶음 이름" error={errors.accountLabel} hint={`증권사나 계좌를 알아볼 이름입니다. ${LABEL_MAX}자까지. 예: 키움 일반`}>
        {(field) => (
          <>
            <input {...field} type="text" className="dlg-input" list={labelListId} autoComplete="off"
              value={form.accountLabel} onChange={set('accountLabel')} />
            <datalist id={labelListId}>
              {labels.map((label) => <option key={label} value={label} />)}
            </datalist>
          </>
        )}
      </Field>

      <StockPicker investApi={investApi} stock={form.stock} error={errors.stockCode}
        onPick={(stock) => setForm((f) => ({ ...f, stock }))} />

      <div className="dlg-field-pair">
        <Field label="수량 (주)" error={errors.quantity}>
          {(field) => (
            <input {...field} type="text" inputMode="numeric" className="dlg-input" autoComplete="off"
              value={form.quantity} onChange={set('quantity')} />
          )}
        </Field>
        <Field label={avgPriceLabel(form.stock)} error={errors.avgPrice}
          hint={form.stock ? '' : '종목을 고르면 그 종목의 통화로 적습니다.'}>
          {(field) => (
            <input {...field} type="text" inputMode="decimal" className="dlg-input" autoComplete="off"
              value={form.avgPrice} onChange={set('avgPrice')} />
          )}
        </Field>
      </div>

      <Field label="메모 (선택)" error={errors.memo}>
        {(field) => <textarea {...field} className="dlg-input dlg-textarea" rows={2} value={form.memo} onChange={set('memo')} />}
      </Field>

      {message && <Alert>{message}</Alert>}

      <div className="dlg-actions">
        <button type="button" className="btn-secondary dlg-btn" aria-disabled={saving} onClick={() => { if (!saving) onCancel(); }}>취소</button>
        <button type="submit" className="btn-primary dlg-btn" disabled={saving}>
          {saving ? '저장 중…' : editing ? '고친 내용 저장' : '더하기'}
        </button>
      </div>
    </form>
  );
}

export default function ManualHoldingsDialog({ investApi, onClose, onChanged }) {
  const [rows, setRows] = useState(null);
  const [loadError, setLoadError] = useState('');
  const [editing, setEditing] = useState(null); /* null = 목록, 'new' = 새 줄, 그 밖 = 고칠 줄 */
  const [errors, setErrors] = useState({});
  const [message, setMessage] = useState('');
  const [saving, setSaving] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState(null);
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState('');

  const load = useCallback(async () => {
    try {
      setRows((await investApi.listManualHoldings()) ?? []);
      setLoadError('');
    } catch (err) {
      setLoadError(errorMessage(err, '직접 입력한 종목을 불러오지 못했습니다.'));
    }
  }, [investApi]);

  useEffect(() => { load(); }, [load]);

  const openForm = (target) => { setErrors({}); setMessage(''); setEditing(target); };

  const submit = async (form) => {
    const checked = validateHolding(form);
    if (!checked.body) { setErrors(checked.errors); setMessage(''); return; }
    setSaving(true); setErrors({}); setMessage('');
    try {
      if (editing === 'new') await investApi.createManualHolding(checked.body);
      else await investApi.updateManualHolding(editing.id, checked.body);
      await load();
      setEditing(null);
      onChanged?.();
    } catch (err) {
      const failure = saveFailure(err?.fields, errorMessage(err, '저장하지 못했습니다.'));
      setErrors(failure.fields);
      setMessage(failure.message);
    } finally {
      setSaving(false);
    }
  };

  const confirmDelete = async () => {
    setDeleting(true); setDeleteError('');
    try {
      await investApi.deleteManualHolding(deleteTarget.id);
      setDeleteTarget(null);
      await load();
      onChanged?.();
    } catch (err) {
      setDeleteError(errorMessage(err, '지우지 못했습니다.'));
    } finally {
      setDeleting(false);
    }
  };

  const isForm = editing !== null;

  /* 목록과 폼을 오갈 때 눌렀던 버튼이 사라진다. 포커스가 창 밖으로 빠지지 않게 새 화면의 첫 칸으로 옮긴다 */
  const bodyRef = useRef(null);
  const shown = useRef(isForm);
  useEffect(() => {
    if (shown.current === isForm) return;
    shown.current = isForm;
    bodyRef.current?.querySelector('input, button')?.focus();
  }, [isForm]);
  const title = !isForm ? '보유 종목 직접 입력' : editing === 'new' ? '직접 입력: 종목 더하기' : '직접 입력: 종목 고치기';

  return (
    <>
      <Dialog title={title} onClose={onClose} busy={saving} wide closeButton portal={false}>
        <div ref={bodyRef}>
        {isForm ? (
          <HoldingForm
            key={editing === 'new' ? 'new' : editing.id}
            investApi={investApi}
            initial={editing === 'new' ? EMPTY_HOLDING_FORM : holdingFormOf(editing)}
            editing={editing !== 'new'}
            labels={labelsOf(rows)}
            saving={saving}
            errors={errors}
            message={message}
            onSubmit={submit}
            onCancel={() => setEditing(null)}
          />
        ) : (
          <div className="dlg-body">
            <p className="dlg-note">{INVEST_BASIS_NOTE}</p>
            <div className="dlg-toolbar">
              <button type="button" className="btn-primary dlg-btn" onClick={() => openForm('new')}>종목 더하기</button>
            </div>
            {loadError && <Alert>{loadError}</Alert>}
            {rows === null && !loadError && <p className="dlg-hint" role="status">불러오는 중…</p>}
            {rows !== null && <HoldingList rows={rows} onEdit={openForm} onDelete={(row) => { setDeleteError(''); setDeleteTarget(row); }} />}
          </div>
        )}
        </div>
      </Dialog>
      {deleteTarget && (
        <ConfirmDialog
          title="직접 입력한 종목을 지울까요?"
          busy={deleting}
          error={deleteError}
          onConfirm={confirmDelete}
          onCancel={() => setDeleteTarget(null)}
        >
          {`${deleteTarget.accountLabel} 묶음의 ${deleteTarget.stockName || deleteTarget.stockCode}을(를) 지웁니다. 대시보드 합계에서도 빠집니다.`}
        </ConfirmDialog>
      )}
    </>
  );
}
