/**
 * @파일명 : AdminAccess
 * @설명 : /admin/access 사용 신청 관리. 관리자가 아니면 안내만 보이고 관리자 API를 부르지 않는다.
 *        대기(승인·거절), 정회원(취소), 지난 신청(상태 골라 보기) 세 구역. 결정은 확인 창을 거치고 처리 중에는 막는다.
 *        그사이 상태가 바뀌었으면(ACCESS004·005·007) 안내하고 목록을 다시 읽는다.
 *        서비스는 이름·이메일을 모르므로 사용자 ID와 note만 보이고, note는 React 텍스트로만 넣는다.
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { ProgressBar, SegmentedControl } from '@myworld/ui-common';
import { accessApi } from '../api.js';
import { ADMIN_TABS, DECISIONS, HISTORY_STATUSES, formatTime, historyLabel, isStale, listKey, requestedAt, startListLoad, visibleItems } from '../lib/access.js';
import { errorText } from '../lib/messages.js';
import { Link } from '../router.jsx';
import { Modal } from './Modal.jsx';
import { Notice } from './Notice.jsx';

function Row({ userId, note, meta, actions }) {
  return (
    <li className="access-item">
      <div className="access-item-main">
        <span className="access-user mono">{userId}</span>
        <span className={note ? 'access-note' : 'access-note muted'}>{note || '적은 한 줄 없음'}</span>
        <span className="access-meta">{meta}</span>
      </div>
      {actions && <div className="access-item-actions">{actions}</div>}
    </li>
  );
}

function AdminAccessPanel({ api }) {
  const access = useMemo(() => accessApi(api), [api]);
  const [tab, setTab] = useState('pending');
  const [historyStatus, setHistoryStatus] = useState('APPROVED');
  const key = listKey(tab, historyStatus);
  const [state, setState] = useState(() => startListLoad(null, key));
  const [notice, setNotice] = useState('');
  const [deciding, setDeciding] = useState(null);
  const [busy, setBusy] = useState(false);
  const [decideError, setDecideError] = useState(null);
  const headingRef = useRef(null);
  const loadSeq = useRef(0);

  const load = useCallback(async () => {
    const seq = ++loadSeq.current;
    setState((s) => startListLoad(s, key));
    try {
      const items = tab === 'members' ? await access.members() : await access.requests(tab === 'pending' ? 'PENDING' : historyStatus);
      if (seq === loadSeq.current) setState({ key, items: items ?? [], error: null, loading: false });
    } catch (e) {
      if (seq === loadSeq.current) setState({ key, items: null, error: e, loading: false });
    }
  }, [access, tab, historyStatus, key]);

  useEffect(() => { load(); }, [load]);

  /* 결정한 줄이 목록에서 사라지면 포커스가 BODY로 빠진다. 구역 제목으로 옮긴다 */
  const keepFocus = () => requestAnimationFrame(() => {
    const active = document.activeElement;
    if (!active || active === document.body) headingRef.current?.focus();
  });

  const changeTab = (next) => { setTab(next); setNotice(''); };

  const open = (kind, target) => { setDecideError(null); setDeciding({ kind, target }); };

  const confirm = async () => {
    const { kind, target } = deciding;
    setBusy(true);
    setDecideError(null);
    try {
      if (kind === 'approve') await access.approve(target.requestId);
      else if (kind === 'reject') await access.reject(target.requestId);
      else await access.revoke(target.userId);
      setNotice(`${target.userId}: ${DECISIONS[kind].done}`);
      setDeciding(null);
      await load();
      keepFocus();
    } catch (e) {
      if (isStale(e)) {
        setNotice(errorText(e));
        setDeciding(null);
        await load();
        keepFocus();
      } else {
        setDecideError(e);
      }
    } finally {
      setBusy(false);
    }
  };

  const items = visibleItems(state, key);
  const error = state.key === key ? state.error : null;
  const loading = state.loading || state.key !== key;
  const tabLabel = ADMIN_TABS.find((t) => t.value === tab)?.label;
  const decision = deciding && DECISIONS[deciding.kind];

  const renderItem = (item) => {
    if (tab === 'members') {
      return (
        <Row key={item.userId} userId={item.userId} note={item.note}
             meta={item.approvedAt ? `승인 ${formatTime(item.approvedAt)}` : '신청 전에 가입한 정회원'}
             actions={<button type="button" className="btn btn-secondary btn-small" disabled={busy} onClick={() => open('revoke', item)}>취소</button>} />
      );
    }
    if (tab === 'pending') {
      return (
        <Row key={item.requestId} userId={item.userId} note={item.note} meta={`신청 ${requestedAt(item)}`}
             actions={(
               <>
                 <button type="button" className="btn btn-primary btn-small" disabled={busy} onClick={() => open('approve', item)}>승인</button>
                 <button type="button" className="btn btn-secondary btn-small" disabled={busy} onClick={() => open('reject', item)}>거절</button>
               </>
             )} />
      );
    }
    return (
      <Row key={item.requestId} userId={item.userId} note={item.note}
           meta={`${historyLabel(item.status)} ${formatTime(item.decidedAt) || ''}`.trim()} />
    );
  };

  return (
    <section className="card access-admin" aria-busy={loading}>
      {loading && <ProgressBar label="신청 목록 불러오는 중" />}
      <div className="page-head">
        <h1 className="page-title">사용 신청 관리</h1>
        <Link to="/" className="btn btn-secondary">리뷰 목록</Link>
      </div>
      <SegmentedControl options={ADMIN_TABS} value={tab} onChange={changeTab} label="신청 구역" stretch />
      <div className="section-head access-section-head">
        <h2 className="section-title" tabIndex={-1} ref={headingRef}>
          {tabLabel}{items ? ` ${items.length}건` : ''}
        </h2>
        {tab === 'history' && (
          <label className="access-filter">
            <span className="visually-hidden">지난 신청 상태</span>
            <select className="input select" value={historyStatus} onChange={(e) => { setHistoryStatus(e.target.value); setNotice(''); }}>
              {HISTORY_STATUSES.map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
            </select>
          </label>
        )}
      </div>
      {notice && <Notice tone="info">{notice}</Notice>}
      {error && (
        <Notice action={<button type="button" className="btn btn-secondary" onClick={load}>다시 시도</button>}>
          목록을 불러오지 못했어요. {errorText(error)}
        </Notice>
      )}
      {items && items.length === 0 && !error && <p className="empty muted">{tab === 'pending' ? '기다리는 신청이 없어요.' : '없어요.'}</p>}
      {items && items.length > 0 && <ul className="access-list">{items.map(renderItem)}</ul>}
      {deciding && (
        <Modal
          title={decision.title}
          busy={busy}
          onClose={() => setDeciding(null)}
          actions={(
            <>
              <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => setDeciding(null)}>닫기</button>
              <button type="button" className={`btn btn-${decision.tone}`} disabled={busy} onClick={confirm}>
                {busy ? decision.busy : decision.verb}
              </button>
            </>
          )}
        >
          <p>{decision.text}</p>
          <dl className="access-detail">
            <div><dt>사용자 ID</dt><dd className="mono">{deciding.target.userId}</dd></div>
            <div><dt>한 줄</dt><dd className="access-note">{deciding.target.note || '없음'}</dd></div>
          </dl>
          {decideError && <Notice>{errorText(decideError)}</Notice>}
        </Modal>
      )}
    </section>
  );
}

export function AdminAccess({ api, isAdmin }) {
  if (!isAdmin) {
    return (
      <section className="card">
        <h1 className="page-title">사용 신청 관리</h1>
        <p>관리자만 볼 수 있어요.</p>
        <Link to="/" className="btn btn-secondary">리뷰 목록으로</Link>
      </section>
    );
  }
  return <AdminAccessPanel api={api} />;
}
