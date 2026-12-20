/**
 * @파일명 : AdminSponsors
 * @설명 : /admin/sponsors 협찬처 관리(ADMIN만, T-40aq). 협찬처(데일리뷰·강남맛집 같은 체험단)마다 초안 맨 위에 붙는 배너·링크·협찬 문구를 등록한다.
 *        목록(켜진 것이 순서대로 먼저: 이름·링크·배너 미리보기·켬/끔), 만들기·고치기(이름·링크·문구·켬/끔, 고치기는 바뀐 칸만 PATCH),
 *        ↑·↓로 순서 바꾸기(켬/끔 묶음 안에서만. 위에서부터 1, 2, …로 다시 매겨 바뀐 협찬처만 PATCH sortOrder. 옮긴 뒤 옮겨 간 협찬처의
 *        같은 방향 버튼, 끝에 닿았으면 반대 방향 버튼으로 포커스를 돌리고 결과는 늘 붙어 있는 숨은 알림 칸이 읽는다), 배너 올리기(고른 파일 미리보기와 2MB 안내를
 *        확인 창에서 보고 올림)·지우기(확인 창). 관리자가 아니면 안내만 보이고 관리자 API를 부르지 않는다.
 *        이름·문구·링크는 React 글로만 넣고, 링크는 http·https일 때만 새 탭(noopener noreferrer)으로 건다.
 *        배너 미리보기는 서버가 준 bannerUrl(정회원 배너 보기)을 AuthorizedImage로 받는다.
 */
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { AuthorizedImage, ProgressBar } from '@myworld/ui-common';
import { absolute, adminApi } from '../api.js';
import { formatTime } from '../lib/access.js';
import { safeHref } from '../lib/draftReport.js';
import { errorText } from '../lib/messages.js';
import {
  BANNER_ACCEPT, SPONSOR_LIMITS, bannerFileError, canMove, emptySponsorForm, reorderPatches, sizeText, sponsorBody, sponsorErrors, sponsorForm, sponsorPatch,
} from '../lib/sponsors.js';
import { Link, setLeaveGuard } from '../router.jsx';
import { AdminOnly } from './AdminOnly.jsx';
import { Modal } from './Modal.jsx';
import { Notice } from './Notice.jsx';

/* 그사이 지워졌거나 바뀐 협찬처. 안내하고 목록을 다시 읽는다 */
const STALE = ['REVIEW036'];

const FIELDS = [
  { key: 'name', label: '이름', hint: '리뷰 화면 협찬처 버튼에 보여요. 예: 데일리뷰' },
  { key: 'linkUrl', label: '링크 (선택)', hint: '배너와 협찬 문구에 거는 주소. http:// 나 https:// 로 시작해요.', type: 'url' },
  { key: 'sponsorText', label: '협찬 문구 (선택)', hint: '초안 맨 위 문구. 비우면 서버 기본 문구를 써요. 리뷰에 적은 문구가 먼저예요.' },
];

