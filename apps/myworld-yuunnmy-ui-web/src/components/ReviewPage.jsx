/**
 * @파일명 : ReviewPage
 * @설명 : 화면 2 리뷰 만들기·편집(/reviews/new, /reviews/:id). 폰에서 한 손으로 위→아래 순서:
 *        가게(이름·네이버 장소 고르기·카테고리·협찬 코드) → 시킨 메뉴 줄 → 포인트 줄 → 컨셉 → 작가에게 추가 요청 → 사진 → 하단 고정 "초안 만들기".
 *        새 리뷰는 고른 사진을 들고 있다가 "저장"·"초안 만들기"에서 리뷰를 만든 뒤 한 장씩 올린다.
 *        "초안 만들기"는 바뀐 칸을 저장하고, 사진이 다 올라간 뒤 초안을 시작한다(실패한 사진이 있으면 멈추고 알린다).
 *        시작하면 기다리게 하지 않는다(T-40bh): "다른 일 하셔도 돼요" 안내만 두고, 끝나면 이 화면에서는 초안 목록과 "초안 보기" 링크를,
 *        목록에서는 "초안 완료" 배지를 보인다. 초안 목록 줄마다 그 초안의 비용 합계 한 줄(usageTotal).
 *        저장하지 않은 고침이 있거나 사진을 올리는 중에 떠나면 한 창으로 묻고, 새로 고침·창 닫기는 브라우저가 묻는다. 확정 뒤 상태(CONFIRMED·SAVED·PUBLISHED, isLocked)의 리뷰는 모두 읽기 전용이고 안내를 보인다.
 *        직접 적는 위치 칸은 없다(T-40an). 예전 리뷰에 위치가 있으면 읽기 글로 보이고 "지우기" 뒤 저장하면 PATCH location: ""로 지운다.
 *        협찬은 "협찬 코드(있으면 붙여 넣기)" 여러 줄 칸 하나다(T-40bo). 협찬 여부·협찬처·협찬 문구는 없고, 코드가 있으면 협찬 리뷰다.
 *        관리자가 사이트 템플릿을 등록했으면 "협찬 없음 / 사이트들 / 직접 붙여 넣기"를 고르고, 사이트면 더 넣을 것이 없다(T-139b, SponsorField).
 *        코드는 글자로만 다루고 그리지 않는다(추적 이미지를 부르지 않게). 저장된 코드는 "코드 있음(링크 host, 이미지 n개)"로 요약하고,
 *        서버 400(errors.sponsorCode 등)은 칸 아래 안내로 보이며 그 칸으로 포커스를 옮긴다.
 *        "리뷰 지우기"(T-40cz): 확정 뒤 읽기 전용이어도 된다. 확인 창(DeleteDialogs)을 거치고, 지우면 목록으로 가서 알림을 보인다.
 *        만드는 중·사진 올리는 중이면 막고 이유를 보인다. 초안 목록 줄마다 DRAFT 버전이면 "이 초안 지우기"(확인 창, 지우면 목록을 다시 읽는다).
 *        맨 위에서 글 종류(맛집 리뷰·vlog)를 고른다(T-128b, lib/vlog.js). 초안이 생긴 뒤에는 글로만 보인다. vlog는 주제 → 간 곳 → 사진 →
 *        그날 있었던 일 → 컨셉 → 메뉴(접어 둠) → 추가 요청 → 협찬 코드(접어 둠) 순서다. 종류를 오가도 적은 것은 남고, 보내는 것은 고른 종류의 칸뿐이다.
 *        장소는 한 목록이고 맛집 리뷰는 첫 번째 곳을 보여 준다. 그 곳을 지우면 다음 곳이 올라오고 그렇다고 알린다. 저장하면 버려지는 곳이 있거나 종류를 바꿔 저장할 수 없으면 장소 칸 아래 한 줄로 알린다(T-128c). 화면의 오류는 그 칸을 바르게 채우면 바로 사라진다.
 *        저장 답이나 다시 읽은 답은 고친 칸을 지우지 않게 맞춘다(T-128g, lib/merge.js). 저장하는 동안 고친 칸이 남으면 한 번 더 저장하라고 알리고 초안은 시작하지 않는다.
 *        "초안 만들기"를 누른 결과를 모르면(끊김, 30초 동안 답 없음, 떠났다 돌아옴) 서버의 상태를 다시 읽어 따르고, 못 읽으면 단추를 "다시 확인"으로 둔다(T-128k, lib/draftStart.js).
 *        저장과 새 리뷰 만들기의 답이 30초를 넘겨도 같다. 저장됐는지 알 때까지 다시 보내지 않아 같은 리뷰가 둘 생기지 않는다(settleWrite).
 *        끝내 모른 채 다시 누르면 같은 요청 키로 보내 이미 만든 리뷰를 받고, 그사이 고친 글은 넘어간 화면이 한 번 저장한다(T-128n, createReviewMaker).
 *        사진을 기다리는 초안도 저장하지 않은 글이 있으면 시작하지 않고 그렇게 알린다(T-128i). 이 안내는 다시 저장을 시작하거나 남은 글을 되돌릴 때까지 보인다.
 *        다른 곳에서도 바뀐 칸과 겹치면 맨 위 카드에 한 줄로 알리고, 그 안내를 아직 보이지 않았으면 저장을 한 번 멈춘다.
 *        초안은 사진에서 바꾼 것의 저장이 모두 끝난 뒤에 시작한다(T-128j, lib/photoSaves.js). 실패했거나 10초가 지나면 시작하지 않고 알린다.
 *        초안 칸은 초안이 있거나 만드는 중이거나 실패했으면 제목 바로 아래, 아니면 맨 아래다(T-40dr). 왼쪽 메뉴(ReviewNav.jsx)로 초안과 칸을 오가고,
 *        저장하지 않은 내용이 있으면 이 리뷰의 초안으로 갈 때 묻는다. 그때 올리는 중인 사진은 초안 화면이 이어서 보낸다(useSendUploads.js).
 *        초안 요청보다 먼저 나간 읽기의 답은 버리고 다시 읽는다(lib/review.js createReviewLoader). 늦게 온 옛 답이 "만드는 중"을 풀지 않게 한다.
 */
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { flushSync } from 'react-dom';
import { ProgressBar, SegmentedControl } from '@myworld/ui-common';
import { DRAFT_STATUS_LABELS, errorText, statusLabel } from '../lib/messages.js';
import {
  LIMITS, PLACES_LOADED_TEXT, SLOW_DRAFT_TEXT, checkTurn, extraRequestLength, createReviewLoader, draftPath, firstErrorField, formFromReview, formWhenSame, isLocked, isTouched, isTypeTaken, lockedNotice, parkedForms, parseRoute, placesNote, resolveConceptId, reviewPath, settleErrors, validateForm,
} from '../lib/review.js';
import { bodyToSend, clashText, loadClash, lostSave, mergeAnswer, seeClash, sentFields, shownClash, takeCreated, unsavedFields } from '../lib/merge.js';
import { DRAFT_HELD_TEXT, photoSaves } from '../lib/photoSaves.js';
import {
  SLOW_TEXT, UNREAD_TEXT, WRITE_WAITING_TEXT, createReviewMaker, draftBlockText, saveBlockText, isSaved, isStartUnsure, refusedStart, sendWrite, settleWrite, startResult, tellWhenSlow, unsureSave, withDeadlines,
} from '../lib/draftStart.js';
import { createPhotoGate, createReadGate, withoutPhotos } from '../lib/readGate.js';
import { draftEntries, fieldEntries, isDraftsFirst, runState } from '../lib/reviewNav.js';
import { summary } from '../lib/uploadQueue.js';
import { keepFocusClear } from '../lib/scrollPadding.js';
import { uploads } from '../lib/uploadStore.js';
import { Link, navigate, setLeaveGuard } from '../router.jsx';
import { DRAFTING_BLOCK_SHORT, draftDeleteState, draftDeletedText, isUploading, reviewDeleteBlock, reviewDeletedNotice } from '../lib/reviewDelete.js';
import { clearFlash, peekFlash, setFlash } from '../lib/flash.js';
import { DraftDeleteDialog, ReviewDeleteDialog } from './DeleteDialogs.jsx';
import { ConceptPicker } from './ConceptPicker.jsx';
import { menusFromReview, sameMenus, settleMenusError } from '../lib/menus.js';
import { clearedPhotoCount, photosAfterMenus } from '../lib/photoMenu.js';
import { MenusEditor } from './MenusEditor.jsx';
import { Notice } from './Notice.jsx';
import { PhotoManager } from './PhotoManager.jsx';
import { PlaceList } from './PlaceList.jsx';
import { PlacePicker } from './PlacePicker.jsx';
import { PointsEditor } from './PointsEditor.jsx';
import { NavSlot, useIsNavNarrow, useReviewNav, useSections } from './ReviewNav.jsx';
import { usageTotalLine } from '../lib/usage.js';
import {
  SPONSOR_CODE_HINT, SPONSOR_CODE_LABEL, SPONSOR_CODE_LIMIT, SPONSOR_NONE, SPONSOR_PASTE, applySponsorChoice, codeLength, showsSponsorChoice, sponsorChoice, sponsorCodeSummaryText, sponsorOptions,
} from '../lib/sponsors.js';
import { useDraftPolling } from './useDraftPolling.js';
import { dropUploadsAsk, useSendUploads, useUnloadWarning } from './useSendUploads.js';
import { useUploads } from './useUploads.js';
import { DAY_WHAT, NEXT_PLACE_TEXT, POST_TYPES, UNPICKED_QUERY_TEXT, afterHeadRemoved, editHead, hasUnpickedQuery, headSlot, isVlog, postTypeLabel, switchPostType } from '../lib/vlog.js';
import { cleanMenus } from '../lib/menus.js';

const NEW_QUEUE = 'new';

