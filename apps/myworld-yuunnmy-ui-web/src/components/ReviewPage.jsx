/**
 * @파일명 : ReviewPage
 * @설명 : 화면 2 리뷰 만들기·편집(/reviews/new, /reviews/:id). 폰에서 한 손으로 위→아래 순서:
 *        가게(이름·네이버 장소 고르기·카테고리·협찬) → 시킨 메뉴 줄 → 포인트 줄 → 컨셉 → 사진 → 하단 고정 "초안 만들기".
 *        새 리뷰는 고른 사진을 들고 있다가 "저장"·"초안 만들기"에서 리뷰를 만든 뒤 한 장씩 올린다.
 *        "초안 만들기"는 바뀐 칸을 저장하고, 사진이 다 올라간 뒤 초안을 시작한다(실패한 사진이 있으면 멈추고 알린다).
 *        사진을 올리는 중에 떠나면 묻는다. 확정(CONFIRMED)한 리뷰는 모두 읽기 전용이다.
 *        직접 적는 위치 칸은 없다(T-40an). 예전 리뷰에 위치가 있으면 읽기 글로 보이고 "지우기" 뒤 저장하면 PATCH location: ""로 지운다.
 *        협찬을 켜면 협찬처(켜진 목록, GET /review/sponsors)와 "선택 안 함"을 고른다(T-40aq). 목록은 협찬을 처음 켤 때 한 번 읽는다.
 *        고른 협찬처의 문구는 협찬 문구 칸의 자리표시로 보인다(비워 두면 그 문구를 쓴다).
 *        협찬처 아래에는 캠페인 협찬 코드(HTML) 여러 줄 칸이 있다(T-40bb). 코드는 글자로만 다루고 그리지 않는다(추적 이미지를 부르지 않게).
 *        저장된 코드는 "코드 있음(링크 host, 이미지 n개)"로 요약하고, 서버 400(errors.sponsorCode)은 칸 아래 안내로 보인다.
 */
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { DRAFT_STATUS_LABELS, errorText, statusLabel } from '../lib/messages.js';
import {
  LIMITS, POLL_INTERVAL_MS, createBody, createReviewLoader, draftPath, firstErrorField, formFromReview, patchBody, pollStep, resolveConceptId, reviewPath, validateForm,
} from '../lib/review.js';
import { summary } from '../lib/uploadQueue.js';
import { uploads } from '../lib/uploadStore.js';
import { Link, navigate, setLeaveGuard } from '../router.jsx';
import { ConceptPicker } from './ConceptPicker.jsx';
import { menusFromReview, sameMenus, settleMenusError } from '../lib/menus.js';
import { clearedPhotoCount, photosAfterMenus } from '../lib/photoMenu.js';
import { MenusEditor } from './MenusEditor.jsx';
import { Notice } from './Notice.jsx';
import { PhotoManager } from './PhotoManager.jsx';
import { PlacePicker } from './PlacePicker.jsx';
import { PointsEditor } from './PointsEditor.jsx';
import { SponsorPicker } from './SponsorPicker.jsx';
import { SPONSOR_CODE_HINT, SPONSOR_CODE_LIMIT, codeLength, findSponsor, sponsorCodeSummaryText, sponsorTextHint } from '../lib/sponsors.js';
import { useUploads } from './useUploads.js';

const NEW_QUEUE = 'new';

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

/* 협찬 코드 칸(T-40bb). 저장된 코드와 같으면 요약을 안내 칸에 함께 보인다 */
function SponsorCodeField({ fid, form, setForm, error, savedCode }) {
  const id = fid('sponsorCode');
  const saved = String(savedCode ?? '').trim();
  const same = saved !== '' && form.sponsorCode.trim() === saved;
  return (
    <div className="field">
      <label className="field-label" htmlFor={id}>협찬 코드</label>
      <textarea id={id} className="input textarea mono sponsor-code-input" rows={4} value={form.sponsorCode} spellCheck={false}
                autoComplete="off" autoCapitalize="off" placeholder={'<a href="https://…"><img src="https://…"></a>'}
                aria-invalid={error ? 'true' : undefined} aria-describedby={`${id}-hint${error ? ` ${id}-error` : ''}`}
                onChange={(e) => setForm((f) => ({ ...f, sponsorCode: e.target.value }))} />
      <div className="field-foot">
        <span className="field-hint" id={`${id}-hint`}>
          {same && <strong className="sponsor-code-summary">{sponsorCodeSummaryText(saved)}. </strong>}
          {SPONSOR_CODE_HINT}
        </span>
        <span className="field-count" aria-hidden="true">{codeLength(form.sponsorCode)}/{SPONSOR_CODE_LIMIT}</span>
      </div>
      {error && <span className="field-error" id={`${id}-error`}><span aria-hidden="true">! </span>{error}</span>}
    </div>
  );
}

