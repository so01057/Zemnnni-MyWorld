/**
 * @파일명 : AdminSponsorTemplates
 * @설명 : /admin/sponsor-templates 협찬 코드 템플릿 관리(ADMIN만, T-40de·T-139b). 리뷰 사이트마다 하나로 고정인 협찬 코드 HTML을 등록한다.
 *        쓰는 중 목록과 꺼진 목록(이름 순), 등록·고치기(사이트 이름, HTML), 끄기(확인 창).
 *        {{code}}가 있어 꺼진 옛 템플릿에는 새로 등록하라는 안내를 붙인다.
 *        고쳐도 꺼도 이미 만든 리뷰의 코드는 바뀌지 않는다(서버가 거른 결과를 리뷰에 저장한다).
 *        HTML은 관리자 API가 걸러지지 않은 원문 그대로 주므로 <pre>·textarea의 React 글로만 넣는다. 그리지 않아 이미지·링크를 부르지 않는다.
 *        관리자가 아니면 안내만 보이고 관리자 API를 부르지 않는다.
 */
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { adminApi } from '../api.js';
import { formatTime } from '../lib/access.js';
import { errorText } from '../lib/messages.js';
import {
  TEMPLATE_LIMITS, emptyTemplateForm, formErrorText, isOldPlaceholderTemplate, oldTemplatesNotice, sameTemplate, serverTemplateErrors, splitTemplates, templateBody, templateErrors, templateForm,
} from '../lib/sponsorTemplates.js';
import { Link, setLeaveGuard } from '../router.jsx';
import { AdminOnly } from './AdminOnly.jsx';
import { ConfirmActions, Modal } from './Modal.jsx';
import { Notice } from './Notice.jsx';

/* 그사이 다른 관리자가 지웠거나 바꿔 지금 할 수 없는 일. 안내하고 목록을 다시 읽는다 */
const STALE = ['REVIEW044'];
const ORDER = ['name', 'html'];

function FieldFoot({ id, error, hint, count, limit }) {
  return (
    <div className="field-foot">
      {error ? <span className="field-error" id={`${id}-error`}><span aria-hidden="true">! </span>{error}</span> : <span className="field-hint" id={`${id}-hint`}>{hint}</span>}
      {limit && <span className="field-count" aria-hidden="true">{count}/{limit}</span>}
    </div>
  );
}

