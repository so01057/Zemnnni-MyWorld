/**
 * @파일명 : AdminSponsorTemplates
 * @설명 : /admin/sponsor-templates 협찬 코드 템플릿 관리(ADMIN만, T-40de). 리뷰 사이트마다 고정인 협찬 코드 HTML을 {{code}} 자리와 함께 등록한다.
 *        쓰는 중 목록(순서대로)과 꺼진 목록, 등록·고치기(이름, HTML, 안내, 순서), 끄기(확인 창).
 *        HTML 칸에 받은 전체 코드를 붙여 넣고 바뀌는 부분을 끌어 고른 뒤 "{{code}}로 바꾸기"를 누르면 그 글자를 모두 {{code}}로 바꾼다(되돌리기 한 번).
 *        고쳐도 꺼도 이미 만든 리뷰의 코드는 바뀌지 않는다(서버가 합친 결과를 리뷰에 저장한다).
 *        HTML은 관리자 API가 걸러지지 않은 원문 그대로 주므로 <pre>·textarea의 React 글로만 넣는다. 그리지 않아 이미지·링크를 부르지 않는다.
 *        관리자가 아니면 안내만 보이고 관리자 API를 부르지 않는다.
 */
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { adminApi } from '../api.js';
import { formatTime } from '../lib/access.js';
import { errorText } from '../lib/messages.js';
import {
  CODE_PLACEHOLDER, SORT_MAX, TEMPLATE_LIMITS, emptyTemplateForm, formErrorText, placeholderCount, replaceWithCode, replacedText, sameTemplate, serverTemplateErrors, splitTemplates, templateBody, templateErrors, templateForm,
} from '../lib/sponsorTemplates.js';
import { Link, setLeaveGuard } from '../router.jsx';
import { AdminOnly } from './AdminOnly.jsx';
import { ConfirmActions, Modal } from './Modal.jsx';
import { Notice } from './Notice.jsx';