function StoreCard({ fid, base, reviews, form, setForm, errors, readOnly, savedLocation, savedCode, sponsors }) {
  const described = (name) => (errors[name] ? `${fid(name)}-error` : `${fid(name)}-hint`);
  const text = (name, label, hint, extra = {}) => (
    <Field id={fid(name)} label={label} hint={hint} error={errors[name]} count={form[name].length} limit={LIMITS[name]}>
      <input id={fid(name)} className="input" value={form[name]} maxLength={LIMITS[name]}
             aria-invalid={errors[name] ? 'true' : undefined} aria-describedby={described(name)}
             onChange={(e) => setForm((f) => ({ ...f, [name]: e.target.value }))} {...extra} />
    </Field>
  );
  return (
    <section className="card" aria-labelledby={fid('store-title')}>
      <h2 className="section-title" id={fid('store-title')}>가게</h2>
      <fieldset className="form-grid" disabled={readOnly}>
        {text('storeName', '가게 이름 (필수)', '', { required: true, autoComplete: 'off', enterKeyHint: 'next' })}
      </fieldset>
      <PlacePicker idBase={base} reviews={reviews} storeName={form.storeName} storeNameId={fid('storeName')} nextId={fid('category')} value={form.place} readOnly={readOnly}
                   onChange={(place) => setForm((f) => ({ ...f, place }))} />
      <fieldset className="form-grid store-more" disabled={readOnly}>
        {text('category', '카테고리', '블로그 카테고리. 비슷한 과거 글을 고를 때 써요.', { autoComplete: 'off', enterKeyHint: 'next' })}
        <OldLocation fid={fid} saved={savedLocation} value={form.location} readOnly={readOnly}
                     onClear={() => setForm((f) => ({ ...f, location: '' }))} />
        <div className="field">
          <span className="field-label" id={fid('sponsored-label')}>협찬</span>
          <button type="button" role="switch" className="switch" aria-checked={form.sponsoredYn === 'Y'} aria-labelledby={fid('sponsored-label')}
                  onClick={() => setForm((f) => (f.sponsoredYn === 'Y' ? { ...f, sponsoredYn: 'N', sponsorId: '', sponsorCode: '' } : { ...f, sponsoredYn: 'Y' }))}>
            <span className="switch-track" aria-hidden="true"><span className="switch-thumb" /></span>
            <span>{form.sponsoredYn === 'Y' ? '협찬 받은 리뷰' : '협찬 아님'}</span>
          </button>
        </div>
        {form.sponsoredYn === 'Y' && (
          <SponsorPicker idBase={base} sponsors={sponsors} value={form.sponsorId} disabled={readOnly} onRetry={sponsors.reload}
                         onChange={(sponsorId) => setForm((f) => ({ ...f, sponsorId }))} />
        )}
        {form.sponsoredYn === 'Y' && <SponsorCodeField fid={fid} form={form} setForm={setForm} error={errors.sponsorCode} savedCode={savedCode} />}
        {form.sponsoredYn === 'Y' && (() => {
          const { placeholder, hint } = sponsorTextHint(findSponsor(sponsors.list, form.sponsorId));
          return text('sponsorText', '협찬 문구', hint, placeholder ? { placeholder } : {});
        })()}
      </fieldset>
    </section>
  );
}

/*
 * 예전에 직접 적은 위치(T-40an 전 리뷰). 새로 적을 수는 없고 읽기 글과 "지우기"만 둔다.
 * 지우면 저장할 때 PATCH location: ""로 지운다. 지우기 뒤 포커스는 남은 안내 글로 옮긴다
 */