/* 등록·고치기 폼. 내보내는 것은 글자로만 그리는지 보는 시험(sponsorTemplateRender.test.js)용이다 */
export function TemplateEditor({ template, onCancel, onSaved, admin }) {
  const [form, setForm] = useState(() => (template ? templateForm(template) : emptyTemplateForm()));
  const [errors, setErrors] = useState({});
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState(null);
  const base = useId();
  const fid = (key) => `${base}-${key}`;
  const dirty = useRef(false);
  const headRef = useRef(null);

  useEffect(() => { headRef.current?.focus(); }, []);
  useEffect(() => setLeaveGuard(() => (dirty.current ? { text: '고친 내용을 저장하지 않고 나갈까요?', why: '고친 내용이 사라져요.' } : null)), []);

  const change = (key, value) => { dirty.current = true; setForm((f) => ({ ...f, [key]: value })); };
  const described = (key) => (errors[key] ? `${fid(key)}-error` : `${fid(key)}-hint`);

  const submit = async (e) => {
    e.preventDefault();
    const found = templateErrors(form);
    setErrors(found);
    const first = ORDER.find((k) => found[k]);
    if (first) { document.getElementById(fid(first))?.focus(); return; }
    if (template && sameTemplate(template, form)) { dirty.current = false; onCancel('바뀐 것이 없어요.'); return; }
    setSaving(true);
    setError(null);
    try {
      const saved = template
        ? await admin.updateSponsorTemplate(template.templateId, templateBody(form))
        : await admin.createSponsorTemplate(templateBody(form));
      dirty.current = false;
      const name = saved?.name ?? templateBody(form).name;
      onSaved(template ? `${name} 템플릿을 고쳤어요. 이미 만든 리뷰의 협찬 코드는 그대로예요.` : `${name} 템플릿을 등록했어요. 리뷰 입력에서 고를 수 있어요.`);
    } catch (err) {
      if (STALE.includes(err?.code)) { dirty.current = false; onCancel(errorText(err, 'admin'), true); return; }
      const serverErrors = serverTemplateErrors(err, errorText(err, 'admin'));
      /* 까닭을 칸 아래에 붙였으면 폼 아래 일반 안내에는 두지 않는다 */
      setError(formErrorText(serverErrors, errorText(err, 'admin')) ? err : null);
      setErrors(serverErrors);
      const firstServer = ORDER.find((k) => serverErrors[k]);
      if (firstServer) document.getElementById(fid(firstServer))?.focus();
    } finally {
      setSaving(false);
    }
  };

  const count = (key) => [...String(form[key] ?? '')].length;

  return (
    <form className="card stack-sm" onSubmit={submit} noValidate aria-labelledby={`${base}-title`}>
      <h2 className="section-title" id={`${base}-title`} tabIndex={-1} ref={headRef}>
        {template ? `${template.name} 고치기` : '새 협찬 템플릿'}
      </h2>
      <Notice tone="info">템플릿을 고치거나 꺼도 이미 만든 리뷰의 협찬 코드는 바뀌지 않아요. 새로 이 사이트를 고른 리뷰부터 바뀐 HTML을 써요.</Notice>
      <div className="field">
        <label className="field-label" htmlFor={fid('name')}>사이트 이름</label>
        <input id={fid('name')} className="input" autoComplete="off" value={form.name} aria-invalid={errors.name ? 'true' : undefined}
               aria-describedby={described('name')} onChange={(e) => change('name', e.target.value)} />
        <FieldFoot id={fid('name')} error={errors.name} hint="리뷰 입력의 협찬 고르기에 이 이름으로 보여요." count={count('name')} limit={TEMPLATE_LIMITS.name} />
      </div>
      <div className="field">
        <label className="field-label" htmlFor={fid('html')}>HTML 코드</label>
        <textarea id={fid('html')} className="input textarea mono sponsor-code-input" rows={7} value={form.html}
                  spellCheck={false} autoComplete="off" autoCapitalize="off" placeholder={'<a href="https://…"><img src="https://…"></a>'}
                  aria-invalid={errors.html ? 'true' : undefined} aria-describedby={described('html')}
                  onChange={(e) => change('html', e.target.value)} />
        <FieldFoot id={fid('html')} error={errors.html} hint="사이트에서 받은 HTML을 그대로 붙여 넣어 주세요." count={count('html')} limit={TEMPLATE_LIMITS.html} />
      </div>
      {error && <Notice>{errorText(error, 'admin')}</Notice>}
      <div className="form-actions">
        <button type="submit" className="btn btn-primary" disabled={saving}>{saving ? '저장 중…' : template ? '저장' : '등록'}</button>
        <button type="button" className="btn btn-secondary" disabled={saving}
                onClick={() => { if (!dirty.current || window.confirm('고친 내용을 버릴까요?')) { dirty.current = false; onCancel(''); } }}>취소</button>
      </div>
    </form>
  );
}

/* 템플릿 HTML은 글자로만(<pre>). 그리지 않는다. 길면(8000자까지) 칸 안에서 세로로 스크롤하고, 키보드로도 스크롤하도록 포커스를 받는다 */
function HtmlView({ template }) {
  return (
    <details className="prompt-view">
      <summary>HTML 보기<span className="visually-hidden"> ({template.name})</span></summary>
      <pre className="prompt-text sponsor-template-html" tabIndex={0} role="region" aria-label={`${template.name} HTML`}>{template.html}</pre>
    </details>
  );
}

export function TemplateItem({ t, busy, onEdit, onDisable }) {
  return (
    <li className={`concept-admin-item${t.useYn === 'Y' ? '' : ' archived'}`}>
      <div className="concept-admin-main">
        <span className="concept-name">{t.name}{t.useYn !== 'Y' && <> <span className="chip">꺼짐</span></>}</span>
        {isOldPlaceholderTemplate(t) && <span className="concept-desc">{'{{code}}'}가 있어 껐어요. 받은 HTML 그대로 새로 등록해 주세요.</span>}
        <span className="access-meta">바꾼 때 {formatTime(t.modifiedAt ?? t.createdAt)}</span>
        <HtmlView template={t} />
      </div>
      {t.useYn === 'Y' && (
        <div className="concept-admin-actions">
          <button type="button" className="btn btn-secondary btn-small" disabled={busy} onClick={() => onEdit(t)}>고치기</button>
          <button type="button" className="btn btn-secondary btn-small" disabled={busy} onClick={() => onDisable(t)}>끄기</button>
        </div>
      )}
    </li>
  );
}

