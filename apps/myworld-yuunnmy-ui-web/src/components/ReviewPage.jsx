/**
 * @파일명 : ReviewPage
 * @설명 : 화면 2 리뷰 만들기·편집(/reviews/new, /reviews/:id). 메모 폼, 사진, 초안 만들기와 기다리기, 초안 버전 목록.
 *        확정(CONFIRMED)한 리뷰는 모두 읽기 전용이다.
 */
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { DRAFT_STATUS_LABELS, errorText, statusLabel } from '../lib/messages.js';
import {
  LIMITS, MEMO_FIELDS, POLL_INTERVAL_MS, createBody, createReviewLoader, draftPath, formFromReview, patchBody, pollStep, reviewPath, validateForm,
} from '../lib/review.js';
import { Link, navigate } from '../router.jsx';
import { Notice } from './Notice.jsx';
import { PhotoManager } from './PhotoManager.jsx';

function Field({ label, hint, error, count, limit, children, id }) {
  return (
    <div className="field">
      <label className="field-label" htmlFor={id}>{label}</label>
      {children}
      <div className="field-foot">
        {error ? <span className="field-error" id={`${id}-error`}><span aria-hidden="true">! </span>{error}</span> : <span className="field-hint" id={`${id}-hint`}>{hint}</span>}
        {limit && <span className="field-count" aria-hidden="true">{count}/{limit}</span>}
      </div>
    </div>
  );
}

function ReviewForm({ form, setForm, errors, readOnly }) {
  const base = useId();
  const fid = (name) => `${base}-${name}`;
  const described = (name) => (errors[name] ? `${fid(name)}-error` : `${fid(name)}-hint`);
  const setMemo = (key, value) => setForm((f) => ({ ...f, memo: { ...f.memo, [key]: value } }));
  return (
    <fieldset className="form-grid" disabled={readOnly}>
      <legend className="visually-hidden">리뷰 메모</legend>
      <Field id={fid('storeName')} label="가게 이름 (필수)" error={errors.storeName} count={form.storeName.length} limit={LIMITS.storeName}>
        <input id={fid('storeName')} className="input" value={form.storeName} maxLength={LIMITS.storeName} required
               aria-invalid={errors.storeName ? 'true' : undefined} aria-describedby={described('storeName')}
               onChange={(e) => setForm((f) => ({ ...f, storeName: e.target.value }))} />
      </Field>
      <Field id={fid('category')} label="카테고리" hint="블로그 카테고리. 비슷한 과거 글을 고를 때 써요." error={errors.category} count={form.category.length} limit={LIMITS.category}>
        <input id={fid('category')} className="input" value={form.category} maxLength={LIMITS.category}
               aria-invalid={errors.category ? 'true' : undefined} aria-describedby={described('category')}
               onChange={(e) => setForm((f) => ({ ...f, category: e.target.value }))} />
      </Field>
      {MEMO_FIELDS.map(({ key, label }) => (
        <Field key={key} id={fid(key)} label={label} error={errors[`memo.${key}`]} count={form.memo[key].length} limit={LIMITS.memo}>
          <textarea id={fid(key)} className="input textarea" rows={key === 'etc' ? 4 : 2} value={form.memo[key]} maxLength={LIMITS.memo}
                    aria-invalid={errors[`memo.${key}`] ? 'true' : undefined} aria-describedby={described(key)}
                    onChange={(e) => setMemo(key, e.target.value)} />
        </Field>
      ))}
      <div className="field">
        <span className="field-label" id={fid('sponsored-label')}>협찬</span>
        <button type="button" role="switch" className="switch" aria-checked={form.sponsoredYn === 'Y'} aria-labelledby={fid('sponsored-label')}
                onClick={() => setForm((f) => ({ ...f, sponsoredYn: f.sponsoredYn === 'Y' ? 'N' : 'Y' }))}>
          <span className="switch-track" aria-hidden="true"><span className="switch-thumb" /></span>
          <span>{form.sponsoredYn === 'Y' ? '협찬 받은 리뷰' : '협찬 아님'}</span>
        </button>
      </div>
      {form.sponsoredYn === 'Y' && (
        <Field id={fid('sponsorText')} label="협찬 문구" hint="비워 두면 서버 기본 문구를 초안 맨 위에 넣어요." error={errors.sponsorText} count={form.sponsorText.length} limit={LIMITS.sponsorText}>
          <input id={fid('sponsorText')} className="input" value={form.sponsorText} maxLength={LIMITS.sponsorText}
                 aria-invalid={errors.sponsorText ? 'true' : undefined} aria-describedby={described('sponsorText')}
                 onChange={(e) => setForm((f) => ({ ...f, sponsorText: e.target.value }))} />
        </Field>
      )}
    </fieldset>
  );
}