function OldLocation({ fid, saved, value, readOnly, onClear }) {
  const noteRef = useRef(null);
  const [cleared, setCleared] = useState(false);
  useEffect(() => { if (cleared) noteRef.current?.focus(); }, [cleared]);
  if (!saved) return null;
  if (!value) {
    return (
      <p className="muted small" id={fid('location-note')} ref={noteRef} tabIndex={-1}>
        예전에 적은 위치를 지웠어요. 저장하면 반영돼요.
      </p>
    );
  }
  return (
    <div className="field old-location" role="group" aria-labelledby={fid('location-label')}>
      <span className="field-label" id={fid('location-label')}>예전에 적은 위치</span>
      <div className="old-location-row">
        <span className="old-location-text">{value}</span>
        {!readOnly && (
          <button type="button" className="btn btn-secondary btn-small" aria-describedby={fid('location-hint')}
                  onClick={() => { setCleared(true); onClear(); }}>지우기</button>
        )}
      </div>
      {!readOnly && <span className="field-hint" id={fid('location-hint')}>이제 위치는 지도 장소로 골라요. 이 글은 고칠 수 없고 지울 수만 있어요.</span>}
    </div>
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

function DraftSection({ review, drafts, poll, error }) {
  const drafting = review.draftingYn === 'Y';
  return (
    <section className="card" aria-labelledby="drafts-title">
      {drafting && poll?.outcome === 'wait' && <ProgressBar label="초안 만드는 중" />}
      <h2 className="section-title" id="drafts-title">초안</h2>
      {drafting && (
        <p className="muted" id="drafting-reason" role="status">
          {poll?.outcome === 'timeout'
            ? '아직 만드는 중이에요. 시간이 걸리니 나중에 다시 와서 보세요.'
            : '초안 만드는 중이에요. 몇 분 걸릴 수 있어요. 끝나면 새 초안을 열어요. 그동안 사진은 바꿀 수 없어요.'}
        </p>
      )}
      {error && <Notice>{errorText(error, 'draft')}</Notice>}
      {review.draftError && !drafting && <Notice>초안을 만들지 못했어요: {review.draftError}</Notice>}
      {drafts && drafts.length === 0 && !drafting && <p className="muted">아직 초안이 없어요. 메뉴·포인트와 사진을 넣은 뒤 아래 "초안 만들기"를 눌러 주세요.</p>}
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

/* 고를 수 있는 협찬처. enabled(협찬을 켬)가 처음 참이 될 때 한 번 읽는다 */
function useSponsors(reviews, enabled) {
  const [state, setState] = useState({ list: null, error: null });
  const started = useRef(false);
  const load = useCallback(() => {
    started.current = true;
    setState({ list: null, error: null });
    reviews.sponsors()
      .then((list) => setState({ list: Array.isArray(list) ? list : [], error: null }))
      .catch((error) => setState({ list: null, error }));
  }, [reviews]);
  useEffect(() => { if (enabled && !started.current) load(); }, [enabled, load]);
  return { ...state, reload: load };
}

function useConcepts(reviews) {
  const [state, setState] = useState({ list: null, error: null });
  const load = useCallback(() => {
    setState({ list: null, error: null });
    reviews.concepts()
      .then((list) => setState({ list: Array.isArray(list) ? [...list].sort((a, b) => (a.sort ?? 0) - (b.sort ?? 0)) : [], error: null }))
      .catch((error) => setState({ list: null, error }));
  }, [reviews]);
  useEffect(() => { load(); }, [load]);
  return { ...state, reload: load };
}

const SAVE_MESSAGES = {
  saved: '저장했어요.',
  same: '바뀐 것이 없어요.',
  'saved-menus-cleared': '저장했어요. 목록에서 빠진 메뉴를 고른 사진은 "AI가 판단"으로 돌아갔어요.',
};

export function ReviewPage({ reviews, accessToken, reviewId }) {
  const isNew = !reviewId;
  const queueId = reviewId ?? NEW_QUEUE;
  const [review, setReviewState] = useState(null);
  /* PATCH·초안 시작 응답에는 사진 목록이 없으므로 있던 사진을 남긴다 */
  const setReview = useCallback((next) => setReviewState((r) => (next ? { ...r, ...next, photos: next.photos ?? r?.photos } : next)), []);
  const [drafts, setDrafts] = useState(null);
  const [form, setForm] = useState(() => formFromReview(null));
  const [errors, setErrors] = useState({});
  const [loadError, setLoadError] = useState(null);
  const [saveError, setSaveError] = useState(null);
  const [draftError, setDraftError] = useState(null);
  const [busy, setBusy] = useState(null); /* null | 'save' | 'draft' */
  const [message, setMessage] = useState('');
  const concepts = useConcepts(reviews);
  const sponsors = useSponsors(reviews, form.sponsoredYn === 'Y');
  const upload = useUploads(queueId);
  const sum = summary(upload.queue);
  const formRef = useRef(null);
  const base = useId();
  const fid = (name) => `${base}-${name}`;
  const { poll, restart } = useDraftPolling(reviews, review, setReview);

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

  /* 사진을 바꾼 뒤에는 리뷰(사진 목록)만 다시 읽는다. 폼에 저장하지 않은 내용이 있을 수 있다. 실패하면 지금 목록을 둔다 */
  const reloadReview = useCallback(() => loader.reloadReview().catch(() => undefined), [loader]);

  useEffect(() => { load(); }, [load]);

  const readOnly = review?.status === 'CONFIRMED';
  const drafting = review?.draftingYn === 'Y';

  /* 고친·보관된 컨셉 버전이면 같은 이름의 지금 컨셉으로 */
  useEffect(() => {
    if (!concepts.list || !review) return;
    const resolved = resolveConceptId(review.conceptId, review.conceptName, concepts.list);
    if (resolved !== (review.conceptId ?? '')) setForm((f) => (f.conceptId === (review.conceptId ?? '') ? { ...f, conceptId: resolved } : f));
  }, [concepts.list, review?.conceptId]);

  /* 만든 리뷰의 사진 줄을 한 장씩 보낸다. 화면을 떠나면 다음 장부터 멈춘다 */
  useEffect(() => {
    if (isNew || !review?.reviewId || readOnly) return undefined;
    uploads.start(reviewId, {
      upload: (file) => reviews.uploadPhoto(reviewId, file),
      reorder: (photoIds) => reviews.reorderPhotos(reviewId, photoIds),
      onUploaded: (photos) => (Array.isArray(photos) ? setReview({ photos }) : reloadReview()),
      describe: (e) => errorText(e, 'photo'),
    });
    return () => uploads.stop(reviewId);
  }, [isNew, review?.reviewId, readOnly, reviewId, reviews, setReview, reloadReview]);

  /* 생성이 끝나 버전이 늘면 목록을 다시 받는다 */
  const latest = review?.latestDraftVersion ?? 0;
  useEffect(() => {
    if (isNew || !review) return;
    if ((drafts?.[0]?.version ?? 0) < latest) reviews.drafts(reviewId).then((d) => setDrafts(d ?? [])).catch(() => {});
  }, [latest]);

  /* 떠나기 확인: 사진을 올리는 중, 또는 새 리뷰에 적거나 고른 것이 있으면 */
  const dirtyNew = isNew && (JSON.stringify(form) !== JSON.stringify(formFromReview(null)) || upload.queue.length > 0);
  const guardRef = useRef({});
  guardRef.current = { active: sum.active && !isNew, dirtyNew };
  useEffect(() => setLeaveGuard(() => {
    const { active, dirtyNew: dirty } = guardRef.current;
    if (active) {
      if (!window.confirm('사진을 올리는 중이에요. 떠나면 아직 올리지 않은 사진은 올리지 않아요. 떠날까요?')) return false;
      uploads.dropWaiting(queueId);
      return true;
    }
    if (dirty) {
      if (!window.confirm('저장하지 않은 새 리뷰가 있어요. 떠날까요?')) return false;
      uploads.dropWaiting(NEW_QUEUE);
      uploads.setAutoDraft(NEW_QUEUE, false);
      return true;
    }
    return true;
  }), [queueId]);
  useEffect(() => {
    if (!(sum.active && !isNew) && !dirtyNew) return undefined;
    const onBeforeUnload = (e) => { e.preventDefault(); e.returnValue = ''; };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [sum.active, isNew, dirtyNew]);

  const startDraft = useCallback(async () => {
    setDraftError(null);
    setBusy('draft');
    try {
      const next = await reviews.startDraft(reviewId);
      restart();
      setReview(next);
      setMessage('초안 만들기를 시작했어요.');
    } catch (e) {
      setDraftError(e);
    } finally {
      setBusy(null);
    }
  }, [reviews, reviewId, setReview]);

  /* 사진이 다 올라가면 초안을 만든다(새 리뷰에서 넘어왔거나, 올리는 중에 "초안 만들기"를 눌렀을 때) */
  useEffect(() => {
    if (isNew || !review || !upload.autoDraft || sum.active) return;
    uploads.setAutoDraft(reviewId, false);
    if (sum.failed > 0) {
      setMessage('');
      setDraftError({ local: true, message: `올리지 못한 사진이 ${sum.failed}장 있어 초안을 만들지 않았어요. 다시 시도하거나 뺀 뒤 "초안 만들기"를 눌러 주세요.` });
      return;
    }
    startDraft();
  }, [isNew, review?.reviewId, upload.autoDraft, sum.active, sum.failed]);

  /* 검사. 문제가 있으면 첫 칸으로 포커스를 옮기고 false */
  const check = () => {
    const found = validateForm(form, { concepts: concepts.list ?? [] });
    setErrors(found);
    const first = firstErrorField(found);
    if (!first) return true;
    const id = first === 'points' ? fid('points-0') : first === 'menus' ? fid('menus-0') : fid(first);
    const el = document.getElementById(id) ?? formRef.current?.querySelector('input:not([disabled])');
    el?.focus();
    el?.scrollIntoView?.({ block: 'center' });
    return false;
  };

  /* 저장: 새 리뷰는 만들고 고른 사진 줄을 그 리뷰로 넘긴다. 있는 리뷰는 바뀐 칸만 PATCH */
  const persist = async ({ thenDraft }) => {
    setSaveError(null);
    setDraftError(null);
    setMessage('');
    if (!check()) return null;
    if (isNew) {
      if (thenDraft && sum.waiting === 0) {
        setDraftError({ local: true, message: '사진을 한 장 이상 골라 주세요. 초안은 사진을 보며 써요.' });
        return null;
      }
      const created = await reviews.create(createBody(form));
      uploads.move(NEW_QUEUE, created.reviewId);
      if (thenDraft) uploads.setAutoDraft(created.reviewId, true);
      navigate(reviewPath(created.reviewId), { replace: true, force: true });
      return null;
    }
    const body = patchBody(review, form);
    if (!body) return 'same';
    const next = await reviews.update(reviewId, body);
    if (!body.menus) {
      setReview(next);
      setForm(formFromReview(next));
      return 'saved';
    }
    /* 메뉴에서 빠진 이름을 고른 사진은 서버가 지정을 푼다. PATCH 응답에는 사진이 없어 바로 맞춘 뒤 서버 목록을 다시 읽는다 */
    const before = review.photos ?? [];
    setReview({ ...next, photos: photosAfterMenus(before, next.menus) });
    setForm(formFromReview(next));
    await reloadReview();
    return clearedPhotoCount(before, photosAfterMenus(before, next.menus)) > 0 ? 'saved-menus-cleared' : 'saved';
  };

  const save = async () => {
    setBusy('save');
    try {
      const done = await persist({ thenDraft: false });
      if (done) setMessage(SAVE_MESSAGES[done] ?? '저장했어요.');
    } catch (err) {
      setSaveError(err);
      if (err?.fields) setErrors(err.fields);
    } finally {
      setBusy(null);
    }
  };

  const makeDraft = async () => {
    setBusy('save');
    let done = null;
    try {
      done = await persist({ thenDraft: true });
    } catch (err) {
      setSaveError(err);
      if (err?.fields) setErrors(err.fields);
    } finally {
      setBusy(null);
    }
    if (!done) return;
    if (sum.active) {
      uploads.setAutoDraft(reviewId, true);
      setMessage('사진을 다 올리면 초안을 만들어요.');
      return;
    }
    if (sum.failed > 0) {
      setDraftError({ local: true, message: `올리지 못한 사진이 ${sum.failed}장 있어요. 다시 시도하거나 뺀 뒤 초안을 만들어 주세요.` });
      return;
    }
    if ((review.photos ?? []).length === 0) {
      setDraftError({ local: true, message: '사진을 한 장 이상 올린 뒤 초안을 만들어 주세요.' });
      return;
    }
    await startDraft();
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

  const waitingDraft = upload.autoDraft && sum.active;
  const draftLabel = drafting ? '초안 만드는 중…' : busy === 'draft' ? '요청 중…' : waitingDraft ? `사진 올린 뒤 초안 (${upload.uploaded}/${upload.total})` : '초안 만들기';

  return (
    <div className="stack review-page">
      <section className="card">
        <Link to="/" className="back-link">← 내 리뷰</Link>
        <div className="page-head">
          <h1 className="page-title">{isNew ? '새 리뷰' : review.storeName}</h1>
          {!isNew && <span className={`chip chip-${String(review.status).toLowerCase()}`}>{statusLabel(review.status)}</span>}
        </div>
        {readOnly && <Notice tone="info">확정한 리뷰예요. 메뉴·포인트·사진·초안을 더 고칠 수 없어요.</Notice>}
        {isNew && <p className="muted small page-lead">가게와 시킨 메뉴, 포인트 몇 줄을 적고, 컨셉을 고르고, 사진을 올리면 초안을 써 드려요.</p>}
      </section>
      <form ref={formRef} className="stack" onSubmit={(e) => e.preventDefault()} noValidate aria-label="리뷰 입력">
        <StoreCard fid={fid} base={base} reviews={reviews} form={form} setForm={setForm} errors={errors} readOnly={readOnly} savedLocation={review?.location} savedCode={review?.sponsoredYn === 'Y' ? review?.sponsorCode : ''} sponsors={sponsors} />
        <section className="card" aria-labelledby={fid('menus-label')}>
          <h2 className="section-title" id={fid('menus-label')}>시킨 메뉴{readOnly ? '' : ' (필수)'}</h2>
          {!readOnly && <p className="muted small">한 줄에 메뉴 하나. 초안이 메뉴 이름을 그대로 써요. 가격은 적고 싶을 때만.</p>}
          <MenusEditor idBase={base} lines={form.menus} errors={errors} readOnly={readOnly}
                       onChange={(menus) => { setForm((f) => ({ ...f, menus })); setErrors((e) => settleMenusError(e, menus)); }} />
        </section>
        <section className="card" aria-labelledby={fid('points-label')}>
          <h2 className="section-title" id={fid('points-label')}>포인트</h2>
          <p className="muted small">기억하고 싶은 것을 한 줄에 하나씩. 메뉴, 맛, 가격, 분위기 무엇이든 짧게 적어요.</p>
          <PointsEditor idBase={base} lines={form.points} errors={errors} disabled={readOnly}
                        onChange={(points) => setForm((f) => ({ ...f, points }))} />
        </section>
        <section className="card" aria-labelledby={fid('conceptId-label')}>
          <h2 className="section-title" id={fid('conceptId-label')}>포스팅 컨셉</h2>
          <p className="muted small">초안의 분위기예요. 말투는 블로그 말투 가이드를 따라요.</p>
          <ConceptPicker idBase={base} concepts={concepts} value={form.conceptId} error={errors.conceptId} disabled={readOnly}
                         previousName={review?.conceptName && !form.conceptId ? review.conceptName : null}
                         onRetry={concepts.reload} onChange={(conceptId) => setForm((f) => ({ ...f, conceptId }))} />
        </section>
      </form>
      <PhotoManager reviews={reviews} accessToken={accessToken} review={review} queueId={queueId}
                    setReview={setReview} reload={reloadReview} readOnly={readOnly}
                    menusDirty={!!review && !sameMenus(form.menus, menusFromReview(review.menus))} />
      {!isNew && <DraftSection review={review} drafts={drafts} poll={poll} error={null} />}
      {!readOnly && (
        <div className="action-bar" role="region" aria-label="저장과 초안 만들기">
          {(saveError || draftError || message) && (
            <div className="action-bar-message">
              {saveError && <Notice>{errorText(saveError)}</Notice>}
              {draftError && <Notice>{draftError.local ? draftError.message : errorText(draftError, 'draft')}</Notice>}
              {message && !saveError && !draftError && <p className="saved" role="status">{message}</p>}
            </div>
          )}
          <div className="action-bar-buttons">
            <button type="button" className="btn btn-secondary" disabled={!!busy} onClick={save}>{busy === 'save' ? '저장 중…' : '저장'}</button>
            <button type="button" className="btn btn-primary action-main" disabled={!!busy || drafting || waitingDraft}
                    aria-describedby={drafting ? 'drafting-reason' : undefined} onClick={makeDraft}>
              {draftLabel}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