function SponsorEditor({ sponsor, admin, onCancel, onSaved }) {
  const [form, setForm] = useState(() => (sponsor ? sponsorForm(sponsor) : emptySponsorForm()));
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
    const found = sponsorErrors(form);
    setErrors(found);
    const first = FIELDS.find((f) => found[f.key]);
    if (first) { document.getElementById(`${base}-${first.key}`)?.focus(); return; }
    const patch = sponsor ? sponsorPatch(sponsor, form) : null;
    if (sponsor && !patch) { dirty.current = false; onCancel('바뀐 것이 없어요.'); return; }
    setSaving(true);
    setError(null);
    try {
      const saved = sponsor ? await admin.updateSponsor(sponsor.sponsorId, patch) : await admin.createSponsor(sponsorBody(form));
      dirty.current = false;
      const name = saved?.name ?? form.name.trim();
      onSaved(sponsor ? `${name}을(를) 저장했어요.` : `${name} 협찬처를 만들었어요. 배너는 목록의 "배너 올리기"로 올려요.`);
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
        {sponsor ? `${sponsor.name} 고치기` : '새 협찬처'}
      </h2>
      {FIELDS.map(({ key, label, hint, type }) => {
        const id = `${base}-${key}`;
        return (
          <div className="field" key={key}>
            <label className="field-label" htmlFor={id}>{label}</label>
            <input id={id} className="input" type={type ?? 'text'} autoComplete="off" value={form[key]} inputMode={type === 'url' ? 'url' : undefined}
                   aria-invalid={errors[key] ? 'true' : undefined} aria-describedby={errors[key] ? `${id}-error` : `${id}-hint`}
                   onChange={(e) => change(key, e.target.value)} />
            <div className="field-foot">
              {errors[key] ? <span className="field-error" id={`${id}-error`}><span aria-hidden="true">! </span>{errors[key]}</span> : <span className="field-hint" id={`${id}-hint`}>{hint}</span>}
              <span className="field-count" aria-hidden="true">{[...form[key]].length}/{SPONSOR_LIMITS[key]}</span>
            </div>
          </div>
        );
      })}
      <div className="field">
        <span className="field-label" id={`${base}-active-label`}>리뷰 화면에 보이기</span>
        <button type="button" role="switch" className="switch" aria-checked={form.activeYn === 'Y'} aria-labelledby={`${base}-active-label`}
                aria-describedby={`${base}-active-hint`} onClick={() => change('activeYn', form.activeYn === 'Y' ? 'N' : 'Y')}>
          <span className="switch-track" aria-hidden="true"><span className="switch-thumb" /></span>
          <span>{form.activeYn === 'Y' ? '켬' : '끔'}</span>
        </button>
        <span className="field-hint" id={`${base}-active-hint`}>끄면 새로 고를 수 없어요. 이미 고른 리뷰는 그대로 써요.</span>
      </div>
      {error && <Notice>{errorText(error, 'admin')}</Notice>}
      <div className="form-actions">
        <button type="submit" className="btn btn-primary" disabled={saving}>{saving ? '저장 중…' : sponsor ? '저장' : '만들기'}</button>
        <button type="button" className="btn btn-secondary" disabled={saving}
                onClick={() => { if (!dirty.current || window.confirm('고친 내용을 버릴까요?')) { dirty.current = false; onCancel(''); } }}>취소</button>
      </div>
    </form>
  );
}

/* 고른 배너 파일을 확인 창에서 미리 보고 올린다. 미리보기 주소는 창을 닫을 때 돌려준다 */
function BannerUpload({ pick, busy, error, onClose, onUpload }) {
  const [preview, setPreview] = useState(null);
  useEffect(() => {
    const url = URL.createObjectURL(pick.file);
    setPreview(url);
    return () => URL.revokeObjectURL(url);
  }, [pick.file]);
  return (
    <Modal
      title={`${pick.sponsor.name} 배너 올리기`}
      busy={busy}
      onClose={onClose}
      actions={(
        <>
          <button type="button" className="btn btn-secondary" disabled={busy} onClick={onClose}>취소</button>
          <button type="button" className="btn btn-primary" disabled={busy} onClick={onUpload}>{busy ? '올리는 중…' : '올리기'}</button>
        </>
      )}
    >
      {preview && <img className="sponsor-banner-preview" src={preview} alt={`고른 배너 미리보기: ${pick.file.name}`} />}
      <p className="small">{pick.file.name} · {sizeText(pick.file.size)}</p>
      <p className="muted small">JPEG·PNG·GIF·WebP, 2MB까지. 올리면 있던 배너를 바꾸고, 이 협찬처를 고른 리뷰의 초안 맨 위에 보여요.</p>
      {error && <Notice>{errorText(error, 'admin')}</Notice>}
    </Modal>
  );
}