/* 초안 만들기 → 끝날 때까지 몇 초마다 리뷰를 다시 읽는다. 화면을 떠나면 멈춘다 */
function useDraftPolling(reviews, review, setReview) {
  const [poll, setPoll] = useState(null); /* { startedAt, startVersion, outcome } */
  const drafting = review?.draftingYn === 'Y';
  const reviewId = review?.reviewId;

  useEffect(() => {
    if (drafting && !poll) setPoll({ startedAt: Date.now(), startVersion: review.latestDraftVersion ?? 0, outcome: 'wait' });
  }, [drafting, poll, review]);

  useEffect(() => {
    if (!poll || poll.outcome !== 'wait' || !reviewId) return undefined;
    let active = true;
    const timer = setTimeout(async () => {
      try {
        const next = await reviews.get(reviewId);
        if (!active) return;
        setReview(next);
        const outcome = pollStep({ review: next, startedAt: poll.startedAt, now: Date.now(), startVersion: poll.startVersion });
        if (outcome === 'done') navigate(draftPath(reviewId, next.latestDraftVersion));
        else setPoll((p) => ({ ...p, outcome, tick: (p.tick ?? 0) + 1 }));
      } catch {
        if (active) setPoll((p) => ({ ...p, tick: (p.tick ?? 0) + 1 }));
      }
    }, POLL_INTERVAL_MS);
    return () => { active = false; clearTimeout(timer); };
  }, [poll, reviewId, reviews, setReview]);

  const restart = () => setPoll(null);
  return { poll, restart };
}