/* 그사이 다른 관리자가 지웠거나 바꿔 지금 할 수 없는 일. 안내하고 목록을 다시 읽는다 */
const STALE = ['REVIEW044'];
const ORDER = ['name', 'html', 'codeHint', 'sortOrder'];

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
  const [swap, setSwap] = useState({ text: '', undo: null, warn: false });
  const base = useId();
  const fid = (key) => `${base}-${key}`;
  const dirty = useRef(false);
  const headRef = useRef(null);
  const htmlRef = useRef(null);

  useEffect(() => { headRef.current?.focus(); }, []);
  useEffect(() => setLeaveGuard(() => !dirty.current || window.confirm('고친 내용을 저장하지 않고 나갈까요?')), []);

  const change = (key, value) => { dirty.current = true; setForm((f) => ({ ...f, [key]: value })); };
  const described = (key) => (errors[key] ? `${fid(key)}-error` : `${fid(key)}-hint`);

  /* HTML 칸에서 고른 글자를 모두 {{code}}로. 바꾼 뒤 칸에 포커스를 돌려 다음 부분을 고를 수 있게 한다 */
  const toPlaceholder = () => {
    const el = htmlRef.current;
    const out = replaceWithCode(form.html, el?.selectionStart, el?.selectionEnd);
    if (out.error) { setSwap({ text: out.error, undo: null, warn: false }); el?.focus(); return; }
    const before = form.html;
    change('html', out.html);
    setSwap({ text: replacedText(out), undo: before, warn: out.short });
    setErrors((e) => ({ ...e, html: undefined }));
    requestAnimationFrame(() => el?.focus());
  };

  const undo = () => {
    if (swap.undo === null) return;
    change('html', swap.undo);
    setSwap({ text: '바꾸기 전으로 되돌렸어요.', undo: null, warn: false });
    htmlRef.current?.focus();
  };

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
      /* 이름 중복(REVIEW045)처럼 같은 문구를 칸 아래에 붙였으면 폼 아래 일반 안내에는 두지 않는다 */
      setError(formErrorText(serverErrors, errorText(err, 'admin')) ? err : null);
      setErrors(serverErrors);
      const firstServer = ORDER.find((k) => serverErrors[k]);
      if (firstServer) document.getElementById(fid(firstServer))?.focus();
    } finally {
      setSaving(false);
    }
  };

  const count = (key) => [...String(form[key] ?? '')].length;
  const marks = placeholderCount(form.html);

  return (
    <form className="card stack-sm" onSubmit={submit} noValidate aria-labelledby={`${base}-title`}>
      <h2 className="section-title" id={`${base}-title`} tabIndex={-1} ref={headRef}>
        {template ? `${template.name} 고치기` : '새 협찬 템플릿'}
      </h2>
      <Notice tone="info">템플릿을 고치거나 꺼도 이미 만든 리뷰의 협찬 코드는 바뀌지 않아요. 새로 고르거나 코드 값을 다시 넣은 리뷰부터 바뀐 템플릿을 써요.</Notice>
      <div className="field">
        <label className="field-label" htmlFor={fid('name')}>사이트 이름</label>
        <input id={fid('name')} className="input" autoComplete="off" value={form.name} aria-invalid={errors.name ? 'true' : undefined}
               aria-describedby={described('name')} onChange={(e) => change('name', e.target.value)} />
        <FieldFoot id={fid('name')} error={errors.name} hint="리뷰 입력의 협찬 고르기에 이 이름으로 보여요." count={count('name')} limit={TEMPLATE_LIMITS.name} />
      </div>
      <div className="field">
        <label className="field-label" htmlFor={fid('html')}>협찬 코드 HTML</label>
        <textarea id={fid('html')} ref={htmlRef} className="input textarea mono sponsor-code-input" rows={7} value={form.html}
                  spellCheck={false} autoComplete="off" autoCapitalize="off" placeholder={`<a href="https://…/c/${CODE_PLACEHOLDER}"><img src="https://…?code=${CODE_PLACEHOLDER}"></a>`}
                  aria-invalid={errors.html ? 'true' : undefined} aria-describedby={`${fid('html-help')} ${described('html')}`}
                  onChange={(e) => change('html', e.target.value)} />
        <p className="muted small" id={fid('html-help')}>
          사이트에서 받은 전체 코드를 붙여 넣고, 캠페인마다 바뀌는 부분(코드 값)을 끌어서 고른 뒤 아래 버튼을 눌러요. 같은 글자는 모두 {CODE_PLACEHOLDER}로 바뀌어요.
          {` ${CODE_PLACEHOLDER}`}는 링크(href)나 이미지(src) 주소의 경로나 쿼리 값 안에만 둘 수 있어요. 리뷰에서는 이 자리에 코드 값만 넣어요.
        </p>
        <div className="form-actions">
          <button type="button" className="btn btn-secondary btn-small" onMouseDown={(e) => e.preventDefault()} onClick={toPlaceholder}>고른 부분을 {CODE_PLACEHOLDER}로 바꾸기</button>
          {swap.undo !== null && <button type="button" className="btn btn-secondary btn-small" onClick={undo}>되돌리기</button>}
        </div>
        <p className={swap.warn ? 'inline-warning small' : 'muted small'} role="status">{swap.warn && <span aria-hidden="true">! </span>}{swap.text}</p>
        <FieldFoot id={fid('html')} error={errors.html} hint={marks > 0 ? `${CODE_PLACEHOLDER} ${marks}군데` : `아직 ${CODE_PLACEHOLDER}가 없어요.`} count={count('html')} limit={TEMPLATE_LIMITS.html} />
      </div>
      <div className="field">
        <label className="field-label" htmlFor={fid('codeHint')}>코드 찾는 법 (선택)</label>
        <textarea id={fid('codeHint')} className="input textarea" rows={2} value={form.codeHint} aria-invalid={errors.codeHint ? 'true' : undefined}
                  aria-describedby={described('codeHint')} onChange={(e) => change('codeHint', e.target.value)} />
        <FieldFoot id={fid('codeHint')} error={errors.codeHint} hint="리뷰 입력의 코드 값 칸 아래에 보여요. 예: 캠페인 페이지 주소 끝의 영문·숫자" count={count('codeHint')} limit={TEMPLATE_LIMITS.codeHint} />
      </div>
      <div className="field">
        <label className="field-label" htmlFor={fid('sortOrder')}>순서</label>
        <input id={fid('sortOrder')} className="input sort-input" inputMode="numeric" autoComplete="off" value={form.sortOrder}
               aria-invalid={errors.sortOrder ? 'true' : undefined} aria-describedby={described('sortOrder')}
               onChange={(e) => change('sortOrder', e.target.value)} />
        <FieldFoot id={fid('sortOrder')} error={errors.sortOrder} hint={`작은 숫자가 위에 보여요. 0~${SORT_MAX}`} />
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
        <span className="concept-name">{t.name} {t.useYn === 'Y' ? <span className="chip">순서 {t.sortOrder}</span> : <span className="chip">꺼짐</span>}</span>
        {t.codeHint ? <span className="concept-desc">{t.codeHint}</span> : <span className="concept-desc muted">코드 찾는 법 없음</span>}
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
      <p className="muted small">리뷰 사이트마다 고정인 협찬 코드 HTML이에요. 등록해 두면 리뷰 입력에서 사이트를 고르고 캠페인 코드 값만 넣어요. 위에서부터 고르기 목록에 보이는 순서예요.</p>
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
