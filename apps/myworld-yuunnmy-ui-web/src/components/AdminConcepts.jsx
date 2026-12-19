/**
 * @파일명 : AdminConcepts
 * @설명 : /admin/concepts 포스팅 컨셉 관리(ADMIN만). 쓰는 중 목록(순서대로, 앞으로·뒤로로 순서 바꾸기), 보관된 버전 목록,
 *        만들기·고치기(이름, 설명, 작가 프롬프트, 편집장 프롬프트. 고치면 새 버전이 되고 지금 버전은 보관), 보관(확인 창).
 *        관리자가 아니면 안내만 보이고 관리자 API를 부르지 않는다. 프롬프트는 React 글로만 넣는다(HTML로 넣지 않는다).
 */
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { adminApi } from '../api.js';
import { CONCEPT_LIMITS, conceptBody, conceptErrors, conceptForm, emptyConceptForm, movedConceptIds, sameConcept, splitConcepts } from '../lib/admin.js';
import { formatTime } from '../lib/access.js';
import { errorText } from '../lib/messages.js';
import { Link, setLeaveGuard } from '../router.jsx';
import { AdminOnly } from './AdminOnly.jsx';
import { Modal } from './Modal.jsx';
import { Notice } from './Notice.jsx';

/* 그사이 다른 관리자가 바꿔 지금 할 수 없는 일. 안내하고 목록을 다시 읽는다 */
const STALE = ['REVIEW025', 'REVIEW026', 'REVIEW027'];

const FIELDS = [
  { key: 'name', label: '이름', hint: '리뷰 화면 카드에 보여요. 예: 털털한', rows: 0 },
  { key: 'description', label: '설명', hint: '리뷰 화면 카드에 이름 아래 한 줄로 보여요.', rows: 0 },
  { key: 'writerPrompt', label: '작가 프롬프트', hint: '작가 시스템 지시 끝에 붙어요. 말투 가이드와 규칙이 먼저예요.', rows: 8 },
  { key: 'editorPrompt', label: '편집장 프롬프트 (선택)', hint: '편집장이 "말투 가이드·컨셉과 어긋남"을 볼 때 함께 봐요.', rows: 5 },
];

function ConceptEditor({ concept, onCancel, onSaved, admin }) {
  const [form, setForm] = useState(() => (concept ? conceptForm(concept) : emptyConceptForm()));
  const [errors, setErrors] = useState({});
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState(null);
  const base = useId();
  const dirty = useRef(false);
  const headRef = useRef(null);

  useEffect(() => { headRef.current?.focus(); }, []);
  useEffect(() => setLeaveGuard(() => !dirty.current || window.confirm('고친 내용을 저장하지 않고 나갈까요?')), []);

  const change = (key, value) => { dirty.current = true; setForm((f) => ({ ...f, [key]: value })); };

  const submit = async (e) => {
    e.preventDefault();
    const found = conceptErrors(form);
    setErrors(found);
    const first = FIELDS.find((f) => found[f.key]);
    if (first) { document.getElementById(`${base}-${first.key}`)?.focus(); return; }
    if (concept && sameConcept(concept, form)) { dirty.current = false; onCancel('바뀐 것이 없어 새 버전을 만들지 않았어요.'); return; }
    setSaving(true);
    setError(null);
    try {
      const saved = concept ? await admin.updateConcept(concept.conceptId, conceptBody(form)) : await admin.createConcept(conceptBody(form));
      dirty.current = false;
      onSaved(saved, concept ? `${saved?.name ?? form.name} ${saved?.version ?? ''}번째 버전을 만들었어요.` : `${saved?.name ?? form.name} 컨셉을 만들었어요.`);
    } catch (err) {
      if (STALE.includes(err?.code)) { dirty.current = false; onCancel(errorText(err, 'admin'), true); return; }
      setError(err);
      if (err?.fields) setErrors(err.fields);
    } finally {
      setSaving(false);
    }
  };

  return (
    <form className="card stack-sm" onSubmit={submit} noValidate aria-labelledby={`${base}-title`}>
      <h2 className="section-title" id={`${base}-title`} tabIndex={-1} ref={headRef}>
        {concept ? `${concept.name} 고치기 (지금 ${concept.version}번째 버전)` : '새 컨셉'}
      </h2>
      {concept && <Notice tone="info">저장하면 {concept.version + 1}번째 버전이 새로 생기고 지금 버전은 보관돼요. 이미 만든 초안은 그대로고, 이 컨셉을 고른 리뷰의 다음 초안부터 새 버전을 써요.</Notice>}
      {FIELDS.map(({ key, label, hint, rows }) => {
        const id = `${base}-${key}`;
        const count = [...form[key]].length;
        const props = {
          id, className: rows ? 'input textarea' : 'input', value: form[key], 'aria-invalid': errors[key] ? 'true' : undefined,
          'aria-describedby': errors[key] ? `${id}-error` : `${id}-hint`, onChange: (e) => change(key, e.target.value),
        };
        return (
          <div className="field" key={key}>
            <label className="field-label" htmlFor={id}>{label}</label>
            {rows ? <textarea rows={rows} {...props} /> : <input autoComplete="off" {...props} />}
            <div className="field-foot">
              {errors[key] ? <span className="field-error" id={`${id}-error`}><span aria-hidden="true">! </span>{errors[key]}</span> : <span className="field-hint" id={`${id}-hint`}>{hint}</span>}
              <span className="field-count" aria-hidden="true">{count}/{CONCEPT_LIMITS[key]}</span>
            </div>
          </div>
        );
      })}
      {error && <Notice>{errorText(error, 'admin')}</Notice>}
      <div className="form-actions">
        <button type="submit" className="btn btn-primary" disabled={saving}>{saving ? '저장 중…' : concept ? '새 버전으로 저장' : '만들기'}</button>
        <button type="button" className="btn btn-secondary" disabled={saving}
                onClick={() => { if (!dirty.current || window.confirm('고친 내용을 버릴까요?')) { dirty.current = false; onCancel(''); } }}>취소</button>
      </div>
    </form>
  );
}