function SponsorsPanel({ api, accessToken }) {
  const admin = useMemo(() => adminApi(api), [api]);
  const [list, setList] = useState(null);
  const [error, setError] = useState(null);
  const [loading, setLoading] = useState(true);
  const [editing, setEditing] = useState(null); /* null | 'new' | sponsor */
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState(null);
  const [notice, setNotice] = useState('');
  const [pick, setPick] = useState(null); /* 올릴 배너 { sponsor, file } */
  const [removing, setRemoving] = useState(null); /* 배너를 지울 협찬처 */
  const headingRef = useRef(null);
  const fileRef = useRef(null);
  const pickFor = useRef(null);
  const listRef = useRef(null);
  const moveFocus = useRef(null); /* 옮긴 뒤 포커스를 돌릴 { sponsorId, dir } */
  const [moveStatus, setMoveStatus] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      setList((await admin.sponsors()) ?? []);
    } catch (e) {
      setError(e);
    } finally {
      setLoading(false);
    }
  }, [admin]);

  useEffect(() => { load(); }, [load]);

  const focusHeading = () => requestAnimationFrame(() => headingRef.current?.focus());

  /* 옮기기가 끝나 버튼이 다시 켜지면, 옮겨 간 협찬처의 같은 방향 버튼(꺼졌으면 반대 방향, 그것도 없으면 제목)으로 포커스를 돌린다 */
  useEffect(() => {
    const target = moveFocus.current;
    if (!target || busy || loading) return;
    moveFocus.current = null;
    const button = (dir) => listRef.current?.querySelector(`[data-move="${CSS.escape(`${target.sponsorId}:${dir}`)}"]`);
    const next = [button(target.dir), button(-target.dir)].find((b) => b && !b.disabled);
    (next ?? headingRef.current)?.focus();
  }, [busy, loading, list]);

  const closeEditor = async (message, reload) => {
    setEditing(null);
    setNotice(message ?? '');
    if (reload) await load();
    focusHeading();
  };

  const saved = async (message) => {
    setEditing(null);
    setNotice(message);
    await load();
    focusHeading();
  };

  /* 실패를 안내한다. 그사이 지워진 협찬처면 목록을 다시 읽는다. 다시 읽었으면 true */
  const failed = async (e) => {
    if (STALE.includes(e?.code)) { setNotice(errorText(e, 'admin')); await load(); return true; }
    setActionError(e);
    return false;
  };

  const move = async (index, dir) => {
    const patches = reorderPatches(list, index, dir);
    if (!patches || busy) return;
    moveFocus.current = { sponsorId: list[index].sponsorId, dir };
    setBusy(true);
    setActionError(null);
    setNotice('');
    setMoveStatus('');
    try {
      for (const p of patches) await admin.updateSponsor(p.sponsorId, { sortOrder: p.sortOrder });
      setMoveStatus(`${list[index].name}을(를) ${index + dir + 1}번째로 옮겼어요.`);
      await load();
    } catch (e) {
      if (!(await failed(e))) await load();
    } finally {
      setBusy(false);
    }
  };

  const choose = (sponsor) => {
    pickFor.current = sponsor;
    setActionError(null);
    setNotice('');
    fileRef.current?.click();
  };

  const picked = (e) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    const sponsor = pickFor.current;
    if (!file || !sponsor) return;
    const problem = bannerFileError(file);
    if (problem) { setActionError({ local: true, message: `${sponsor.name}: ${problem}` }); return; }
    setPick({ sponsor, file });
  };

  const upload = async () => {
    setBusy(true);
    setActionError(null);
    try {
      await admin.uploadBanner(pick.sponsor.sponsorId, pick.file);
      setNotice(`${pick.sponsor.name} 배너를 올렸어요.`);
      setPick(null);
      await load();
      focusHeading();
    } catch (e) {
      if (STALE.includes(e?.code)) { setPick(null); await failed(e); } else setActionError(e);
    } finally {
      setBusy(false);
    }
  };

  const removeBanner = async () => {
    setBusy(true);
    setActionError(null);
    try {
      await admin.deleteBanner(removing.sponsorId);
      setNotice(`${removing.name} 배너를 지웠어요. 초안 맨 위에는 협찬 문구만 들어가요.`);
      setRemoving(null);
      await load();
      focusHeading();
    } catch (e) {
      if (STALE.includes(e?.code)) { setRemoving(null); await failed(e); } else setActionError(e);
    } finally {
      setBusy(false);
    }
  };

  if (editing) {
    return <SponsorEditor admin={admin} sponsor={editing === 'new' ? null : editing} onCancel={closeEditor} onSaved={saved} />;
  }

  const modalOpen = pick || removing;
  return (
    <section className="card admin-panel" aria-busy={loading}>
      {loading && <ProgressBar label="협찬처 불러오는 중" />}
      <div className="page-head">
        <h1 className="page-title" tabIndex={-1} ref={headingRef}>협찬처</h1>
        <button type="button" className="btn btn-primary" onClick={() => { setNotice(''); setEditing('new'); }}>+ 새 협찬처</button>
      </div>
      <p className="muted small">협찬 리뷰에서 고르는 체험단 사이트예요. 고른 협찬처의 기본 배너(캠페인 코드가 없을 때)와 링크가 초안 맨 위에 들어가요. 리뷰에 캠페인 협찬 코드가 있으면 배너 대신 그 코드가 들어가요. 위에서부터 리뷰 화면에 보이는 순서예요.</p>
      {notice && <Notice tone="info">{notice}</Notice>}
      {actionError && !modalOpen && <Notice>{actionError.local ? actionError.message : errorText(actionError, 'admin')}</Notice>}
      {error && (
        <Notice action={<button type="button" className="btn btn-secondary" onClick={load}>다시 시도</button>}>
          협찬처를 불러오지 못했어요. {errorText(error, 'admin')}
        </Notice>
      )}
      <p className="visually-hidden" role="status" aria-live="polite" aria-atomic="true">{moveStatus}</p>
      <input ref={fileRef} type="file" accept={BANNER_ACCEPT} className="visually-hidden" tabIndex={-1} aria-hidden="true" onChange={picked} />
      {list && (list.length === 0 ? <p className="muted">등록한 협찬처가 없어요. "+ 새 협찬처"로 만들어 주세요.</p> : (
        <ol className="concept-admin-list sponsor-admin-list" ref={listRef}>
          {list.map((s, i) => {
            const href = safeHref(s.linkUrl);
            const off = s.activeYn !== 'Y';
            return (
              <li key={s.sponsorId} className={`concept-admin-item sponsor-admin-item${off ? ' archived' : ''}`}>
                <div className="sponsor-banner-box">
                  {s.bannerUrl ? (
                    <AuthorizedImage url={absolute(s.bannerUrl)} accessToken={accessToken} alt={`${s.name} 배너`} className="sponsor-banner-img" />
                  ) : <span className="sponsor-banner-empty">배너 없음</span>}
                </div>
                <div className="concept-admin-main">
                  <span className="concept-name">{s.name} <span className={`chip${off ? '' : ' chip-confirmed'}`}>{off ? '끔' : '켬'}</span></span>
                  <span className="sponsor-link">
                    {href ? <a href={href} target="_blank" rel="noopener noreferrer">{s.linkUrl}</a> : s.linkUrl ? <span>{s.linkUrl} (링크로 걸 수 없는 주소)</span> : <span className="muted">링크 없음</span>}
                  </span>
                  <span className="concept-desc">{s.sponsorText ? `문구: ${s.sponsorText}` : '문구: 기본 문구'}</span>
                  <span className="access-meta">
                    {s.bannerUrl ? `배너 ${sizeText(s.bannerSize)}` : '배너 없음'} · 바꾼 때 {formatTime(s.modifiedAt ?? s.createdAt)}
                  </span>
                </div>
                <div className="concept-admin-actions">
                  <button type="button" className="btn btn-icon" data-move={`${s.sponsorId}:-1`} disabled={busy || !canMove(list, i, -1)} aria-label={`${s.name} 앞으로`} onClick={() => move(i, -1)}>↑</button>
                  <button type="button" className="btn btn-icon" data-move={`${s.sponsorId}:1`} disabled={busy || !canMove(list, i, 1)} aria-label={`${s.name} 뒤로`} onClick={() => move(i, 1)}>↓</button>
                  <button type="button" className="btn btn-secondary btn-small" disabled={busy} onClick={() => { setNotice(''); setEditing(s); }}>고치기</button>
                  <button type="button" className="btn btn-secondary btn-small" disabled={busy} aria-label={`${s.name} 배너 올리기`} onClick={() => choose(s)}>
                    {s.bannerUrl ? '배너 바꾸기' : '배너 올리기'}
                  </button>
                  {s.bannerUrl && (
                    <button type="button" className="btn btn-secondary btn-small" disabled={busy} aria-label={`${s.name} 배너 지우기`}
                            onClick={() => { setActionError(null); setRemoving(s); }}>배너 지우기</button>
                  )}
                </div>
              </li>
            );
          })}
        </ol>
      ))}
      <p className="muted small">배너는 JPEG·PNG·GIF·WebP, 2MB까지예요.</p>
      {pick && <BannerUpload pick={pick} busy={busy} error={actionError} onClose={() => { setPick(null); setActionError(null); }} onUpload={upload} />}
      {removing && (
        <Modal
          title="배너 지우기"
          busy={busy}
          onClose={() => setRemoving(null)}
          actions={(
            <>
              <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => setRemoving(null)}>닫기</button>
              <button type="button" className="btn btn-danger" disabled={busy} onClick={removeBanner}>{busy ? '지우는 중…' : '지우기'}</button>
            </>
          )}
        >
          <p>{removing.name}의 배너를 지울까요? 이 협찬처를 고른 리뷰의 다음 초안부터 맨 위에 배너 없이 협찬 문구만 들어가요.</p>
          {actionError && <Notice>{errorText(actionError, 'admin')}</Notice>}
        </Modal>
      )}
      <Link to="/" className="back-link">← 리뷰 목록</Link>
    </section>
  );
}

export function AdminSponsors({ api, isAdmin, accessToken }) {
  if (!isAdmin) return <AdminOnly title="협찬처" />;
  return <SponsorsPanel api={api} accessToken={accessToken} />;
}