function Field({ label, labelHidden = false, hint, error, count, limit, children, id }) {
  return (
    <div className="field">
      <label className={labelHidden ? 'visually-hidden' : 'field-label'} htmlFor={id}>{label}</label>
      {children}
      <div className="field-foot">
        {error ? <span className="field-error" id={`${id}-error`}><span aria-hidden="true">! </span>{error}</span> : <span className="field-hint" id={`${id}-hint`}>{hint}</span>}
        {limit && <span className="field-count" aria-hidden="true">{count}/{limit}</span>}
      </div>
    </div>
  );
}

/* 붙여 넣기 칸(T-40bb, 고를 사이트가 없으면 이 칸만 보인다). 저장된 코드와 같으면 요약을 안내 칸에 함께 보인다 */
function SponsorPasteField({ fid, form, onChange, error, savedCode, label = SPONSOR_CODE_LABEL }) {
  const id = fid('sponsorCode');
  const saved = String(savedCode ?? '').trim();
  const same = saved !== '' && form.sponsorCode.trim() === saved;
  return (
    <div className="field">
      <label className="field-label" htmlFor={id}>{label}</label>
      <textarea id={id} className="input textarea mono sponsor-code-input" rows={4} value={form.sponsorCode} spellCheck={false}
                autoComplete="off" autoCapitalize="off" placeholder={'<a href="https://…"><img src="https://…"></a>'}
                aria-invalid={error ? 'true' : undefined} aria-describedby={`${id}-hint${error ? ` ${id}-error` : ''}`}
                onChange={(e) => onChange(e.target.value)} />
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

/*
 * 협찬 칸(T-40de·T-139b): "협찬 없음 / 사이트들 / 직접 붙여 넣기" 고르기. 사이트를 고르면 칸이 더 나오지 않고 코드가 들어간다는 한 줄만,
 * 직접 붙여 넣기는 여러 줄 칸. 고를 사이트가 없으면 고르기 없이 붙여 넣기 칸만(예전 화면).
 * 리뷰가 쓴 템플릿이 꺼졌으면 그 이름(꺼짐)으로 보인다.
 * 템플릿 HTML은 이 화면에 오지 않고, 코드도 글자로만 다룬다. 내보내는 것은 sponsorTemplateRender.test.js 시험용이다.
 */
export function SponsorField({ fid, form, setForm, errors, review, templates, readOnly }) {
  const options = sponsorOptions(templates.list, review);
  const pasteOnly = !showsSponsorChoice(options);
  const choice = sponsorChoice(form);
  const picked = options.find((o) => o.value === choice);
  const savedCode = review?.sponsorCode ?? '';
  const loadNote = templates.error && !readOnly && (
    <Notice tone="info" action={<button type="button" className="btn btn-secondary btn-small" onClick={templates.reload}>다시 시도</button>}>
      협찬 사이트 목록을 불러오지 못했어요. 코드를 직접 붙여 넣을 수 있어요.
    </Notice>
  );
  if (templates.list === null && !templates.error && !review?.sponsorTemplateId) return <p className="muted small">협찬 칸을 불러오는 중…</p>;
  if (pasteOnly) {
    return (
      <>
        {loadNote}
        <SponsorPasteField fid={fid} form={form} error={errors.sponsorCode} savedCode={savedCode}
                           onChange={(sponsorCode) => setForm((f) => ({ ...f, sponsorMode: sponsorCode.trim() ? SPONSOR_PASTE : f.sponsorMode, sponsorCode }))} />
      </>
    );
  }
  const selectId = fid('sponsorTemplateId');
  return (
    <>
      {loadNote}
      <div className="field">
        <label className="field-label" htmlFor={selectId}>협찬</label>
        <select id={selectId} className="input" value={choice}
                aria-invalid={errors.sponsorTemplateId ? 'true' : undefined}
                aria-describedby={errors.sponsorTemplateId ? `${selectId}-error` : `${selectId}-hint`}
                onChange={(e) => setForm((f) => applySponsorChoice(f, e.target.value))}>
          {options.map((o) => <option key={o.value} value={o.value} disabled={o.off && o.value !== choice}>{o.label}</option>)}
        </select>
        <div className="field-foot">
          {errors.sponsorTemplateId
            ? <span className="field-error" id={`${selectId}-error`}><span aria-hidden="true">! </span>{errors.sponsorTemplateId}</span>
            : <span className="field-hint" id={`${selectId}-hint`}>{picked?.templateId ? '이 사이트의 협찬 코드가 글 맨 위에 들어가요.' : '협찬 리뷰면 사이트를 고르세요. 목록에 없는 사이트는 직접 붙여 넣기.'}</span>}
        </div>
      </div>
      {choice === SPONSOR_PASTE && (
        <SponsorPasteField fid={fid} form={form} error={errors.sponsorCode} savedCode={savedCode} label="협찬 코드 붙여 넣기"
                           onChange={(sponsorCode) => setForm((f) => ({ ...f, sponsorCode }))} />
      )}
    </>
  );
}

/* 다른 곳에서도 바뀐 칸과 겹친다는 안내(T-128g). 알림 칸은 늘 있어야 글이 들어올 때 읽힌다 */
function ClashNotice({ id, text, onLoad }) {
  return (
    <div className="clash-notice">
      <p className="visually-hidden" role="status">{text}</p>
      {text && (
        <Notice tone="info" quiet id={id} action={<button type="button" className="btn btn-secondary btn-small" onClick={onLoad}>저장된 내용 불러오기</button>}>{text}</Notice>
      )}
    </div>
  );
}

function StoreCard({ fid, base, reviews, form, setForm, errors, setErrors, onQuery, moved, setMoved, lostQuery, setLostQuery, loaded, onEdited, say, readOnly, savedLocation, review, templates }) {
  const described = (name) => (errors[name] ? `${fid(name)}-error` : `${fid(name)}-hint`);
  const text = (name, label, hint, extra = {}) => (
    <Field id={fid(name)} label={label} hint={hint} error={errors[name]} count={form[name].length} limit={LIMITS[name]}>
      <input id={fid(name)} className="input" value={form[name]} maxLength={LIMITS[name]}
             aria-invalid={errors[name] ? 'true' : undefined} aria-describedby={described(name)}
             onChange={(e) => setForm((f) => ({ ...f, [name]: e.target.value }))} {...extra} />
    </Field>
  );
  const head = headSlot(form);
  const changeHead = (patch) => { setMoved(false); setLostQuery(false); onEdited(); setForm((f) => editHead(f, patch)); };
  const note = readOnly ? '' : placesNote(review, form);
  /* 다음 곳이 올라오면 함께 읽을 안내를 돌려준다. 올라올 곳이 없으면 null이고 지우기는 PlacePicker가 하던 대로 한다 */
  const removeHead = () => {
    const rest = afterHeadRemoved(form.places);
    setMoved(rest.length > 0);
    onEdited();
    if (!rest.length) return null;
    setForm((f) => ({ ...f, places: afterHeadRemoved(f.places) }));
    return { text: [NEXT_PLACE_TEXT, placesNote(review, { ...form, places: rest })].filter(Boolean).join(' ') };
  };
  return (
    <section className="card" aria-labelledby={fid('store-title')}>
      <h2 className="section-title" id={fid('store-title')} tabIndex={-1}>가게</h2>
      <fieldset className="form-grid" disabled={readOnly}>
        {text('storeName', '가게 이름 (필수)', '', { required: true, autoComplete: 'off', enterKeyHint: 'next' })}
      </fieldset>
      <PlacePicker idBase={base} reviews={reviews} storeName={form.storeName} slot={head} onEdit={changeHead} readOnly={readOnly}
                   onRemove={removeHead} say={say} onQueryChange={onQuery} errors={errors} onErrors={setErrors} />
      {(moved || note || lostQuery || loaded) && (
        <div className="place-notes" id={fid('place-notes')}>
          {lostQuery && <p className="small place-notice">{UNPICKED_QUERY_TEXT}</p>}
          {loaded && <p className="small place-notice">{PLACES_LOADED_TEXT}</p>}
          {moved && <p className="small place-notice">{NEXT_PLACE_TEXT}</p>}
          {note && <p className="small place-notice">{note}</p>}
        </div>
      )}
      <fieldset className="form-grid store-more" disabled={readOnly}>
        {text('category', '카테고리', '블로그 카테고리. 비슷한 과거 글을 고를 때 써요.', { autoComplete: 'off', enterKeyHint: 'next' })}
        <OldLocation fid={fid} saved={savedLocation} value={form.location} readOnly={readOnly}
                     onClear={() => setForm((f) => ({ ...f, location: '' }))} />
        <SponsorField fid={fid} form={form} setForm={setForm} errors={errors} review={review} templates={templates} readOnly={readOnly} />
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
      {!readOnly && <span className="field-hint" id={fid('location-hint')}>이제 위치는 장소 칸에서 골라요. 이 글은 고칠 수 없고 지울 수만 있어요.</span>}
    </div>
  );
}

/* 글 종류. 초안이 있거나 만드는 중이면 바꿀 수 없어(409 REVIEW046) 글로만 보인다 */
function PostType({ value, fixed, onChange }) {
  if (fixed) return <p className="muted small post-type-text">글 종류: {postTypeLabel({ postType: value })}</p>;
  return <SegmentedControl className="post-type" options={POST_TYPES} value={value} onChange={onChange} label="글 종류" stretch />;
}

/* vlog의 주제와 간 곳 */
function TopicCard({ fid, form, setForm, errors, readOnly }) {
  const id = fid('storeName');
  return (
    <section className="card" aria-labelledby={`${id}-title`}>
      <h2 className="section-title" id={`${id}-title`} tabIndex={-1}>주제{readOnly ? '' : ' (필수)'}</h2>
      <Field id={id} label={readOnly ? '주제' : '주제 (필수)'} labelHidden hint="" error={errors.storeName} count={form.storeName.length} limit={LIMITS.storeName}>
        <input id={id} className="input" value={form.storeName} maxLength={LIMITS.storeName} readOnly={readOnly} required autoComplete="off"
               enterKeyHint="next" placeholder="예: 비 오는 날 성수 산책" aria-invalid={errors.storeName ? 'true' : undefined}
               aria-describedby={errors.storeName ? `${id}-error` : `${id}-hint`} onChange={(e) => setForm((f) => ({ ...f, storeName: e.target.value }))} />
      </Field>
    </section>
  );
}

/* 접어 두는 카드(vlog의 메뉴·협찬 코드). 적은 것이 있으면 접은 줄에 보인다 */
function FoldCard({ title, titleId, note, open, onToggle, children }) {
  return (
    <details className="card fold-card" open={open} onToggle={(e) => onToggle(e.currentTarget.open)}>
      <summary><h2 className="section-title" id={titleId} tabIndex={-1}>{title}</h2>{note && <span className="muted small">{note}</span>}</summary>
      {children}
    </details>
  );
}

function DraftSection({ review, vlog, drafts, poll, error, locked, finished, onDelete, deletedText }) {
  const drafting = review.draftingYn === 'Y';
  const doneNow = !drafting && finished && Boolean(review.latestDraftVersion);
  let announce = '';
  if (doneNow) announce = `초안 완료. ${review.latestDraftVersion}번째 초안이 생겼어요.`;
  else if (drafting && poll?.slow) announce = SLOW_DRAFT_TEXT;
  return (
    <section className="card" aria-labelledby="drafts-title">
      <p className="visually-hidden" role="status" aria-live="polite" aria-atomic="true">{announce}</p>
      {drafting && poll?.outcome === 'wait' && <ProgressBar label="초안 만드는 중" />}
      {doneNow && (
        <Notice tone="info" quiet action={<Link to={draftPath(review.reviewId, review.latestDraftVersion)} className="btn btn-secondary">초안 보기</Link>}>
          초안 완료. {review.latestDraftVersion}번째 초안이 생겼어요.
        </Notice>
      )}
      <h2 className="section-title" id="drafts-title" tabIndex={-1}>초안</h2>
      {drafting && (
        <p className="muted" id="drafting-reason">
          {poll?.slow ? SLOW_DRAFT_TEXT : DRAFTING_TEXT}
        </p>
      )}
      {error && <Notice>{errorText(error, 'draft')}</Notice>}
      {deletedText && <Notice tone="info">{deletedText}</Notice>}
      {review.draftError && !drafting && <Notice>초안을 만들지 못했어요: {review.draftError}</Notice>}
      {drafts && drafts.length === 0 && !drafting && (
        <p className="muted keep-words">{locked ? '초안이 없어요.' : `아직 초안이 없어요. ${vlog ? `${DAY_WHAT}과 사진을` : '메뉴·포인트와 사진을'} 넣은 뒤 아래 "초안 만들기"를 눌러 주세요.`}</p>
      )}
      {drafts && drafts.length > 0 && (
        <ul className="draft-list">
          {drafts.map((d) => {
            const cost = usageTotalLine(d.usageTotal);
            const del = draftDeleteState({ reviewStatus: review.status, draftStatus: d.status, drafting });
            const reasonId = `draft-delete-reason-${d.version}`;
            return (
              <li key={d.version} className="draft-row">
                <Link to={draftPath(review.reviewId, d.version)} className="draft-link">
                  <span className="draft-version">{d.version}번째 초안</span>
                  <span className="draft-title">{d.title}</span>
                  <span className={`chip chip-${String(d.status).toLowerCase()}`}>{DRAFT_STATUS_LABELS[d.status] ?? d.status}</span>
                  {cost && <span className="usage-line draft-cost">{cost}</span>}
                </Link>
                {del.show && (
                  <button type="button" className="btn btn-text btn-danger-text draft-delete"
                          aria-label={`${d.version}번째 초안 지우기`} aria-disabled={del.reason ? true : undefined}
                          aria-describedby={del.reason ? reasonId : undefined}
                          onClick={() => { if (!del.reason) onDelete(d); }}>지우기</button>
                )}
                {del.show && del.reason && (
                  <span className="visually-hidden" id={reasonId}>{DRAFTING_BLOCK_SHORT}</span>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

/* 초안을 시작한 뒤 안내(T-40bh). 화면을 막지 않는다 */
const DRAFTING_TEXT = "만드는 중이에요. 다른 일 하셔도 돼요. 끝나면 목록에 '초안 완료'가 떠요. 그동안 사진은 바꿀 수 없어요.";

/* 작가에게 추가 요청(T-40bi). 컨셉과 따로, 이 리뷰에만 부탁할 것 */
function ExtraRequestCard({ fid, form, setForm, error, readOnly }) {
  const id = fid('extraRequest');
  return (
    <section className="card" aria-labelledby={`${id}-title`}>
      <h2 className="section-title" id={`${id}-title`} tabIndex={-1}>작가에게 추가 요청 (선택)</h2>
      <div className="field">
        <label className="visually-hidden" htmlFor={id}>작가에게 추가 요청 (선택)</label>
        <textarea id={id} className="input textarea" rows={3} value={form.extraRequest} readOnly={readOnly}
                  placeholder={isVlog(form) ? '예: 마지막에 다음에 갈 곳을 한 줄 넣어 줘' : '예: 주차 되는지 찾아서 한 줄 넣어 줘'}
                  aria-invalid={error ? 'true' : undefined} aria-describedby={`${id}-hint${error ? ` ${id}-error` : ''}`}
                  onChange={(e) => setForm((f) => ({ ...f, extraRequest: e.target.value }))} />
        <div className="field-foot">
          <span className="field-hint" id={`${id}-hint`}>{isVlog(form) ? '컨셉 말고 더 부탁할 것.' : '컨셉 말고 더 부탁할 것. 주차·웨이팅처럼 찾아봐야 하는 건 웹에서 찾아 넣어요.'}</span>
          <span className="field-count" aria-hidden="true">{extraRequestLength(form.extraRequest)}/{LIMITS.extraRequest}</span>
        </div>
        {error && <span className="field-error" id={`${id}-error`}><span aria-hidden="true">! </span>{error}</span>}
      </div>
    </section>
  );
}

/* 저장이 막힌 까닭이 이미 장소 칸 아래에 보이면 아래 바에서는 되풀이하지 않고 그곳을 가리킨다 */
const SEE_PLACE_NOTE_TEXT = '저장하지 않았어요. 장소 칸의 안내를 확인해 주세요.';
const TYPE_TAKEN_TEXT = '다른 곳에서 초안이 생겨 글 종류를 바꿀 수 없어요. 저장하지 않았어요.';
const CLASH_HELD_TEXT = '다른 곳에서도 이 글이 바뀌어 아직 저장하지 않았어요. 위쪽 안내를 보고 다시 눌러 주세요.';
const placesChangedText = (noted) => `다른 곳에서 저장된 장소가 바뀌어 아직 저장하지 않았어요. ${noted ? '장소 칸의 안내를 보고' : '화면의 장소를 확인하고'} 다시 눌러 주세요.`;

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

/* 고를 수 있는 협찬 사이트 템플릿(T-40de). 못 받으면 붙여 넣기 칸으로 둔다(다시 시도) */
function useSponsorTemplates(reviews) {
  const [state, setState] = useState({ list: null, error: null });
  const load = useCallback(() => {
    setState({ list: null, error: null });
    reviews.sponsorTemplates()
      .then((list) => setState({ list: Array.isArray(list) ? list : [], error: null }))
      .catch((error) => setState({ list: null, error }));
  }, [reviews]);
  useEffect(() => { load(); }, [load]);
  return { ...state, reload: load };
}

const SAVE_MESSAGES = {
  saved: '저장했어요.',
  same: '바뀐 것이 없어요.',
  left: '저장했어요. 저장하는 동안 고친 내용은 한 번 더 저장해 주세요.',
};
/* "초안 만들기"를 눌렀는데 남은 글 때문에 시작하지 않았다(T-128i) */
const draftHeldText = (when) => `${when} 고친 내용이 있어 초안은 아직 만들지 않았어요. "초안 만들기"를 한 번 더 눌러 주세요.`;
const HELD_WHILE_SAVING = draftHeldText('저장하는 동안');
const HELD_WHILE_UPLOADING = draftHeldText('사진을 올리는 동안');
/* 위 안내가 저장 오류에 가려 보이지 않았으면 다음 저장 안내에 붙인다 */
const DRAFT_NOT_MADE = '초안은 아직 만들지 않았어요.';
/* 사진을 기다리는 초안. 그사이 고친 글이 있으면 저장해야 시작한다 */
const DRAFT_WAITS = '사진을 다 올리면 초안을 만들어요.';
const DRAFT_WAITS_SAVE = '고친 내용을 저장하면 사진을 다 올린 뒤 초안을 만들어요.';
/* "초안 만들기"를 누르고 떠난 사이 저장에 실패했다. 돌아온 화면이 알린다 */
const LEFT_UNSAVED = '고친 내용을 저장하지 못해 초안을 만들지 않았어요. 내용을 확인하고 다시 눌러 주세요.';
const NO_PHOTO_TEXT = errorText({ code: 'REVIEW021' }, 'draft');
const MENUS_CLEARED_TEXT = '목록에서 빠진 메뉴를 고른 사진은 "AI가 판단"으로 돌아갔어요.';

/* 메뉴의 칸(lib/reviewNav.js의 key)마다 제목 요소의 id. fid를 붙이지 않는 것은 화면에 하나뿐인 id다 */
const SECTION_TITLES = {
  store: 'store-title', topic: 'storeName-title', places: 'places-label', menus: 'menus-label', points: 'points-label', concept: 'conceptId-label', extra: 'extraRequest-title', sponsor: 'sponsor-label',
};
const PAGE_TITLES = { drafts: 'drafts-title', photos: 'photos-title' };

export function ReviewPage({ reviews: api, accessToken, reviewId, location }) {
  const reviews = useMemo(() => withDeadlines(api), [api]);
  const isNew = !reviewId;
  const queueId = reviewId ?? NEW_QUEUE;
  const [review, setReviewState] = useState(null);
  /* 사진 목록이 없는 답이면 있던 사진을 남긴다. 저장·초안 답의 사진 목록은 그사이 바꾼 사진보다 옛것일 수 있어 받기 전에 뺀다(withoutPhotos). 함수를 주면 지금 값에서 바뀐 칸만 만들어 넘긴다(늦게 온 응답이 옛 값을 덮지 않게) */
  const setReview = useCallback((change) => setReviewState((r) => {
    const next = typeof change === 'function' ? change(r) : change;
    return next ? { ...r, ...next, photos: next.photos ?? r?.photos } : next;
  }), []);
  const [drafts, setDrafts] = useState(null);
  const [parked] = useState(() => parkedForms.get(reviewId) ?? null); /* 방금 만든 새 글이면 만든 화면이 넘긴 것 */
  const [form, setForm] = useState(() => parked?.form ?? { ...formFromReview(null) });
  useEffect(() => { parkedForms.delete(reviewId); }, [reviewId]);
  const [resave, setResave] = useState(parked?.resave ?? null); /* 만든 리뷰가 보낸 글과 달라 먼저 저장한다: 'save' | 'draft'(저장한 뒤 초안까지) */
  const vlog = isVlog(form);
  const [placesLoaded, setPlacesLoaded] = useState(false); /* 다른 곳에서 바뀐 장소를 불러왔다는 안내. 장소를 고치면 거둔다 */
  const placesEdited = useCallback(() => setPlacesLoaded(false), []);
  const [clash, setClash] = useState([]); /* 다른 곳에서도 바뀐 칸 [{ field, seen }](lib/merge.js) */
  const [lostSaves, setLostSaves] = useState([]); /* 답을 받지 못한 저장에서 보낸 것(lib/merge.js lostSave) */
  const [folds, setFolds] = useState({ menus: false, sponsor: false }); /* vlog에서 편 카드 */
  const [errors, setErrors] = useState({});
  const [loadError, setLoadError] = useState(null);
  const [saveError, setSaveError] = useState(null);
  const [draftError, setDraftError] = useState(null);
  /* 앞서 이 글을 열었던 화면이 남기고 간 사진 저장과 초안 시작(lib/photoSaves.js) */
  const [leftover] = useState(() => (isNew ? {} : photoSaves.leftover(reviewId)));
  const [busy, setBusy] = useState(leftover.starting ? 'draft' : null); /* null | 'save' | 'draft'('초안 만들기'를 눌러 저장하고 기다리고 요청하고 결과를 확인하는 동안) | 'check'('다시 확인'을 눌러 읽는 동안) */
  const [unread, setUnread] = useState(null); /* 초안을 시작했는지 끝내 읽지 못했다 { error, was }(startResult의 것). 서버의 리뷰를 받으면 거둔다 */
  const [late, setLate] = useState(null); /* 저장이나 새 리뷰 만들기의 답이 늦다: 'check' | 'waiting' | 'unread'(lib/draftStart.js settleWrite). busy는 그대로 남는다 */
  const asking = late ? late === 'check' : busy === 'draft' || busy === 'check';
  const [slowAsk, setSlowAsk] = useState(false);
  useEffect(() => tellWhenSlow(asking, setSlowAsk), [asking]);
  const [message, setMessage] = useState('');
  const [leftText, setLeftText] = useState(parked?.message ?? ''); /* 저장되지 않은 글이 남았다는 안내. 진행 안내(message)보다 먼저 보인다 */
  const hiddenHold = useRef(false); /* 초안을 거뒀는데 오류에 가려 그 안내가 보이지 않았다 */
  const [deletingReview, setDeletingReview] = useState(false);
  const [deletingDraft, setDeletingDraft] = useState(null); /* 지울지 묻는 초안 버전 */
  const [draftDeleted, setDraftDeleted] = useState(() => peekFlash()?.text ?? ''); /* 초안 화면에서 마지막 버전을 지우고 넘어왔으면 그 알림 */
  const concepts = useConcepts(reviews);
  const sponsorTemplates = useSponsorTemplates(reviews);
  const upload = useUploads(queueId);
  const sum = summary(upload.queue);
  /* 바르게 채운 칸의 오류는 바로 지운다. 새 오류는 저장할 때만 띄운다 */
  const lastForm = useRef(form);
  useEffect(() => {
    const prev = lastForm.current;
    lastForm.current = form;
    if (prev !== form) setErrors((e) => settleErrors(e, prev, form, { concepts: concepts.list ?? [] }));
  }, [form, concepts.list]);
  const formRef = useRef(null);
  /*
   * 새로 받은 리뷰를 받는 하나뿐인 길(저장 답, 다시 읽은 답). 고친 칸은 두고 나머지는 새 값으로 바꾼다(mergeAnswer).
   * 그냥 setReview로 받으면 견줄 값만 새것이 되어, 고치지 않은 칸을 고친 것으로 보고 다음 저장이 다른 곳의 값을 되돌린다.
   * sent는 저장 답일 때 보낸 것, lost는 그 저장에서 검색어만 적은 칸이 빠졌는지, seen은 겹친 안내를 바로 보여 준다는 뜻이다
   */
  const live = useRef({});
  live.current = { review: review ?? parked?.review ?? null, form, clash, lost: lostSaves, placesLoaded, concepts: concepts.list, unread };
  const lateSave = useRef(null); /* 답이 늦어 저장됐는지 아직 모르는 저장(unsureSave). 결과를 알 때까지 lost에 남긴다 */
  /* 초안을 시작했는지 모르던 것을 서버의 리뷰(now)로 알았다 */
  const tellStart = useCallback(({ was, error }, now) => {
    const result = startResult({ was, now, error });
    if (result === 'drafting') setMessage(DRAFTING_TEXT);
    if (result === 'done') setFinished(true);
    if (result === 'refused') setDraftError(refusedStart(error));
  }, []);
  const takeReview = useCallback((now, { sent = null, lost = false, seen = false } = {}) => {
    const before = live.current;
    const options = { sent, seen, concepts: before.concepts };
    const got = mergeAnswer(before, now, options);
    const newClash = got.clash.some((it) => it.field === 'places' && !before.clash.some((old) => old.field === 'places'));
    const loaded = got.placesLoaded || (before.placesLoaded && !sent && !newClash);
    const note = placesNote(now, got.form);
    const lostNext = !sent && lateSave.current ? [lateSave.current] : [];
    live.current = { ...before, review: { ...now, photos: now.photos ?? before.review?.photos }, form: got.form, clash: got.clash, lost: lostNext, placesLoaded: loaded, unread: null };
    setReview(now);
    setLostSaves(lostNext);
    if (before.unread) {
      setUnread(null);
      tellStart(before.unread, now);
      if (!now.photos) rereadRef.current();
    }
    setForm((cur) => (cur === before.form ? got.form : mergeAnswer({ ...before, form: cur }, now, options).form));
    setClash(got.clash);
    setPlacesLoaded(loaded);
    if (got.turned) setErrors({});
    /* 저장하는 동안 장소를 고쳤으면 장소 칸의 안내는 그 뒤의 것이다 */
    const settled = (sent && !got.placesEdited) || got.turned;
    const lostNow = settled && (sent ? lost : hasUnpickedQuery(before.form.places)) && !hasUnpickedQuery(got.form.places);
    if (settled) {
      setMovedUp(false);
      setLostQuery(lostNow);
    }
    if (settled || got.placesLoaded || (!sent && note !== placesNote(before.review, before.form))) {
      const text = [lostNow && UNPICKED_QUERY_TEXT, loaded && PLACES_LOADED_TEXT, note].filter(Boolean).join(' ');
      setSay(text ? { text } : null);
    }
    return { review: now, noted: Boolean(loaded || note), clashed: shownClash(got.clash, now, got.form, before.concepts).length > 0 };
  }, [setReview, tellStart]);
  /* 저장과 엇갈린 읽기의 답은 버리고, 필요했으면 저장이 끝난 뒤 다시 읽는다 */
  const rereadRef = useRef(() => {});
  const [gate] = useState(() => createReadGate(() => rereadRef.current()));
  /* 사진, 캡션, 사진 메뉴는 그것을 바꾼 요청의 답(changePhotos)과 다시 읽은 값으로만 바뀐다. 바꾸는 사이에 읽은 목록은 버리고 다시 읽는다 */
  const [photoGate] = useState(() => createPhotoGate(() => rereadRef.current()));
  const changePhotos = useCallback((change) => { photoGate.changed(); setReview(change); }, [photoGate, setReview]);
  const polled = useMemo(() => ({ get: (id) => photoGate.read(() => gate.read(() => reviews.get(id), { needed: false })) }), [gate, photoGate, reviews]);
  const draftDeleting = useMemo(() => ({ ...reviews, deleteDraft: (...args) => gate.read(() => reviews.deleteDraft(...args)) }), [gate, reviews]);
  /* 키보드 포커스가 위 머리와 아래 고정 바에 가려지지 않게 한다(읽기 전용 화면에는 바가 없다) */
  const [actionBar, setActionBar] = useState(null);
  const narrow = useIsNavNarrow();
  const shown = isNew || Boolean(review);
  useEffect(() => keepFocusClear(actionBar), [actionBar, narrow, shown]);
  const base = useId();
  const fid = (name) => `${base}-${name}`;
  /* 끝나도 화면을 옮기지 않는다. 초안 칸에 "초안 보기"를 보인다 */
  const [finished, setFinished] = useState(false);
  const { poll, restart } = useDraftPolling(polled, review, takeReview, () => { setMessage(''); setFinished(true); });

  /* 5분을 넘겼거나 끝났으면 아래 바에 남은 "만드는 중" 안내는 맞지 않는다. 초안 칸의 안내만 둔다 */
  const stale = Boolean(poll && (poll.slow || poll.outcome !== 'wait'));
  useEffect(() => { if (stale) setMessage((text) => (text === DRAFTING_TEXT ? '' : text)); }, [stale]);

  const loader = useMemo(
    () => createReviewLoader({
      reviews, reviewId, setReview, takeReview, setDrafts, setForm,
      isOpen: () => Boolean(live.current.review),
      read: (get) => photoGate.read(() => gate.read(get)),
      turn: gate.save,
      takeMissed: gate.takeMissed,
    }),
    [reviews, reviewId, setReview, takeReview, gate, photoGate],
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
  rereadRef.current = reloadReview;
  const reloadPhotos = useCallback(() => { photoGate.changed(); return reloadReview(); }, [photoGate, reloadReview]);

  useEffect(() => { load(); }, [load]);

  /* 떠났다가 돌아왔으면 앞 화면의 저장이 끝난 뒤 다시 읽는다. 먼저 읽은 목록은 저장 전의 것일 수 있다 */
  const opened = Boolean(review);
  useEffect(() => {
    if (!opened) return undefined;
    let here = true;
    leftover.saving?.then(() => { if (here) reloadPhotos(); });
    if (leftover.starting) {
      loader.afterStart(leftover.starting).then(async (outcome) => {
        if (!here) return;
        const held = typeof outcome === 'string' ? { local: true, message: outcome } : null;
        const error = outcome?.error ?? null;
        if (!held && (!error || isStartUnsure(error))) {
          confirmStart({ error, isHere: () => here });
          return;
        }
        setDraftError(held ?? error);
        /* 다시 읽은 답이 온 뒤에 단추를 푼다. 먼저 풀면 그 사이 "초안 만들기"가 잠깐 눌린다 */
        await reloadPhotos();
        if (here) setBusy(null);
      });
    }
    return () => { here = false; };
  }, [opened, leftover, loader, reloadPhotos]);

  const readOnly = isLocked(review?.status);
  const drafting = review?.draftingYn === 'Y';
  const clashed = readOnly || !review ? [] : shownClash(clash, review, form, concepts.list);
  const unsaved = !readOnly && Boolean(review) && unsavedFields(review, form, concepts.list, lostSaves).length > 0;
  /* 남은 글을 저장했거나 되돌렸으면 안내를 거둔다. 그 뒤에 또 고쳐도 다시 보이지 않는다 */
  useEffect(() => { if (review && !unsaved) setLeftText(''); }, [review, unsaved]);

  /* 초안이 있으면 글 종류가 굳는다. 다른 곳에서 초안이 생겼으면(409) 고르던 종류를 서버 것으로 되돌린다 */
  const typeFixed = !isNew && Boolean(readOnly || drafting || review?.latestDraftVersion || drafts?.length);
  const [movedUp, setMovedUp] = useState(false); /* 맛집 리뷰에서 지운 자리에 다음 곳이 올라왔다는 안내 */
  const [lostQuery, setLostQuery] = useState(() => Boolean(parked?.lostQuery)); /* 종류를 바꾸거나 vlog를 저장하며 검색어만 적은 칸이 빠졌다는 안내 */
  const [say, setSay] = useState(() => (lostQuery ? { text: UNPICKED_QUERY_TEXT } : null)); /* 장소 묶음의 알림 칸이 한 번 읽을 { text } */
  const setHeadQuery = useCallback((query) => setForm((f) => editHead(f, { query })), []);
  const turnTo = (postType) => {
    const next = switchPostType(form, postType);
    const lost = hasUnpickedQuery(form.places);
    const text = [lost && UNPICKED_QUERY_TEXT, placesLoaded && PLACES_LOADED_TEXT, placesNote(review, next)].filter(Boolean).join(' ');
    setForm(next);
    setErrors({});
    setMovedUp(false);
    setLostQuery(lost);
    setSay(text ? { text } : null);
  };
  useEffect(() => {
    if (typeFixed && isVlog(form) !== isVlog(review)) turnTo(formFromReview(review).postType);
  }, [typeFixed, form.postType, review?.postType]);

  /* 고친·보관된 컨셉 버전이면 같은 이름의 지금 컨셉으로 */
  useEffect(() => {
    if (!concepts.list || !review) return;
    const resolved = resolveConceptId(review.conceptId, review.conceptName, concepts.list);
    if (resolved !== (review.conceptId ?? '')) setForm((f) => (f.conceptId === (review.conceptId ?? '') ? { ...f, conceptId: resolved } : f));
  }, [concepts.list, review?.conceptId]);

  /* 만든 리뷰의 사진 줄을 한 장씩 보낸다. 먼저 저장할 글이 있으면 그 뒤에. 화면을 떠나면 다음 장부터 멈춘다 */
  const sending = !isNew && Boolean(review?.reviewId) && !readOnly && !resave;
  useSendUploads(reviewId, {
    on: sending, reviews,
    onUploaded: (photos) => (Array.isArray(photos) ? changePhotos({ photos }) : reloadPhotos()),
  });
  useEffect(() => { if (review?.photos) uploads.showed(reviewId, review.photos); }, [reviewId, review?.photos]);
  /* 이 화면이 리뷰를 읽는 사이에 올라간 사진은 읽은 목록에 없고, 알려 줄 화면도 없었다. 다시 읽는다 */
  useEffect(() => { if (sending && uploads.justLanded(reviewId)) reloadPhotos(); }, [sending, reviewId, reloadPhotos]);

  /* 생성이 끝나 버전이 늘면 목록을 다시 받는다 */
  const latest = review?.latestDraftVersion ?? 0;
  useEffect(() => {
    if (isNew || !review) return;
    if ((drafts?.[0]?.version ?? 0) < latest) reviews.drafts(reviewId).then((d) => setDrafts(d ?? [])).catch(() => {});
  }, [latest]);

  /* 떠나기 확인: 저장하지 않은 고침, 사진을 올리는 중, 새 리뷰에 적거나 고른 것. 이 리뷰의 초안으로 갈 때는 올리기가 이어지므로 고침만 본다 */
  const dirtyNew = isNew && (isTouched(form) || upload.queue.length > 0);
  const guardRef = useRef({});
  guardRef.current = { dirtyNew, late, unsaved };
  useEffect(() => setLeaveGuard((to) => {
    const { dirtyNew: dirty, late: unsure, unsaved: left } = guardRef.current;
    if (!isNew) {
      return [
        left ? { text: '저장하지 않은 내용이 있어요. 떠나면 사라져요. 떠날까요?', why: '고친 내용이 사라져요.' } : null,
        parseRoute(to).id === reviewId ? null : dropUploadsAsk(reviewId),
      ];
    }
    if (!dirty) return null;
    return {
      text: unsure ? '새 리뷰가 저장됐는지 아직 몰라요. 떠나면 고른 사진은 올리지 않아요. 떠날까요?' : '저장하지 않은 새 리뷰가 있어요. 떠날까요?',
      leave: () => {
        uploads.dropWaiting(NEW_QUEUE);
        uploads.setAutoDraft(NEW_QUEUE, false);
      },
    };
  }), [isNew, reviewId]);
  useUnloadWarning((sum.active && !isNew) || dirtyNew || unsaved);

  /* 메뉴에 보일 초안과 칸 */
  const hasSponsor = sponsorChoice(form) !== SPONSOR_NONE;
  const fields = fieldEntries(form, {
    photos: { count: (review?.photos?.length ?? 0) + (isNew ? sum.total : 0), active: sum.active && !isNew, failed: sum.failed },
    errors, concepts: concepts.list, readOnly, hasSponsor,
  });
  useReviewNav(shown ? { drafts: isNew ? null : draftEntries(drafts), run: runState(review), fields } : null);
  useSections({
    location, ready: shown, settled: Boolean((concepts.list || concepts.error) && (sponsorTemplates.list || sponsorTemplates.error)),
    keys: [...(isNew ? [] : ['drafts']), ...fields.map((f) => f.key)],
    titleOf: (key) => document.getElementById(PAGE_TITLES[key] ?? fid(SECTION_TITLES[key])),
    onOpen: (key) => { if (vlog && (key === 'menus' || key === 'sponsor')) setFolds((o) => ({ ...o, [key]: true })); },
  });

  /* 화면을 떠났으면 초안의 결과를 더 알아보지 않는다. 돌아온 화면이 스스로 읽는다 */
  const mounted = useRef(false);
  const nudge = useRef(() => {}); /* 답이 늦은 저장을 다시 확인하게 한다 */
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      nudge.current();
    };
  }, []);

  /* 저장이나 새 리뷰 만들기의 답이 늦다. 저장된 리뷰를 알 때까지 기다린다. 요청은 다시 보내지 않는다 */
  const settle = (write, look) => settleWrite(write, {
    look, show: setLate, isHere: () => mounted.current, nudged: () => new Promise((resolve) => { nudge.current = resolve; }),
  }).finally(() => setLate(null));

  /* 새 리뷰를 만들기 전에 있던 리뷰의 id. 만들기의 답이 늦을 때 목록에서 새것을 가려낸다 */
  const known = useRef(null);
  useEffect(() => {
    if (isNew) reviews.list().then((list) => { known.current = new Set((list ?? []).map((r) => r.reviewId)); }).catch(() => {});
  }, [isNew, reviews]);
  const [maker] = useState(() => (isNew ? createReviewMaker() : null)); /* 이 화면의 요청 키를 든다. 화면을 새로 열면 새 키다 */

  /* 바뀐 칸을 저장한다. 답이 30초를 넘으면 그 뒤의 읽기는 버리지 않고, 결과를 알았을 때 그전에 나간 읽기만 버린다 */
  const updateOnce = async (body) => {
    const write = sendWrite((signal) => reviews.update(reviewId, body, { signal }));
    try {
      return await gate.save(() => write.first);
    } catch (err) {
      if (!err.noAnswer) throw err;
    }
    const waited = unsureSave(form, body);
    lateSave.current = waited;
    setLostSaves((list) => [...list, waited]);
    if (gate.takeMissed()) reloadReview();
    try {
      const next = await settle(write, async () => {
        const now = await photoGate.read(() => reviews.get(reviewId));
        return { now, found: isSaved({ before: review, now, form, body }) ? now : null };
      });
      await gate.save(async () => {});
      return next;
    } catch (err) {
      lateSave.current = null;
      setLostSaves((list) => list.filter((it) => it !== waited));
      if (err.unsaved) takeReview(err.unsaved.now);
      throw err;
    } finally {
      lateSave.current = null;
    }
  };

  /*
   * 초안을 시작했는지 모를 때 서버의 상태를 읽어 그대로 그린다(T-128k). 초안을 다시 요청하지는 않는다.
   * 끝내 못 읽으면 단추를 풀지 않고 "다시 확인"으로 둔다. waits는 실패했을 때 다시 읽기까지의 시간들
   */
  const confirmStart = async ({ error = null, was = live.current.review, waits, isHere = () => mounted.current }) => {
    restart();
    setFinished(false);
    photoGate.changed();
    const now = await loader.readState({ waits, isHere });
    if (!isHere()) return;
    setBusy(null);
    /* 못 읽었어도 이미 만드는 중으로 알고 있으면 useDraftPolling이 이어서 읽는다 */
    const known = now ?? (live.current.review.draftingYn === 'Y' ? live.current.review : null);
    if (known) {
      tellStart({ was, error }, known);
      return;
    }
    setMessage('');
    setUnread({ error, was });
  };
  const checkAgain = () => {
    setBusy('check');
    setUnread(null);
    confirmStart({ ...unread, waits: [] });
  };

  /* 초안을 시작하는 일(run)을 하고, 요청이 실패했으면 그 뒤를 맡는다. 돌아온 화면은 run의 결과를 photoSaves에서 받는다 */
  const begin = async (run) => {
    const outcome = await photoSaves.start(reviewId, run);
    if (!outcome?.error || !mounted.current) return;
    if (isStartUnsure(outcome.error)) {
      await confirmStart({ error: outcome.error });
      return;
    }
    setDraftError(outcome.error);
    setBusy(null);
  };

  const startDraft = useCallback(async () => {
    setDraftError(null);
    setBusy('draft');
    try {
      await loader.startDraft({ before: () => { restart(); setFinished(false); } });
      setMessage(DRAFTING_TEXT);
      setBusy(null);
      return null;
    } catch (error) {
      return { error };
    }
  }, [loader]);

  /* "바꿀 수 없어요"는 맛집 리뷰로 골라져 있을 때만 맞는 말이다 */
  const barError = vlog && saveError?.code === 'REVIEW047' ? null : saveError;

  /* 예약한 초안을 거두고 남은 글이 있다고 알린다 */
  const holdDraft = (text) => {
    uploads.setAutoDraft(queueId, false);
    setMessage('');
    setLeftText(text);
  };

  /* 초안을 시작하지 않고 까닭을 알린다. 그 글을 돌려준다 */
  const refuseDraft = (text) => {
    setMessage('');
    setDraftError({ local: true, message: text });
    setBusy(null);
    return text;
  };
  const waitForUploads = () => {
    uploads.setAutoDraft(reviewId, true);
    setMessage(DRAFT_WAITS);
    setBusy(null);
    return null;
  };

  /*
   * 사진에서 바꾼 것이 모두 저장된 뒤 초안을 시작한다. from은 기다리기 시작한 때. 기다리는 동안 바뀔 수 있는 것은 그 뒤에 본다.
   * 화면에 사진이 0장이면 요청하지 않는다(T-128n). 방금 올린 사진이 있으면 화면의 목록이 아직 올리기 전의 것일 수 있어 서버가 판단한다(없으면 400 REVIEW021, T-128l)
   */
  const startWhenSaved = async (from) => {
    const held = DRAFT_HELD_TEXT[await photoSaves.settled(reviewId, from)];
    if (held) return refuseDraft(held);
    const { review: saved, form: shown, concepts: list, lost } = live.current;
    if (unsavedFields(saved, shown, list, lost).length > 0) {
      holdDraft(HELD_WHILE_SAVING);
      setBusy(null);
      return HELD_WHILE_SAVING;
    }
    const photos = uploads.summary(queueId);
    if (photos.active) return waitForUploads();
    if (photos.failed > 0) return refuseDraft(`올리지 못한 사진이 ${photos.failed}장 있어요. 다시 시도하거나 뺀 뒤 초안을 만들어 주세요.`);
    if (!saved.photos?.length && !uploads.justLanded(reviewId)) return refuseDraft(NO_PHOTO_TEXT);
    return startDraft();
  };

  /*
   * 사진이 다 올라가면 초안을 만든다(새 리뷰에서 넘어왔거나, 올리는 중에 "초안 만들기"를 눌렀을 때). 저장하는 중이면 그 답을 기다린다.
   * 저장하지 않은 글이 있으면 쓰다 만 글일 수 있어 대신 저장하지 않고 거둔다
   */
  useEffect(() => {
    if (isNew || !review || !upload.autoDraft || upload.deciding || sum.active || busy || unread) return;
    uploads.setAutoDraft(reviewId, false);
    if (sum.failed > 0) {
      setMessage('');
      setDraftError({ local: true, message: `올리지 못한 사진이 ${sum.failed}장 있어 초안을 만들지 않았어요. 다시 시도하거나 뺀 뒤 "초안 만들기"를 눌러 주세요.` });
      return;
    }
    if (unsaved) {
      hiddenHold.current = Boolean(barError || draftError);
      holdDraft(HELD_WHILE_UPLOADING);
      return;
    }
    setBusy('draft');
    begin(() => startWhenSaved(Date.now()));
  }, [isNew, review?.reviewId, upload.autoDraft, upload.deciding, sum.active, sum.failed, busy, unread]);

  /* 오류 중 화면에서 가장 위 칸으로 포커스. 그런 칸이 없으면 fallback이면 첫 입력 칸으로. 옮겼으면 true */
  const focusError = (found, { fallback = true } = {}) => {
    const first = firstErrorField(found, form.postType);
    if (!first) return false;
    /* 접어 둔 카드의 칸이면 먼저 편다 */
    if (vlog && /^menu/.test(first)) flushSync(() => setFolds((o) => ({ ...o, menus: true })));
    if (vlog && /^sponsor/.test(first)) flushSync(() => setFolds((o) => ({ ...o, sponsor: true })));
    const id = first === 'points' ? fid('points-0') : first === 'menus' ? fid('menus-0') : fid(first);
    const el = document.getElementById(id) ?? (fallback ? formRef.current?.querySelector('input:not([disabled])') : null);
    el?.focus();
    el?.scrollIntoView?.({ block: 'center' });
    return true;
  };

  /* 검사. 문제가 있으면 첫 칸으로 포커스를 옮기고 false */
  const check = () => {
    const found = validateForm(form, { concepts: concepts.list ?? [] });
    setErrors(found);
    return !focusError(found);
  };

  /* 서버 400의 칸 오류(협찬 코드 등)를 칸 아래에 보이고 그 칸으로 포커스 */
  const showServerErrors = (err) => {
    if (!err?.fields) return;
    setErrors(err.fields);
    focusError(err.fields, { fallback: false });
  };

  const showNotes = (name) => document.getElementById(fid(name))?.scrollIntoView({ block: 'center' });

  /* 저장하기 전이나 거절된 뒤에 리뷰를 다시 읽고 바뀐 안내를 보이게 한다. 고친 칸은 그대로 둔다. takeReview가 돌려준 것을 돌려준다 */
  const rereadNow = async () => {
    const fresh = await photoGate.read(() => reviews.get(reviewId));
    let now;
    flushSync(() => { now = takeReview(fresh, { seen: true }); });
    showNotes(now.clashed ? 'clash' : 'place-notes');
    return now;
  };

  /* 겹친 안내의 단추: 겹친 칸만 저장된 것으로 바꾼다. 단추가 사라지므로 포커스는 바꾼 첫 칸의 카드 제목으로 */
  const loadSaved = () => {
    const got = loadClash({ review, form, clash }, concepts.list);
    const places = got.fields.includes('places');
    flushSync(() => {
      setForm(got.form);
      setClash(got.clash);
      setSaveError((e) => (e?.held ? null : e));
      if (!places) return;
      setMovedUp(false);
      setLostQuery(false);
      setPlacesLoaded(true);
      setSay({ text: [PLACES_LOADED_TEXT, placesNote(review, got.form)].filter(Boolean).join(' ') });
    });
    const titles = {
      points: 'points-label', menus: 'menus-label', conceptId: 'conceptId-label', extraRequest: 'extraRequest-title',
      ...(vlog ? { storeName: 'storeName-title', places: 'places-label', sponsor: 'sponsor-label' } : {}),
    };
    document.getElementById(fid(titles[got.fields[0]] ?? 'store-title'))?.focus();
  };

  /* 저장한 뒤의 안내. 남은 글이 있으면 사진을 기다리던 초안도 거둔다 */
  const tellSaved = ({ text, left }) => {
    if (left) {
      holdDraft(text);
      return;
    }
    setMessage(text);
  };

  /*
   * 저장: 새 리뷰는 만들고 고른 사진 줄을 그 리뷰로 넘긴다. 있는 리뷰는 바뀐 칸만 PATCH.
   * 저장했으면 { text(안내), left(저장하는 동안 고쳐 아직 저장되지 않은 칸이 있는가) }, 이번에는 저장하지 않았으면 null
   */
  const persist = async ({ thenDraft }) => {
    setSaveError(null);
    setDraftError(null);
    /* 앞 안내를 비워야 같은 글이 다시 나와도 화면 낭독기가 읽는다 */
    setMessage('');
    setLeftText('');
    if (!check()) return null;
    /* vlog는 저장하면 검색어만 적은 칸이 빠진다. 맛집 리뷰의 칸은 남는다 */
    const dropped = vlog && hasUnpickedQuery(form.places);
    if (isNew) {
      if (thenDraft && sum.waiting === 0) {
        setDraftError({ local: true, message: '사진을 한 장 이상 골라 주세요. 초안은 사진을 보며 써요.' });
        return null;
      }
      const { created, resent } = await maker.make(form, { create: reviews.create, list: reviews.list, known: known.current, settle });
      /* 답을 기다리는 사이 떠났으면 끌고 오지 않는다. 만든 리뷰는 목록에 있다 */
      if (!mounted.current) return null;
      const { form: now, concepts: list } = live.current;
      const got = takeCreated(created, { sent: form, form: now, resent, concepts: list });
      parkedForms.set(created.reviewId, {
        review: created, form: got.form, lostQuery: dropped && !hasUnpickedQuery(got.form.places),
        message: !got.left ? '' : thenDraft ? HELD_WHILE_SAVING : SAVE_MESSAGES.left,
        resave: !got.resave ? null : thenDraft ? 'draft' : 'save',
      });
      uploads.move(NEW_QUEUE, created.reviewId);
      if (thenDraft && !got.left && !got.resave) uploads.setAutoDraft(created.reviewId, true);
      navigate(reviewPath(created.reviewId), { replace: true, force: true });
      return null;
    }
    /* 사진이나 초안 때문에 다시 읽다가 겹쳤으면 안내를 아직 못 봤을 수 있다. 보여 준 뒤 다시 누를 때 저장한다 */
    if (clashed.some((it) => !it.seen)) {
      setClash(seeClash(clash, review, form, concepts.list));
      setSaveError({ local: true, held: true, message: CLASH_HELD_TEXT });
      showNotes('clash');
      return null;
    }
    /* "바꿀 수 없어요"가 보이면 보내지 않고 다른 탭에서 줄였는지 먼저 본다. 줄었어도 사라질 곳을 알린 뒤 다시 누를 때 저장한다 */
    let now = null;
    const turn = await checkTurn(review, form, async () => { now = await rereadNow(); return now.review; });
    if (turn === 'refused') setSaveError({ code: 'REVIEW047' });
    if (turn === 'fixed') setSaveError({ local: true, message: TYPE_TAKEN_TEXT });
    if (turn === 'changed') setSaveError({ local: true, held: now.clashed, message: now.clashed ? CLASH_HELD_TEXT : placesChangedText(now.noted) });
    if (turn !== 'send') return null;
    const body = bodyToSend(review, form, lostSaves);
    if (!body) {
      setMovedUp(false);
      setLostQuery(dropped);
      setPlacesLoaded(false);
      setSay(dropped ? { text: UNPICKED_QUERY_TEXT } : null);
      setForm(formWhenSame);
      return { text: SAVE_MESSAGES.same, left: false };
    }
    let next;
    try {
      next = await updateOnce(body);
    } catch (err) {
      if (!err.unsaved) setLostSaves((list) => [...list, lostSave(form, body, err)]);
      if (gate.takeMissed()) reloadReview();
      throw err;
    }
    /* 저장 답의 사진 목록은 저장할 때의 것이라 쓰지 않는다. 저장하는 동안 바꾼 사진이 옛것으로 돌아간다 */
    takeReview(withoutPhotos(next), { sent: { form, fields: sentFields(body) }, lost: dropped });
    /*
     * 저장이 사진 값을 바꾸는 때는 둘이고, 그때는 다시 읽는다. 메뉴에서 이름이 빠지면 그 이름을 고른 사진의 지정과 분석한 메뉴가 풀리고(먼저 화면에서 맞춘다),
     * 글 종류를 바꾸면 사진 분석이 지워진다
     */
    const before = live.current.review.photos ?? [];
    const cleared = Boolean(body.menus) && clearedPhotoCount(before, photosAfterMenus(before, next.menus)) > 0;
    if (body.menus) setReview((r) => ({ photos: photosAfterMenus(r?.photos ?? [], next.menus) }));
    if (gate.takeMissed() || body.menus || body.postType) await reloadReview();
    const { review: saved, form: shown, concepts: list, lost: unsure } = live.current;
    const left = unsavedFields(saved, shown, list, unsure).length > 0;
    const leftNow = thenDraft || uploads.get(queueId).autoDraft ? HELD_WHILE_SAVING : SAVE_MESSAGES.left;
    return { text: [left ? leftNow : SAVE_MESSAGES.saved, cleared && MENUS_CLEARED_TEXT].filter(Boolean).join(' '), left };
  };

  const onSaveFailed = async (err) => {
    /* 다른 곳에서 장소가 늘어 거절됐으면 "사라져요"를 "바꿀 수 없어요"로 바꾼 뒤 알린다. 다시 읽지 못하면 받은 까닭만 알린다 */
    const now = err?.code === 'REVIEW047' ? await rereadNow().catch(() => undefined) : undefined;
    setSaveError(now && isTypeTaken(now.review, live.current.form) ? { local: true, message: TYPE_TAKEN_TEXT } : err);
    showServerErrors(err);
    /* 다른 곳에서 초안이 생겨 글 종류를 바꿀 수 없으면 화면도 그 상태로 */
    if (err?.code === 'REVIEW046') reloadReview();
  };

  const save = async () => {
    setBusy('save');
    try {
      const done = await persist({ thenDraft: false });
      if (done) {
        tellSaved({ ...done, text: hiddenHold.current ? `${done.text} ${DRAFT_NOT_MADE}` : done.text });
        hiddenHold.current = false;
      }
    } catch (err) {
      await onSaveFailed(err);
    } finally {
      setBusy(null);
    }
  };

  const makeDraft = () => begin(async () => {
    const from = Date.now();
    setBusy('draft');
    /* 단추를 눌러도 포커스가 옮겨 가지 않는 브라우저(iOS 사파리)에서도 적던 캡션을 저장한다 */
    if (document.activeElement?.matches('.caption-input')) document.activeElement.blur();
    photoSaves.press(reviewId);
    let done = null;
    try {
      done = await persist({ thenDraft: true });
    } catch (err) {
      await onSaveFailed(err);
      if (!mounted.current) return LEFT_UNSAVED;
      if (photoSaves.hasFailed(reviewId)) return refuseDraft(DRAFT_HELD_TEXT.failed);
    }
    if (!done) {
      setBusy(null);
      return null;
    }
    hiddenHold.current = false;
    /* 저장하는 동안 고친 것이 빠진 초안을 만들지 않는다 */
    if (done.left) {
      tellSaved(done);
      setBusy(null);
      return done.text;
    }
    /* 저장하는 동안 사진을 더 골랐으면 그 사진까지 올린 뒤에 사진 저장을 기다린다 */
    if (uploads.summary(queueId).active) return waitForUploads();
    return startWhenSaved(from);
  });

  /* 만든 리뷰가 보낸 글과 다르면 넘어온 화면이 한 번 저장하고, 끝나면(실패해도) 사진을 올린다. 저장이 실패하면 초안은 시작하지 않는다 */
  useEffect(() => {
    if (!opened || !resave) return;
    /* 저장의 검사는 flushSync를 쓴다. effect 안에서는 부를 수 없어 한 박자 뒤에 한다 */
    Promise.resolve().then(() => !readOnly && (resave === 'draft' ? makeDraft() : save())).finally(() => setResave(null));
  }, [opened]);

  useEffect(() => { clearFlash(); }, []);

  /* 초안을 지운 뒤 창이 닫히면 포커스를 초안 제목으로(지운 줄의 버튼은 없어졌다) */
  useEffect(() => {
    if (!deletingDraft && draftDeleted) document.getElementById('drafts-title')?.focus();
  }, [deletingDraft, draftDeleted, !!review]);

  /* 리뷰를 지웠으면 올리기 줄을 버리고 목록으로. 알림은 목록이 한 번 보인다 */
  const onReviewDeleted = (result) => {
    const notice = reviewDeletedNotice(review?.storeName, result);
    uploads.clear(queueId);
    setFlash(notice.text, notice.warning);
    navigate('/', { replace: true, force: true });
  };

  /* 초안을 지웠으면 응답(지운 뒤 리뷰)으로 상태를 맞추고 목록을 다시 읽는다 */
  const onDraftDeleted = (version, next) => {
    setDeletingDraft(null);
    if (next) takeReview(withoutPhotos(next));
    const left = (drafts ?? []).filter((d) => d.version !== version);
    setDrafts(left);
    setDraftDeleted(draftDeletedText(version, left.length > 0));
    reviews.drafts(reviewId).then((d) => {
      setDrafts(d ?? []);
      setDraftDeleted(draftDeletedText(version, (d ?? []).length > 0));
    }).catch(() => {});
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
  const canCheck = late === 'waiting' || late === 'unread';
  const blockText = drafting || canCheck ? '' : draftBlockText({ busy: late ?? busy, waitingUploads: waitingDraft });
  const blocked = (drafting && !canCheck) || Boolean(blockText);
  const slowText = slowAsk && asking ? SLOW_TEXT[late ?? busy] : '';
  const barText = waitingDraft && unsaved && !busy ? DRAFT_WAITS_SAVE : leftText || message;
  const deleteBlocked = isNew ? null : reviewDeleteBlock(review, { uploading: isUploading(upload, { withWaiting: true }) });
  const draftLabel = canCheck ? '다시 확인' : drafting ? '초안 만드는 중…' : late || busy === 'check' ? '확인 중…' : busy === 'draft' ? '요청 중…' : unread ? '다시 확인' : waitingDraft ? `사진 올린 뒤 초안 (${upload.uploaded}/${upload.total})` : '초안 만들기';

  const pointsCard = (
    <section className="card" aria-labelledby={fid('points-label')}>
      <h2 className="section-title" id={fid('points-label')} tabIndex={-1}>{vlog ? DAY_WHAT : '포인트'}</h2>
      <p className="muted small card-lead">
        {vlog ? '느낌, 나눈 이야기, 같이 간 사람은 여기 적은 것만 글에 들어가요.' : '맛, 가격, 분위기처럼 기억하고 싶은 것을 한 줄에 하나씩.'}
      </p>
      <PointsEditor idBase={base} lines={form.points} errors={errors} disabled={readOnly} what={vlog ? DAY_WHAT : undefined} example={vlog ? '예: 우산이 하나라 둘이 붙어 걸었다' : undefined}
                    onChange={(points) => setForm((f) => ({ ...f, points }))} />
    </section>
  );
  const conceptCard = (
    <section className="card" aria-labelledby={fid('conceptId-label')}>
      <h2 className="section-title" id={fid('conceptId-label')} tabIndex={-1}>포스팅 컨셉</h2>
      <p className="muted small card-lead">초안의 분위기예요. 말투는 말투 가이드를 따라요.</p>
      <ConceptPicker idBase={base} concepts={concepts} value={form.conceptId} error={errors.conceptId} disabled={readOnly}
                     previousName={review?.conceptName && !form.conceptId ? review.conceptName : null}
                     onRetry={concepts.reload} onChange={(conceptId) => setForm((f) => ({ ...f, conceptId }))} />
    </section>
  );
  const extraCard = <ExtraRequestCard fid={fid} form={form} setForm={setForm} error={errors.extraRequest} readOnly={readOnly} />;
  const menusEditor = (
    <>
      {!readOnly && <p className="muted small card-lead" id={fid('menus-lead')}>초안이 이 이름을 그대로 써요. 가격은 적고 싶을 때만.</p>}
      <MenusEditor idBase={base} lines={form.menus} errors={errors} readOnly={readOnly}
                   onChange={(menus) => { setForm((f) => ({ ...f, menus })); setErrors((e) => settleMenusError(e, menus)); }} />
    </>
  );
  const photoCard = (
    <PhotoManager reviews={reviews} accessToken={accessToken} review={review} queueId={queueId} vlog={vlog}
                  setReview={changePhotos} reload={reloadPhotos} readOnly={readOnly} starting={(asking && !late) || Boolean(unread)} unread={busy === 'check' || Boolean(unread)}
                  menusDirty={!!review && !sameMenus(form.menus, menusFromReview(review.menus))} />
  );
  const draftCard = !isNew && (
    <DraftSection review={review} vlog={vlog} drafts={drafts} poll={poll} error={null} locked={readOnly} finished={finished}
                  onDelete={(d) => { setDraftDeleted(''); setDeletingDraft(d); }} deletedText={draftDeleted} />
  );
  const menuCount = cleanMenus(form.menus).length;
  const draftsFirst = isDraftsFirst(review, drafts);
  const formProps = { ref: formRef, onSubmit: (e) => e.preventDefault(), noValidate: true, 'aria-label': '리뷰 입력' };

  return (
    <div className="stack review-page">
      <section className="card">
        <Link to="/" className="back-link">← 내 리뷰</Link>
        <div className="page-head">
          <h1 className="page-title">{!isNew ? review.storeName : vlog ? '새 vlog' : '새 리뷰'}</h1>
          {!isNew && <span className={`chip chip-${String(review.status).toLowerCase()}`}>{statusLabel(review.status)}</span>}
        </div>
        <PostType value={form.postType} fixed={typeFixed} onChange={turnTo} />
        {readOnly && <Notice tone="info">{lockedNotice(review.status, isVlog(review))}</Notice>}
        {!isNew && (
          <div className="review-delete-row">
            <button type="button" className="btn btn-text btn-danger-text"
                    aria-disabled={deleteBlocked ? true : undefined} aria-describedby={deleteBlocked ? 'review-delete-reason' : undefined}
                    onClick={() => { if (!deleteBlocked) setDeletingReview(true); }}>리뷰 지우기</button>
            {deleteBlocked && <span className="lock-reason small" id="review-delete-reason">{deleteBlocked}</span>}
          </div>
        )}
        {isNew && (
          <p className="muted small page-lead">
            {vlog ? '주제와 그날 있었던 일 몇 줄을 적고, 사진을 올리고, 컨셉을 고르면 초안을 써 드려요.'
              : '가게와 시킨 메뉴, 포인트 몇 줄을 적고, 컨셉을 고르고, 사진을 올리면 초안을 써 드려요.'}
          </p>
        )}
        {!isNew && <ClashNotice id={fid('clash')} text={clashText(clashed, form)} onLoad={loadSaved} />}
      </section>
      <NavSlot />
      {draftsFirst && draftCard}
      {vlog ? (
        <>
          <form {...formProps} className="vlog-form">
            <div className="stack">
              <TopicCard fid={fid} form={form} setForm={setForm} errors={errors} readOnly={readOnly} />
              <section className="card" aria-labelledby={fid('places-label')}>
                <h2 className="section-title" id={fid('places-label')} tabIndex={-1}>간 곳{readOnly ? '' : ' (선택)'}</h2>
                {!readOnly && <p className="muted small card-lead" id={fid('places-lead')}>간 순서대로 더해요. 한 곳만 넣어도 되고, 없어도 돼요.</p>}
                <PlaceList say={say} idBase={base} reviews={reviews} slots={form.places} errors={errors} onErrors={setErrors} readOnly={readOnly}
                           onEdit={(change) => { setLostQuery(false); placesEdited(); setForm((f) => ({ ...f, places: change(f.places) })); }}
                           onSlotQuery={(key, query) => setForm((f) => ({ ...f, places: f.places.map((slot) => (slot.key === key ? { ...slot, query } : slot)) }))} />
                {(lostQuery || (placesLoaded && !readOnly)) && (
                  <div className="place-notes" id={fid('place-notes')}>
                    {lostQuery && <p className="small place-notice">{UNPICKED_QUERY_TEXT}</p>}
                    {placesLoaded && <p className="small place-notice">{PLACES_LOADED_TEXT}</p>}
                  </div>
                )}
              </section>
            </div>
            <div className="review-side">{photoCard}</div>
            <div className="stack">
              {pointsCard}
              {conceptCard}
              {(!readOnly || menuCount > 0) && (
                <FoldCard title={readOnly ? '메뉴' : '메뉴 (선택)'} titleId={fid('menus-label')} note={menuCount > 0 ? `${menuCount}개` : ''}
                          open={folds.menus} onToggle={(menus) => setFolds((o) => ({ ...o, menus }))}>
                  {menusEditor}
                </FoldCard>
              )}
              {extraCard}
              {(!readOnly || hasSponsor) && (
                <FoldCard title={readOnly ? '협찬 코드' : '협찬 코드 (선택)'} titleId={fid('sponsor-label')} note={hasSponsor ? '있음' : ''}
                          open={folds.sponsor} onToggle={(sponsor) => setFolds((o) => ({ ...o, sponsor }))}>
                  <fieldset className="form-grid store-more" disabled={readOnly}>
                    <SponsorField fid={fid} form={form} setForm={setForm} errors={errors} review={review} templates={sponsorTemplates} readOnly={readOnly} />
                  </fieldset>
                </FoldCard>
              )}
            </div>
          </form>
          {!draftsFirst && draftCard}
        </>
      ) : (
        <>
          <form {...formProps} className="stack">
            <StoreCard fid={fid} base={base} reviews={reviews} form={form} setForm={setForm} errors={errors} setErrors={setErrors} onQuery={setHeadQuery} lostQuery={lostQuery} setLostQuery={setLostQuery} loaded={placesLoaded && !readOnly} onEdited={placesEdited} say={say} moved={movedUp} setMoved={setMovedUp} readOnly={readOnly} savedLocation={review?.location} review={review} templates={sponsorTemplates} />
            <section className="card" aria-labelledby={fid('menus-label')}>
              <h2 className="section-title" id={fid('menus-label')} tabIndex={-1}>시킨 메뉴{readOnly ? '' : ' (필수)'}</h2>
              {menusEditor}
            </section>
            {pointsCard}
            {conceptCard}
            {extraCard}
          </form>
          <div className="stack review-side">
            {photoCard}
            {!draftsFirst && draftCard}
          </div>
        </>
      )}
      {deletingReview && (
        <ReviewDeleteDialog reviews={reviews} review={review} draftCount={drafts ? drafts.length : undefined}
                            onClose={() => setDeletingReview(false)} onDeleted={onReviewDeleted} />
      )}
      {deletingDraft && (
        <DraftDeleteDialog reviews={draftDeleting} reviewId={reviewId} version={deletingDraft.version} title={deletingDraft.title}
                           onClose={() => setDeletingDraft(null)} onDeleted={(next) => onDraftDeleted(deletingDraft.version, next)} />
      )}
      {!readOnly && (
        <div className="action-bar" ref={setActionBar} role="region" aria-label="저장과 초안 만들기">
          <div className="action-bar-message">
            {barError && <Notice>{barError.local ? barError.message : errorText(barError) === placesNote(review, form) ? SEE_PLACE_NOTE_TEXT : errorText(barError)}</Notice>}
            {draftError && <Notice>{draftError.local ? draftError.message : errorText(draftError, 'draft')}</Notice>}
            {(unread || late === 'unread') && <Notice>{UNREAD_TEXT}</Notice>}
            {late === 'waiting' && <Notice>{WRITE_WAITING_TEXT}</Notice>}
            {/* 알림 칸은 늘 있어야 글이 들어올 때 읽힌다 */}
            <p className="saved" role="status">{slowText || (barError || draftError || unread || canCheck ? '' : barText)}</p>
          </div>
          <div className="action-bar-buttons">
            {/* disabled면 저장하는 동안 포커스를 잃는다 */}
            <button type="button" className="btn btn-secondary" aria-disabled={busy ? true : undefined} aria-describedby={busy ? fid('save-block') : undefined}
                    onClick={() => { if (!busy) save(); }}>
              {busy === 'save' ? '저장 중…' : '저장'}
            </button>
            {busy && <span className="visually-hidden" id={fid('save-block')}>{saveBlockText({ busy, late })}</span>}
            <button type="button" className="btn btn-primary action-main" aria-disabled={blocked || undefined}
                    aria-describedby={drafting && !canCheck ? 'drafting-reason' : blockText ? fid('draft-block') : undefined}
                    onClick={() => { if (!blocked) (canCheck ? nudge.current : unread ? checkAgain : makeDraft)(); }}>
              {draftLabel}
            </button>
            {blockText && <span className="visually-hidden" id={fid('draft-block')}>{blockText}</span>}
          </div>
        </div>
      )}
    </div>
  );
}