function PromptView({ concept }) {
  return (
    <details className="prompt-view">
      <summary>프롬프트 보기</summary>
      <h4 className="prompt-label">작가 프롬프트</h4>
      <pre className="prompt-text">{concept.writerPrompt}</pre>
      <h4 className="prompt-label">편집장 프롬프트</h4>
      {concept.editorPrompt ? <pre className="prompt-text">{concept.editorPrompt}</pre> : <p className="muted small">없음</p>}
    </details>
  );
}

function ConceptsPanel({ api }) {
  const admin = useMemo(() => adminApi(api), [api]);
  const [list, setList] = useState(null);
  const [error, setError] = useState(null);
  const [loading, setLoading] = useState(true);
  const [editing, setEditing] = useState(null); /* null | 'new' | concept */
  const [archiving, setArchiving] = useState(null);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState(null);
  const [notice, setNotice] = useState('');
  const headingRef = useRef(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      setList((await admin.concepts()) ?? []);
    } catch (e) {
      setError(e);
    } finally {
      setLoading(false);
    }
  }, [admin]);

  useEffect(() => { load(); }, [load]);

  const { active, archived } = splitConcepts(list);

  const closeEditor = async (message, reload) => {
    setEditing(null);
    setNotice(message ?? '');
    if (reload) await load();
    requestAnimationFrame(() => headingRef.current?.focus());
  };

  const saved = async (_concept, message) => {
    setEditing(null);
    setNotice(message);
    await load();
    requestAnimationFrame(() => headingRef.current?.focus());
  };

  const move = async (index, dir) => {
    const ids = movedConceptIds(active, index, dir);
    if (!ids || busy) return;
    setBusy(true);
    setActionError(null);
    try {
      await admin.orderConcepts(ids);
      setNotice(`${active[index].name}을(를) ${index + dir + 1}번째로 옮겼어요.`);
      await load();
    } catch (e) {
      if (STALE.includes(e?.code)) { setNotice(errorText(e, 'admin')); await load(); } else setActionError(e);
    } finally {
      setBusy(false);
    }
  };

  const archive = async () => {
    setBusy(true);
    setActionError(null);
    try {
      await admin.archiveConcept(archiving.conceptId);
      setNotice(`${archiving.name}을(를) 보관했어요. 리뷰 화면에서 더 고를 수 없어요.`);
      setArchiving(null);
      await load();
      requestAnimationFrame(() => headingRef.current?.focus());
    } catch (e) {
      if (STALE.includes(e?.code)) { setNotice(errorText(e, 'admin')); setArchiving(null); await load(); } else setActionError(e);
    } finally {
      setBusy(false);
    }
  };

  if (editing) {
    return <ConceptEditor admin={admin} concept={editing === 'new' ? null : editing} onCancel={closeEditor} onSaved={saved} />;
  }

  return (
    <section className="card admin-panel" aria-busy={loading}>
      {loading && <ProgressBar label="컨셉 불러오는 중" />}
      <div className="page-head">
        <h1 className="page-title" tabIndex={-1} ref={headingRef}>포스팅 컨셉</h1>
        <button type="button" className="btn btn-primary" onClick={() => { setNotice(''); setEditing('new'); }}>+ 새 컨셉</button>
      </div>
      <p className="muted small">블로그 주인이 리뷰마다 고르는 초안 분위기예요. 위에서부터 리뷰 화면에 보이는 순서예요.</p>
      {notice && <Notice tone="info">{notice}</Notice>}
      {actionError && !archiving && <Notice>{errorText(actionError, 'admin')}</Notice>}
      {error && (
        <Notice action={<button type="button" className="btn btn-secondary" onClick={load}>다시 시도</button>}>
          컨셉을 불러오지 못했어요. {errorText(error, 'admin')}
        </Notice>
      )}
      {list && (
        <>
          <h2 className="section-title">쓰는 중 {active.length}개</h2>
          {active.length === 0 ? <p className="muted">쓰는 컨셉이 없어요. 리뷰 화면에서 고를 수 없어요.</p> : (
            <ol className="concept-admin-list">
              {active.map((c, i) => (
                <li key={c.conceptId} className="concept-admin-item">
                  <div className="concept-admin-main">
                    <span className="concept-name">{c.name} <span className="chip">{c.version}번째 버전</span></span>
                    <span className="concept-desc">{c.description}</span>
                    <span className="access-meta">바꾼 때 {formatTime(c.modifiedAt ?? c.createdAt)}</span>
                    <PromptView concept={c} />
                  </div>
                  <div className="concept-admin-actions">
                    <button type="button" className="btn btn-icon" disabled={busy || i === 0} aria-label={`${c.name} 앞으로`} onClick={() => move(i, -1)}>↑</button>
                    <button type="button" className="btn btn-icon" disabled={busy || i === active.length - 1} aria-label={`${c.name} 뒤로`} onClick={() => move(i, 1)}>↓</button>
                    <button type="button" className="btn btn-secondary btn-small" disabled={busy} onClick={() => { setNotice(''); setEditing(c); }}>고치기</button>
                    <button type="button" className="btn btn-secondary btn-small" disabled={busy} onClick={() => { setActionError(null); setArchiving(c); }}>보관</button>
                  </div>
                </li>
              ))}
            </ol>
          )}
          <details className="archived-concepts">
            <summary>보관된 버전 {archived.length}개</summary>
            {archived.length === 0 ? <p className="muted small">없어요.</p> : (
              <ul className="concept-admin-list">
                {archived.map((c) => (
                  <li key={c.conceptId} className="concept-admin-item archived">
                    <div className="concept-admin-main">
                      <span className="concept-name">{c.name} <span className="chip">{c.version}번째 버전</span></span>
                      <span className="concept-desc">{c.description}</span>
                      <span className="access-meta">보관 {formatTime(c.modifiedAt)}</span>
                      <PromptView concept={c} />
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </details>
        </>
      )}
      {archiving && (
        <Modal
          title="컨셉 보관"
          busy={busy}
          onClose={() => setArchiving(null)}
          actions={(
            <>
              <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => setArchiving(null)}>닫기</button>
              <button type="button" className="btn btn-danger" disabled={busy} onClick={archive}>{busy ? '보관하는 중…' : '보관'}</button>
            </>
          )}
        >
          <p>{archiving.name}을(를) 보관할까요? 리뷰 화면에서 더 고를 수 없어요. 이미 이 컨셉을 고른 리뷰의 다음 초안은 맨 앞 컨셉으로 써요.</p>
          {actionError && <Notice>{errorText(actionError, 'admin')}</Notice>}
        </Modal>
      )}
      <Link to="/" className="back-link">← 리뷰 목록</Link>
    </section>
  );
}

export function AdminConcepts({ api, isAdmin }) {
  if (!isAdmin) return <AdminOnly title="포스팅 컨셉" />;
  return <ConceptsPanel api={api} />;
}