function TemplatesPanel({ api }) {
  const admin = useMemo(() => adminApi(api), [api]);
  const [list, setList] = useState(null);
  const [error, setError] = useState(null);
  const [loading, setLoading] = useState(true);
  const [editing, setEditing] = useState(null); /* null | 'new' | template */
  const [disabling, setDisabling] = useState(null);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState(null);
  const [notice, setNotice] = useState('');
  const headingRef = useRef(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      setList((await admin.sponsorTemplates()) ?? []);
    } catch (e) {
      setError(e);
    } finally {
      setLoading(false);
    }
  }, [admin]);

  useEffect(() => { load(); }, [load]);

  const { active, off } = splitTemplates(list);
  const oldNotice = oldTemplatesNotice({ active, off });

  const back = async (message, reload) => {
    setEditing(null);
    setNotice(message ?? '');
    if (reload) await load();
    requestAnimationFrame(() => headingRef.current?.focus());
  };

  const disable = async () => {
    setBusy(true);
    setActionError(null);
    try {
      await admin.disableSponsorTemplate(disabling.templateId);
      setNotice(`${disabling.name} 템플릿을 껐어요. 리뷰 입력에서 더 고를 수 없어요. 이미 만든 리뷰의 협찬 코드는 그대로예요.`);
      setDisabling(null);
      await load();
      requestAnimationFrame(() => headingRef.current?.focus());
    } catch (e) {
      if (STALE.includes(e?.code)) { setNotice(errorText(e, 'admin')); setDisabling(null); await load(); } else setActionError(e);
    } finally {
      setBusy(false);
    }
  };

  if (editing) {
    return <TemplateEditor admin={admin} template={editing === 'new' ? null : editing} onCancel={back} onSaved={(message) => back(message, true)} />;
  }

  return (
    <section className="card admin-panel" aria-busy={loading}>
      {loading && <ProgressBar label="협찬 템플릿 불러오는 중" />}
      <div className="page-head">
        <h1 className="page-title" tabIndex={-1} ref={headingRef}>협찬 템플릿</h1>
        <button type="button" className="btn btn-primary" onClick={() => { setNotice(''); setEditing('new'); }}>+ 새 템플릿</button>
      </div>
      <p className="muted small keep-words">리뷰 사이트마다 고정인 협찬 코드 HTML이에요. 등록해 두면 리뷰 입력에서 사이트만 고르면 돼요.</p>
      {notice && <Notice tone="info">{notice}</Notice>}
      {actionError && !disabling && <Notice>{errorText(actionError, 'admin')}</Notice>}
      {error && (
        <Notice action={<button type="button" className="btn btn-secondary" onClick={load}>다시 시도</button>}>
          협찬 템플릿을 불러오지 못했어요. {errorText(error, 'admin')}
        </Notice>
      )}
      {list && (
        <>
          <h2 className="section-title">쓰는 중 {active.length}개</h2>
          {active.length === 0 ? <p className="muted">쓰는 템플릿이 없어요. 리뷰 입력은 협찬 코드를 직접 붙여 넣는 칸만 보여요.</p> : (
            <ol className="concept-admin-list">
              {active.map((t) => (
                <TemplateItem key={t.templateId} t={t} busy={busy} onEdit={(x) => { setNotice(''); setEditing(x); }}
                              onDisable={(x) => { setActionError(null); setDisabling(x); }} />
              ))}
            </ol>
          )}
          {oldNotice && <Notice tone="info">{oldNotice}</Notice>}
          <details className="archived-concepts">
            <summary>꺼진 템플릿 {off.length}개</summary>
            {off.length === 0 ? <p className="muted small">없어요.</p> : (
              <ul className="concept-admin-list">
                {off.map((t) => <TemplateItem key={t.templateId} t={t} busy={busy} />)}
              </ul>
            )}
          </details>
        </>
      )}
      {disabling && (
        <Modal
          title="협찬 템플릿 끄기"
          busy={busy}
          onClose={() => setDisabling(null)}
          actions={<ConfirmActions busy={busy} onClose={() => setDisabling(null)} onConfirm={disable} label="끄기" busyLabel="끄는 중…" />}
        >
          <p>{disabling.name} 템플릿을 끌까요? 리뷰 입력에서 더 고를 수 없어요. 이미 이 템플릿으로 만든 리뷰의 협찬 코드는 그대로이고, 리뷰에는 이 이름(꺼짐)으로 보여요.</p>
          {actionError && <Notice>{errorText(actionError, 'admin')}</Notice>}
        </Modal>
      )}
      <Link to="/" className="back-link">← 리뷰 목록</Link>
    </section>
  );
}

export function AdminSponsorTemplates({ api, isAdmin }) {
  if (!isAdmin) return <AdminOnly title="협찬 템플릿" />;
  return <TemplatesPanel api={api} />;
}