function DraftSection({ reviews, review, setReview, drafts, readOnly }) {
  const [error, setError] = useState(null);
  const [starting, setStarting] = useState(false);
  const { poll, restart } = useDraftPolling(reviews, review, setReview);
  const drafting = review.draftingYn === 'Y';

  const start = async () => {
    setError(null);
    setStarting(true);
    try {
      const next = await reviews.startDraft(review.reviewId);
      restart();
      setReview(next);
    } catch (e) {
      setError(e);
    } finally {
      setStarting(false);
    }
  };

  return (
    <section className="card" aria-labelledby="drafts-title">
      {drafting && poll?.outcome === 'wait' && <ProgressBar label="초안 만드는 중" />}
      <div className="section-head">
        <h2 className="section-title" id="drafts-title">초안</h2>
        {!readOnly && (
          <button type="button" className="btn btn-primary" onClick={start} disabled={drafting || starting} aria-describedby={drafting ? 'drafting-reason' : undefined}>
            {starting ? '요청 중…' : '초안 만들기'}
          </button>
        )}
      </div>
      {drafting && (
        <p className="muted" id="drafting-reason" role="status">
          {poll?.outcome === 'timeout'
            ? '아직 만드는 중이에요. 시간이 걸리니 나중에 다시 와서 보세요.'
            : '초안 만드는 중이에요. 몇 분 걸릴 수 있어요. 끝나면 새 초안을 열어요. 그동안 사진은 바꿀 수 없어요.'}
        </p>
      )}
      {error && <Notice>{errorText(error, 'draft')}</Notice>}
      {review.draftError && !drafting && <Notice>초안을 만들지 못했어요: {review.draftError}</Notice>}
      {drafts && drafts.length === 0 && !drafting && <p className="muted">아직 초안이 없어요. 사진과 메모를 넣은 뒤 "초안 만들기"를 눌러 주세요.</p>}
      {drafts && drafts.length > 0 && (
        <ul className="draft-list">
          {drafts.map((d) => (
            <li key={d.version}>
              <Link to={draftPath(review.reviewId, d.version)} className="draft-link">
                <span className="draft-version">{d.version}번째 초안</span>
                <span className="draft-title">{d.title}</span>
                <span className={`chip chip-${String(d.status).toLowerCase()}`}>{DRAFT_STATUS_LABELS[d.status] ?? d.status}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

export function ReviewPage({ reviews, accessToken, reviewId }) {
  const isNew = !reviewId;
  const [review, setReviewState] = useState(null);
  /* PATCH·초안 시작 응답에는 사진 목록이 없으므로 있던 사진을 남긴다 */
  const setReview = useCallback((next) => setReviewState((r) => (next ? { ...r, ...next, photos: next.photos ?? r?.photos } : next)), []);
  const [drafts, setDrafts] = useState(null);
  const [form, setForm] = useState(() => formFromReview(null));
  const [errors, setErrors] = useState({});
  const [loadError, setLoadError] = useState(null);
  const [saveError, setSaveError] = useState(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const formRef = useRef(null);

  const loader = useMemo(
    () => createReviewLoader({ reviews, reviewId, setReview, setForm, setDrafts }),
    [reviews, reviewId, setReview],
  );

  const load = useCallback(async () => {
    if (isNew) return;
    setLoadError(null);
    try {
      await loader.load();
    } catch (e) {
      setLoadError(e);
    }
  }, [isNew, loader]);

  /* 사진을 바꾼 뒤에는 리뷰(사진 목록)만 다시 읽는다. 폼에 저장하지 않은 메모가 있을 수 있다. 실패하면 지금 목록을 둔다 */
  const reloadReview = useCallback(() => loader.reloadReview().catch(() => undefined), [loader]);

  useEffect(() => { load(); }, [load]);

  /* 생성이 끝나 버전이 늘면 목록을 다시 받는다 */
  const latest = review?.latestDraftVersion ?? 0;
  useEffect(() => {
    if (isNew || !review) return;
    if ((drafts?.[0]?.version ?? 0) < latest) reviews.drafts(reviewId).then((d) => setDrafts(d ?? [])).catch(() => {});
  }, [latest]);

  const readOnly = review?.status === 'CONFIRMED';

  const save = async (e) => {
    e.preventDefault();
    setSaveError(null);
    setSaved(false);
    const found = validateForm(form);
    setErrors(found);
    if (Object.keys(found).length) {
      const first = Object.keys(found)[0].replace('memo.', '');
      formRef.current?.querySelector(`[id$="-${first}"]`)?.focus();
      return;
    }
    setSaving(true);
    try {
      if (isNew) {
        const created = await reviews.create(createBody(form));
        navigate(reviewPath(created.reviewId), { replace: true });
        return;
      }
      const body = patchBody(review, form);
      if (body) {
        const next = await reviews.update(reviewId, body);
        setReview(next);
        setForm(formFromReview(next));
      }
      setSaved(true);
    } catch (err) {
      setSaveError(err);
      if (err?.fields) setErrors(Object.fromEntries(Object.entries(err.fields).map(([k, v]) => [k, v])));
    } finally {
      setSaving(false);
    }
  };

  if (loadError) {
    return (
      <section className="card">
        <Link to="/" className="back-link">← 내 리뷰</Link>
        <Notice action={<button type="button" className="btn btn-secondary" onClick={load}>다시 시도</button>}>
          리뷰를 불러오지 못했어요. {errorText(loadError)}
        </Notice>
      </section>
    );
  }
  if (!isNew && !review) {
    return <section className="card card-loading"><ProgressBar label="리뷰 불러오는 중" /><p className="muted">불러오는 중…</p></section>;
  }

  return (
    <div className="stack">
      <section className="card">
        <Link to="/" className="back-link">← 내 리뷰</Link>
        <div className="page-head">
          <h1 className="page-title">{isNew ? '새 리뷰' : review.storeName}</h1>
          {!isNew && <span className={`chip chip-${String(review.status).toLowerCase()}`}>{statusLabel(review.status)}</span>}
        </div>
        {readOnly && <Notice tone="info">확정한 리뷰예요. 메모·사진·초안을 더 고칠 수 없어요.</Notice>}
        <form ref={formRef} onSubmit={save} noValidate>
          <ReviewForm form={form} setForm={setForm} errors={errors} readOnly={readOnly} />
          {saveError && <Notice>{errorText(saveError)}</Notice>}
          {!readOnly && (
            <div className="form-actions">
              <button type="submit" className="btn btn-primary" disabled={saving}>{saving ? '저장 중…' : isNew ? '만들기' : '메모 저장'}</button>
              {saved && <span className="saved" role="status">저장했어요.</span>}
            </div>
          )}
        </form>
      </section>
      {isNew ? (
        <section className="card"><p className="muted">리뷰를 만든 뒤 사진을 올리고 초안을 만들 수 있어요.</p></section>
      ) : (
        <>
          <PhotoManager reviews={reviews} accessToken={accessToken} review={review} setReview={setReview} reload={reloadReview} readOnly={readOnly} />
          <DraftSection reviews={reviews} review={review} setReview={setReview} drafts={drafts} readOnly={readOnly} />
        </>
      )}
    </div>
  );
}
