/**
 * @파일명 : DraftPage
 * @설명 : 화면 3 초안 보기(/reviews/:id/drafts/:version). 버전 고르기, 편집장 보고서 요약(쓴 컨셉, 웹에서 찾은 정보와 출처 링크,
 *        사진·웹 검색이 빠진 이유), 블로그 모양 미리보기, DRAFT 초안 고치기(제목·블록, 블록 옮기기·지우기·더하기, 굵게·가운데), 확정(확인 창).
 *        출처를 확인하지 못한 웹 사실(web.dropped)이 있으면 미리보기 위와 확정 창에 앰버 경고를 둔다.
 *        본문에 빠진 시킨 메뉴(editorReport.missingMenus)가 있으면 화면 맨 위에 "빠진 메뉴: …" 경고를, 확정 창에 한 번 더 묻는 줄을 둔다.
 *        빠진 메뉴 경고 아래에는 메뉴 채우기 결과(editorReport.menuFill) 한 줄을 둔다.
 *        고치지 않을 때는 미리보기 위에 "네이버 블로그로 옮기기"(글 복사·제목 복사·사진 모두 받기, CopyToBlog)를 둔다.
 *        보고서의 글(사실·출처·지적)은 React 글로만 넣고, 링크는 http·https 주소만 새 탭(rel=noopener noreferrer)으로 연다.
 *        초안 아래 "작가에게 의견"(T-40br): 의견을 보내면 기다리게 하지 않고 생성 중을 보이며 몇 초마다 리뷰를 읽고, 끝나면 새 버전을 연다.
 *        확정 뒤 상태(CONFIRMED·SAVED·PUBLISHED)·DRAFT 아닌 버전·생성 중·저장 안 한 고침이면 칸을 막고 이유를 보인다(막힌 때는 접힌 안내 한 줄).
 *        버전 고르기에는 버전마다 그 버전을 만든 의견 한 줄(이미 읽은 버전은 다시 읽지 않는다). 의견으로 새 버전이 열리면 포커스를 새 버전 제목으로 옮긴다.
 *        다른 탭·기기가 시작한 생성이면 "다른 곳에서 초안을 만들고 있어요", 의견을 보냈다 409 REVIEW017이면 그 생성이 끝날 때 새 버전을 따라간다. 생성 진행 막대는 초안 제목 옆.
 *        확정 창: 남은 편집장 지적·실패한 서버 검사·잘린 고치기·사람이 고치기 전 지적이 있으면 개수와 줄을 앰버로 보이고 "그래도 확정"으로 바꾼다(막지 않는다).
 *        사람이 고친 뒤 편집장이 다시 보지 않은 초안은 보고서에 안내와 접힌 생성 때 지적.
 *        비용: 버전 고르기에는 비용 합계 한 줄, 맨 위 "이 초안 비용"(T-40bh, 접힘): 토큰·API 실제 비용·전부 API였다면·호출 수, 펼치면 단계별 표(lib/usage.js).
 *        편집장 보고서에는 작가에게 추가 요청 판단 한 줄(editorReport.extraRequest, T-40bi, 리뷰의 추가 요청이 비었으면 숨김). 이 화면을 열면 그 버전을 "본 초안"으로 남긴다(목록의 "새").
 *        사람이 고친 뒤 편집장이 다시 보지 않았으면 "검수" 칸은 "통과" 대신 그 안내만(#250). 버전 고르기는 한 줄 말줄임이고 전체 글은 title.
 *        보고서 아래 접힌 "사진 배치"(T-40bm, PhotoPlan): 칸별 계획, 메뉴판 목록, 안 넣은 사진과 넣기/빼기.
 *        "이 초안 지우기"(T-40cz): DRAFT 버전이고 리뷰가 확정 전일 때만 있다. 확인 창을 거쳐 지우면 남은 최신 버전, 없으면 리뷰 화면으로 간다.
 *        태그와 대표사진(T-40db, DraftMeta): 고칠 때 "태그" 칩 칸과 "대표사진" 고르기, 초안 저장(PUT)에 tags·coverPhotoId로 함께 보낸다.
 *        블록을 고치거나 지워 대표가 저절로 풀리면 "대표사진이 블록에서 빠져 풀렸어요."를 대표사진 칸과 알림 칸에 보인다(직접 풀면 보이지 않는다).
 *        저장하지 않은 변경 경고에 태그·대표도 든다. 고치지 않을 때·확정 뒤는 읽기 전용 요약, 미리보기의 대표사진에 "대표" 표시.
 *        주인이 지운 버전을 가리키는 바탕 버전·갈라짐 줄은 "지운 n번째"로 쓰고 그 버전으로 가는 링크는 두지 않는다(lib/revise.js versionName).
 *        버전은 리뷰 화면과 함께 쓰는 메뉴(ReviewNav.jsx, T-40dr)에서 고른다. 버전 고르기(select)는 메뉴가 한 줄인 좁은 화면에만 있다.
 *        리뷰 화면에서 올리던 사진은 여기서 이어 보낸다. 그동안은 확정과 의견 보내기를 막는다(남은 장이 거절된다).
 *        의견은 사진 배치에서 바꾼 것이 저장된 뒤에 보낸다(T-128j, lib/photoSaves.js). 못 보냈거나 그사이 이 화면을 떠나면 적은 의견을 남긴다.
 */
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { ProgressBar, userStorageKey } from '@myworld/ui-common';
import { CHECK_LABELS, DRAFT_STATUS_LABELS, draftCheckErrors, errorText } from '../lib/messages.js';
import {
  ADDABLE_TYPES, addBlock, canMove, canRemove, isSponsorBlock, fromEditBlocks, isCentered, moveBlock, removeBlock, toEditBlocks, toggleCenter, updateBlock, wrapBold,
} from '../lib/draftEdit.js';
import { COVER_DROPPED_TEXT, coverAfterBlocks, coverFileName, keptCover, toggleCover } from '../lib/draftCover.js';
import { draftTags } from '../lib/draftTags.js';
import { SEEN_KEY, rememberSeen } from '../lib/draftStatus.js';
import { usageTotalLine, usageView } from '../lib/usage.js';
import { DROPPED_WARNING, MISSING_MENUS_HINT, confirmWarningView, draftReportView, remainingIssues, reviewVerdict, unreviewedEditView } from '../lib/draftReport.js';
import { keepFocusClear } from '../lib/scrollPadding.js';
import { REVISE_HELD_TEXT, photoSaves } from '../lib/photoSaves.js';
import { SLOW_DRAFT_TEXT, draftPath, formFromReview, isLocked, lockedNotice, parseRoute, reviewPath } from '../lib/review.js';
import { draftEntries, fieldEntries, runState } from '../lib/reviewNav.js';
import { SPONSOR_NONE, sponsorChoice } from '../lib/sponsors.js';
import { summary } from '../lib/uploadQueue.js';
import { afterDraftDeletePath, draftDeleteState, draftDeletedText } from '../lib/reviewDelete.js';
import { clearFlash, peekFlash, setFlash } from '../lib/flash.js';
import { DraftDeleteDialog } from './DeleteDialogs.jsx';
import { FEEDBACK_MAX, feedbackBlockReason, feedbackBody, feedbackError, feedbackKey, forkLine, latestVersion, loadFeedbackDraft, saveFeedbackDraft, baseVersionView, ownerFeedbackView, versionName, versionOptionLabel } from '../lib/revise.js';
import { DAY_WHAT, isVlog } from '../lib/vlog.js';
import { Link, navigate, setLeaveGuard } from '../router.jsx';
import { BLOCK_NAMES, BlockView } from './BlockView.jsx';
import { CopyToBlog } from './CopyToBlog.jsx';
import { CoverPicker, DraftMetaView, TagsField } from './DraftMeta.jsx';
import { Modal } from './Modal.jsx';
import { Notice } from './Notice.jsx';
import { PhotoPlan } from './PhotoPlan.jsx';
import { NavSlot, useFocusPicked, useIsNavNarrow, useReviewNav } from './ReviewNav.jsx';
import { useDraftPolling } from './useDraftPolling.js';
import { dropUploadsAsk, useSendUploads, useUnloadWarning } from './useSendUploads.js';
import { useUploads } from './useUploads.js';
import { uploads } from '../lib/uploadStore.js';

function WebInfo({ view }) {
  if (!view.searched && view.facts.length === 0) return null;
  return (
    <>
      <h3 className="sub-title">웹에서 찾은 정보</h3>
      {view.facts.length === 0 ? <p className="muted small">초안에 쓴 웹 정보가 없어요.</p> : (
        <ul className="web-facts">
          {view.facts.map((f, i) => (
            <li key={i}>
              <span className="web-fact">{f.fact}</span>
              {f.href
                ? <a className="web-source" href={f.href} target="_blank" rel="noopener noreferrer">출처 열기<span className="visually-hidden"> (새 탭)</span></a>
                : <span className="web-source muted">{f.url || '출처 없음'}</span>}
            </li>
          ))}
        </ul>
      )}
      {view.sources.length > 0 && (
        <details className="web-sources">
          <summary>검색에서 본 출처 {view.sources.length}곳</summary>
          <ul>
            {view.sources.map((src, i) => (
              <li key={i}>{src.href ? <a href={src.href} target="_blank" rel="noopener noreferrer">{src.label}<span className="visually-hidden"> (새 탭)</span></a> : src.label}</li>
            ))}
          </ul>
        </details>
      )}
    </>
  );
}

function Report({ report, view, versions }) {
  if (!report) return null;
  const failedChecks = (report.checks ?? []).filter((c) => !c.pass);
  const remaining = remainingIssues(report);
  const owner = ownerFeedbackView(report);
  const unreviewed = unreviewedEditView(report);
  const verdict = reviewVerdict(report);
  return (
    <section className="card report" aria-labelledby="report-title">
      <h2 className="section-title" id="report-title">편집장 보고서</h2>
      <dl className="report-grid">
        <div><dt>검수</dt><dd className={verdict.ok ? 'ok' : 'warn'}>{verdict.text}</dd></div>
        <div><dt>고친 횟수</dt><dd>{report.rounds ?? 0}번</dd></div>
        <div><dt>사람이 고침</dt><dd>{report.editedByOwner ? '예' : '아니요'}</dd></div>
        {view.concept && <div><dt>컨셉</dt><dd>{view.concept}</dd></div>}
      </dl>
      {unreviewed && (
        <div id="unreviewed-edit">
          {unreviewed.text !== verdict.text && <p className="inline-warning"><span aria-hidden="true">! </span>{unreviewed.text}</p>}
          {unreviewed.issues.length > 0 && (
            <details className="web-sources">
              <summary>고치기 전 생성 때 지적 {unreviewed.issues.length}건</summary>
              <ul className="issue-list">{unreviewed.issues.map((r, i) => <li key={i}>{r}</li>)}</ul>
            </details>
          )}
        </div>
      )}
      {view.extraRequest && (
        <p className={`extra-request-line ${view.extraRequest.applied ? '' : 'usage-failed'}`.trim()}>
          {!view.extraRequest.applied && <span aria-hidden="true">! </span>}{view.extraRequest.text}
        </p>
      )}
      {view.notes.length > 0 && (
        <ul className="report-notes">{view.notes.map((n, i) => <li key={i}>{n}</li>)}</ul>
      )}
      {owner && (
        <>
          <h3 className="sub-title">{owner.fromVersion ? `${versionName(owner.fromVersion, versions)} 초안에 준 의견` : '주인 의견'}</h3>
          <p className="owner-feedback">{owner.text}</p>
          {owner.appliedNote && <p className="small"><b>편집장 마지막 판단:</b> {owner.appliedNote}</p>}
          {owner.menuBoardExclude.length > 0 && <p className="small"><b>메뉴판 목록에서 뺀 메뉴:</b> {owner.menuBoardExclude.join(', ')}</p>}
          {owner.menuBoardIgnored.length > 0 && <p className="small"><b>메뉴판 목록에서 못 찾은 이름:</b> {owner.menuBoardIgnored.join(', ')}</p>}
          {owner.menuBoardNote && <p className="small muted">{owner.menuBoardNote}</p>}
          {owner.chainNote && <p className="small muted">{owner.chainNote}</p>}
        </>
      )}
      <WebInfo view={view} />
      {remaining.length > 0 && (
        <>
          <h3 className="sub-title">남은 지적</h3>
          <ul className="issue-list">{remaining.map((r, i) => <li key={i}>{r}</li>)}</ul>
        </>
      )}
      {failedChecks.length > 0 && (
        <>
          <h3 className="sub-title">서버 검사에서 걸린 것</h3>
          <ul className="issue-list">
            {failedChecks.map((c) => (
              <li key={c.code}><b>{CHECK_LABELS[c.code] ?? c.name ?? c.code}</b>{c.issues?.length ? `: ${c.issues.join(' ')}` : ''}</li>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}

/* 이 초안 비용(T-40bh). 접어 두고, 요약 줄에 합계를 보인다. usage가 없는 옛 초안은 그리지 않는다 */
function UsageBox({ usage, total }) {
  const u = usageView(usage, total);
  if (!u) return null;
  return (
    <details className="usage-box">
      <summary>이 초안 비용 · {usageTotalLine(usage?.total ?? total)}</summary>
      <dl className="usage-grid">
        <div><dt>토큰</dt><dd>{u.tokens}</dd></div>
        <div><dt>API 실제 비용</dt><dd>{u.apiUsd}</dd></div>
        <div><dt>전부 API였다면</dt><dd>{u.equivUsd}</dd></div>
        <div><dt>호출</dt><dd>{u.calls}</dd></div>
      </dl>
      {u.cli && <p className="muted small">{u.cli}</p>}
      {u.rows.length > 0 && (
        <div className="usage-table-wrap" tabIndex={0} role="region" aria-label="단계별 비용 표">
          <table className="usage-table">
            <caption className="visually-hidden">단계별 Claude 호출 비용</caption>
            <thead>
              <tr>
                <th scope="col">단계</th><th scope="col">경로</th><th scope="col" className="num">입력</th><th scope="col" className="num">출력</th>
                <th scope="col" className="num">캐시</th><th scope="col" className="num">실제 비용</th><th scope="col" className="num">API였다면</th>
              </tr>
            </thead>
            <tbody>
              {u.rows.map((r, i) => (
                <tr key={i}>
                  <th scope="row">{r.step}{r.failed && <span className="usage-failed"> (실패)</span>}</th>
                  <td>{r.backend}</td><td className="num">{r.input}</td><td className="num">{r.output}</td><td className="num">{r.cache}</td>
                  <td className="num">{r.cost}</td><td className="num">{r.equiv}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </details>
  );
}

/* 출처를 확인하지 못한 웹 사실. 작가가 지우게 했지만 남아 있을 수 있어 사람이 보고 확인한다 */
function DroppedWarning({ dropped }) {
  if (dropped.length === 0) return null;
  return (
    <Notice id="dropped-warning">
      <p><b>{DROPPED_WARNING}</b></p>
      <ul className="failure-list">{dropped.map((d, i) => <li key={i}>{d.fact}</li>)}</ul>
    </Notice>
  );
}

/* 본문에 빠진 시킨 메뉴. 서버가 채우기까지 했는데도 남은 것이라 사람이 고치거나 다시 만든다 */
function MissingMenusWarning({ menus, editable }) {
  if (menus.length === 0) return null;
  return (
    <Notice id="missing-menus">
      <p><b>빠진 메뉴: {menus.join(', ')}</b></p>
      <p>{editable ? MISSING_MENUS_HINT : '이 초안 본문에는 위 메뉴 이야기가 없어요.'}</p>
    </Notice>
  );
}

function TextBlockEditor({ block, index, onChange, label }) {
  const ref = useRef(null);
  const pending = useRef(null);
  useEffect(() => {
    if (pending.current && ref.current) {
      ref.current.focus();
      ref.current.setSelectionRange(pending.current.start, pending.current.end);
      pending.current = null;
    }
  });
  const bold = () => {
    const el = ref.current;
    const next = wrapBold(block.html, el?.selectionStart ?? block.html.length, el?.selectionEnd ?? block.html.length);
    pending.current = next;
    onChange(index, { html: next.value });
  };
  const centered = isCentered(block.html);
  return (
    <div className="text-editor">
      <div className="toolbar" role="toolbar" aria-label={`${label} 서식`}>
        <button type="button" className="btn btn-small" onClick={bold}><b>굵게</b></button>
        <button type="button" className="btn btn-small" aria-pressed={centered} onClick={() => onChange(index, { html: toggleCenter(block.html) })}>가운데</button>
      </div>
      <textarea ref={ref} data-focus="content" className="input textarea mono" rows={5} value={block.html} aria-label={label}
                onChange={(e) => onChange(index, { html: e.target.value })} />
      <p className="muted small">문단은 &lt;p&gt;, 줄바꿈은 &lt;br&gt;. 허용하지 않은 서식은 저장할 때 서버가 지워요.</p>
    </div>
  );
}

/* 묶음 블록은 옮기기만 되고 지울 수 없는 이유 */
const IMAGE_SET_NOTE = '콜라주·슬라이드는 서버가 묶은 사진이라 옮길 수만 있고 지울 수 없어요. 저장하면 그대로 보존돼요.';

/* 잠근 협찬 코드 블록의 안내 */
const SPONSOR_CODE_NOTE = '협찬 코드는 맨 위에 고정이라 옮기거나 지울 수 없어요. 코드는 리뷰 화면의 "협찬 코드"에서 바꿔요.';

function DraftEditor({ draft, vlog, photos, accessToken, onCancel, onSave, onDirty, saving, saveError }) {
  const [title, setTitle] = useState(draft.title ?? '');
  const [blocks, setBlocks] = useState(() => toEditBlocks(draft.blocks));
  const [tags, setTags] = useState(() => draftTags(draft));
  const [cover, setCover] = useState(() => draft.coverPhotoId ?? null);
  const [status, setStatus] = useState('');
  const [coverNotice, setCoverNotice] = useState('');
  const focusKey = useRef(null);
  const titleId = useId();
  const dirty = useRef(false);
  const markDirty = () => { if (!dirty.current) onDirty(true); dirty.current = true; };

  useEffect(() => setLeaveGuard(() => (dirty.current ? { text: '고친 내용을 저장하지 않고 나갈까요?', why: '고친 내용이 사라져요.' } : null)), []);

  useEffect(() => {
    if (!focusKey.current) return;
    /* 원하는 자리가 없거나 막혀 있으면(끝에 닿은 화살표) 그 블록의 첫 조작으로 */
    const item = document.querySelector(`[data-block-key="${focusKey.current.key}"]`);
    const want = item?.querySelector(`[data-focus="${focusKey.current.what}"]:not([disabled])`);
    /* 협찬 블록처럼 조작이 없는 블록이면 블록 더하기 줄로 */
    (want ?? item?.querySelector('button:not([disabled]), textarea, input') ?? document.querySelector('.add-row button'))?.focus();
    focusKey.current = null;
  }, [blocks]);

  /* 블록에서 대표사진이 빠지면 대표도 푼다(서버 keptCover와 같다) */
  const change = (next, message) => {
    markDirty();
    setBlocks(next);
    const after = coverAfterBlocks(cover, next, photos);
    setCover(after.cover);
    /* 저절로 풀린 때만 화면(CoverPicker)과 알림 칸에 알린다 */
    if (after.dropped) setCoverNotice(COVER_DROPPED_TEXT);
    const said = [message, after.dropped ? COVER_DROPPED_TEXT : null].filter(Boolean).join(' ');
    if (said) setStatus(said);
  };
  const changeTags = (next) => { markDirty(); setTags(next); };
  /* 사람이 직접 풀거나 다시 고르면 저절로 풀림 안내는 지운다 */
  const pickCover = (photoId) => { markDirty(); setCoverNotice(''); setCover((c) => toggleCover(c, photoId, blocks, photos)); };
  const coverFile = coverFileName(cover, photos);
  const onBlockChange = (index, patch) => change(updateBlock(blocks, index, patch));
  const move = (index, dir) => {
    const next = moveBlock(blocks, index, dir);
    if (next === blocks) return;
    const same = dir < 0 ? 'up' : 'down';
    focusKey.current = { key: blocks[index].key, what: canMove(next, index + dir, dir) ? same : (dir < 0 ? 'down' : 'up') };
    change(next, `${blockName(blocks[index])} 블록을 ${index + dir + 1}번째로 옮겼어요.`);
  };
  const remove = (index) => {
    const neighbour = blocks[index + 1] ?? blocks[index - 1];
    if (neighbour) focusKey.current = { key: neighbour.key, what: 'up' };
    change(removeBlock(blocks, index), `${blockName(blocks[index])} 블록을 지웠어요.`);
  };
  /* vlog는 지도가 여럿이라 장소 이름을 함께 부른다 */
  function blockName(b) {
    return `${BLOCK_NAMES[b.type] ?? b.type}${vlog && b.type === 'place' && b.name ? `(${b.name})` : ''}`;
  }
  const add = (type) => {
    const { list, index } = addBlock(blocks, type);
    focusKey.current = { key: list[index].key, what: 'content' };
    change(list, `${BLOCK_NAMES[type]} 블록을 끝에 더했어요.`);
  };
  const submit = (e) => {
    e.preventDefault();
    onSave({ title, blocks: fromEditBlocks(blocks), tags, coverPhotoId: keptCover(cover, blocks, photos) }, () => { dirty.current = false; onDirty(false); });
  };
  const checkErrors = draftCheckErrors(saveError);
  const fieldError = (key) => (saveError?.code === 'COMMON400' ? saveError.fields?.[key] ?? null : null);

  return (
    <form className="card editor" onSubmit={submit} aria-labelledby={`${titleId}-h`}>
      <h2 className="section-title" id={`${titleId}-h`}>초안 고치기</h2>
      <div className="field">
        <label className="field-label" htmlFor={titleId}>제목</label>
        <input id={titleId} className="input" value={title} maxLength={200} onChange={(e) => { markDirty(); setTitle(e.target.value); }} />
      </div>
      <ol className="block-edit-list">
        {blocks.map((b, i) => {
          const label = `${i + 1}번째 ${blockName(b)} 블록`;
          if (isSponsorBlock(b)) {
            return (
              <li key={b.key} className="block-edit" data-block-key={b.key}>
                <div className="block-edit-head">
                  <span className="block-kind">{i + 1}. {BLOCK_NAMES.sponsorBanner}</span>
                </div>
                <BlockView block={b} photos={photos} accessToken={accessToken} />
                <p className="muted small">{SPONSOR_CODE_NOTE}</p>
              </li>
            );
          }
          return (
            <li key={b.key} className="block-edit" data-block-key={b.key}>
              <div className="block-edit-head">
                <span className="block-kind">{i + 1}. {BLOCK_NAMES[b.type] ?? b.type}</span>
                <div className="block-edit-actions">
                  <button type="button" className="btn btn-icon" data-focus="up" disabled={!canMove(blocks, i, -1)} aria-label={`${label} 위로`} onClick={() => move(i, -1)}>↑</button>
                  <button type="button" className="btn btn-icon" data-focus="down" disabled={!canMove(blocks, i, 1)} aria-label={`${label} 아래로`} onClick={() => move(i, 1)}>↓</button>
                  {canRemove(b) && <button type="button" className="btn btn-icon btn-danger-text" aria-label={`${label} 지우기`} onClick={() => remove(i)}>✕</button>}
                </div>
              </div>
              {b.type === 'text' && <TextBlockEditor block={b} index={i} label={label} onChange={onBlockChange} />}
              {(b.type === 'heading' || b.type === 'quote') && (
                <input className="input" data-focus="content" value={b.text} maxLength={500} aria-label={label}
                       onChange={(e) => onBlockChange(i, { text: e.target.value })} />
              )}
              {(b.type === 'image' || b.type === 'imageGroup' || b.type === 'imageStrip') && <BlockView block={b} photos={photos} accessToken={accessToken} coverFile={coverFile} />}
              {(b.type === 'imageGroup' || b.type === 'imageStrip') && <p className="muted small">{IMAGE_SET_NOTE}</p>}
              {b.type === 'divider' && <hr className="blog-divider" />}
              {b.type === 'place' && (
                <>
                  <BlockView block={b} photos={photos} accessToken={accessToken} />
                  <p className="muted small">지도는 {vlog ? '간 곳에 적은 장소로' : '리뷰에서 고른 가게로'} 서버가 채워요. 옮기거나 지울 수만 있어요. 지우면 다시 붙지 않아요.</p>
                </>
              )}
            </li>
          );
        })}
      </ol>
      <div className="add-row" role="group" aria-label="블록 더하기">
        {ADDABLE_TYPES.map((t) => <button key={t} type="button" className="btn btn-secondary btn-small" onClick={() => add(t)}>+ {BLOCK_NAMES[t]}</button>)}
      </div>
      <TagsField vlog={vlog} tags={tags} onChange={changeTags} error={fieldError('tags')} />
      <CoverPicker blocks={blocks} photos={photos} accessToken={accessToken} cover={cover} onToggle={pickCover} error={fieldError('coverPhotoId')} notice={coverNotice} />
      <p className="visually-hidden" role="status">{status}</p>
      {saveError && (
        <Notice>
          {checkErrors.length > 0 ? (
            <>
              <p>초안 검사를 통과하지 못해 저장하지 않았어요.</p>
              <ul className="failure-list">{checkErrors.map((c) => <li key={c.code}><b>{c.label}</b>{c.detail ? `: ${c.detail}` : ''}</li>)}</ul>
            </>
          ) : errorText(saveError)}
        </Notice>
      )}
      <div className="form-actions">
        <button type="submit" className="btn btn-primary" disabled={saving}>{saving ? '저장 중…' : '저장'}</button>
        <button type="button" className="btn btn-secondary" disabled={saving} onClick={() => { if (!dirty.current || window.confirm('고친 내용을 버릴까요?')) { dirty.current = false; onDirty(false); onCancel(); } }}>취소</button>
      </div>
    </form>
  );
}

/*
 * 작가에게 의견 → 의견대로 다시 쓰기(T-40br). 보내면 기다리지 않고 생성 중을 보이고, 끝나면 DraftPage가 새 버전을 연다.
 * blocked는 칸을 막는 이유(lib/revise.js feedbackBlockReason), poll은 useDraftPolling 상태
 */
function FeedbackForm({ accessToken, vlog, reviewId, version, latest, onOpenLatest, blocked, drafting, elsewhere, poll, draftError, busy, error, onSubmit }) {
  const draftStorageKey = userStorageKey(feedbackKey(reviewId), accessToken);
  const [text, setText] = useState(() => loadFeedbackDraft(reviewId, draftStorageKey));
  const [localError, setLocalError] = useState(null);
  const id = useId();
  const ref = useRef(null);
  const count = [...text.trim()].length;
  const disabled = !!blocked || busy;
  /* 막힌 때(생성 중은 빼고)는 칸·버튼을 접고 이유 한 줄만 보인다. 접어도 쓰던 글은 그대로 둔다 */
  const collapsed = !!blocked && !drafting;
  const [announce, setAnnounce] = useState('');
  const slow = drafting && Boolean(poll?.slow);
  useEffect(() => {
    if (slow) setAnnounce(SLOW_DRAFT_TEXT);
  }, [slow]);
  const submit = async (e) => {
    e.preventDefault();
    if (disabled) return;
    const err = feedbackError(text);
    setLocalError(err);
    if (err) { ref.current?.focus(); return; }
    if (await onSubmit(feedbackBody(text))) {
      setText('');
      saveFeedbackDraft(draftStorageKey, '');
      setAnnounce('초안 만드는 중이에요. 몇 분 걸릴 수 있어요. 끝나면 새 버전을 열어요.');
    }
  };
  const baseView = baseVersionView(version, latest);
  const describedBy = [`${id}-hint`, `${id}-base`, baseView.stale ? `${id}-stale` : null, `${id}-count`, blocked ? `${id}-lock` : null, localError ? `${id}-error` : null].filter(Boolean).join(' ');
  return (
    <form className="card feedback-card" onSubmit={submit} aria-labelledby={`${id}-h`} noValidate>
      <h2 className="section-title" id={`${id}-h`}>작가에게 의견</h2>
      {collapsed && <p className="lock-reason" id={`${id}-lock`}>{blocked}</p>}
      <div className="feedback-body" hidden={collapsed}>
      <p className="muted small" id={`${id}-hint`}>이 초안을 읽고 고칠 점을 적으면 작가가 의견대로 고친 새 버전을 만들어요. {version}번째 초안은 그대로 남아요.</p>
      <p className="muted small" id={`${id}-base`}>{baseView.base}</p>
      {baseView.stale && (
        <Notice tone="info" quiet id={`${id}-stale`} action={<button type="button" className="btn btn-secondary" onClick={onOpenLatest}>최신 버전 열기</button>}>
          최신은 {baseView.latest}번째예요. 이 의견은 {version}번째 기준이라 {baseView.latest}번째에서 고친 것이 빠질 수 있어요. {baseView.latest}번째 기준으로 하려면 그 초안을 열고 보내세요. 적은 의견은 그대로 따라가요.
        </Notice>
      )}
      <label className="visually-hidden" htmlFor={id}>작가에게 의견</label>
      <textarea id={id} ref={ref} className="input textarea feedback-input" rows={4} maxLength={FEEDBACK_MAX + 100} value={text}
                readOnly={disabled} aria-disabled={disabled || undefined} aria-describedby={describedBy} aria-invalid={localError ? true : undefined}
                placeholder={vlog ? '예: 둘째 문단을 줄이고 산책 이야기를 더 해 줘' : '예: 둘째 문단을 줄이고 국물 이야기를 더 해 줘'}
                onChange={(e) => { setText(e.target.value); saveFeedbackDraft(draftStorageKey, e.target.value); if (localError) setLocalError(null); }} />
      <div className="feedback-foot">
        <span className={count > FEEDBACK_MAX ? 'field-error small' : 'field-count small'} id={`${id}-count`}>{count}/{FEEDBACK_MAX}자</span>
      </div>
      <p className="visually-hidden" role="status">{announce}</p>
      {localError && <p className="field-error" id={`${id}-error`}>{localError}</p>}
      {drafting ? (
        <p className="muted" id={`${id}-lock`}>
          {slow
            ? SLOW_DRAFT_TEXT
            : elsewhere ? '다른 곳에서 초안을 만들고 있어요. 끝나면 새 버전을 열어요.'
              : '초안 만드는 중이에요. 몇 분 걸릴 수 있어요. 끝나면 새 버전을 열어요.'}
        </p>
      ) : null}
      {poll?.outcome === 'failed' && draftError && !drafting && <Notice>초안을 만들지 못했어요: {draftError}</Notice>}
      {error && <Notice>{error.local ? error.message : errorText(error, 'revise')}</Notice>}
      <div className="form-actions">
        <button type="submit" className="btn btn-primary" aria-disabled={disabled || undefined} aria-describedby={blocked ? `${id}-lock` : undefined}>{busy ? '보내는 중…' : '의견대로 다시 쓰기'}</button>
      </div>
      </div>
    </form>
  );
}

/* 의견으로 만든 새 버전을 열 때 넘기는 표시. 화면은 버전마다 key로 새로 그려지므로(App.jsx) 상태 대신 여기 둔다 */
const revised = { key: null };

/* 이미 읽은 다른 버전의 보고서. 버전을 옮겨도(화면이 새로 그려져도) 같은 버전을 다시 읽지 않는다. 못 읽은 것은 넣지 않는다 */
const reportCache = new Map();

export function DraftPage({ reviews, accessToken, reviewId, version }) {
  const [data, setData] = useState(null); /* { review, drafts, draft } */
  const [error, setError] = useState(null);
  const [editing, setEditing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState(null);
  const [confirming, setConfirming] = useState(false);
  const [confirmBusy, setConfirmBusy] = useState(false);
  const [confirmError, setConfirmError] = useState(null);
  const [flashed] = useState(() => peekFlash()); /* 앞 버전을 지우고 넘어왔으면 그 알림 */
  const [notice, setNotice] = useState(() => flashed?.text ?? '');
  useEffect(() => { clearFlash(); }, []);
  const [deleting, setDeleting] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [reviseBusy, setReviseBusy] = useState(false);
  const [reviseError, setReviseError] = useState(null);
  const [arrived] = useState(() => revised.key === `${reviewId}/${version}`); /* 의견으로 만든 뒤 연 버전인지 */
  const [reports, setReports] = useState({}); /* 이 화면에서 새로 읽은 다른 버전의 보고서 { 'reviewId:version': editorReport }. 읽은 것은 reportCache에도 둔다 */
  const titleRef = useRef(null);
  const requested = useRef(new Set());
  const here = useRef(true); /* 이 버전의 화면이 열려 있는지 */
  useEffect(() => { here.current = true; return () => { here.current = false; }; }, []);
  const unsavedEdit = useRef(false); /* 저장하지 않은 고침이 있는지 */
  unsavedEdit.current = editing && dirty;
  const sent = useRef(false); /* 이 화면에서 의견을 보냈는지. 다른 곳에서 시작한 생성이 끝나면 안내 없이 새 버전만 연다 */
  const selectId = useId();
  /* 고른 버전은 "열기"를 눌러야 연다. select의 change마다 옮기면 키보드 ↑·↓가 누를 때마다 화면을 바꾼다(WCAG 3.2.2) */
  const [picked, setPicked] = useState(version);
  useEffect(() => { setPicked(version); }, [version]);

  const load = useCallback(async () => {
    setError(null);
    try {
      const [review, drafts, draft] = await Promise.all([reviews.get(reviewId), reviews.drafts(reviewId), reviews.draft(reviewId, version)]);
      if (draft?.editorReport) reportCache.set(`${reviewId}:${version}`, draft.editorReport);
      setData({ review, drafts: drafts ?? [], draft });
    } catch (e) {
      setError(e);
    }
  }, [reviews, reviewId, version]);

  useEffect(() => { load(); }, [load]);
  useEffect(() => { if (arrived) revised.key = null; }, [arrived]);
  /* 의견으로 새 버전이 열렸으면 포커스를 새 버전 제목으로(안 옮기면 화면이 바뀌며 포커스가 body로 간다) */
  const ready = !!data;
  useEffect(() => { if ((arrived || flashed) && ready) titleRef.current?.focus(); }, [arrived, flashed, ready]);
  useFocusPicked(titleRef, ready);
  /* 키보드 포커스가 위 머리와 한 줄 메뉴에 가려지지 않게 한다. 이 화면에는 아래 고정 바가 없다 */
  const narrow = useIsNavNarrow();
  useEffect(() => keepFocusClear(null), [ready, narrow]);
  const seenKey = userStorageKey(SEEN_KEY, accessToken);
  useEffect(() => { if (data?.draft) rememberSeen(reviewId, version, seenKey); }, [!!data?.draft, reviewId, version, seenKey]);

  const setReview = useCallback((review) => setData((d) => (d ? { ...d, review: { ...d.review, ...review, photos: review?.photos ?? d.review.photos } } : d)), []);
  const { poll, restart } = useDraftPolling(reviews, data?.review, setReview, (next) => {
    revised.key = sent.current ? `${reviewId}/${next.latestDraftVersion}` : null;
    sent.current = false;
    navigate(draftPath(reviewId, next.latestDraftVersion));
  });

  /* 리뷰 화면에서 올리던 사진을 이어 보낸다. 한 장이 끝날 때마다 새로 생긴 사진만 더한다(사진 배치에서 바꾸는 중인 값은 그대로) */
  const upload = useUploads(reviewId);
  const sum = summary(upload.queue);
  const locked = isLocked(data?.review.status);
  useSendUploads(reviewId, { on: !locked, reviews, onUploaded: () => {} });
  const progress = `${upload.uploaded}/${sum.total}`;
  const lastProgress = useRef(progress);
  useEffect(() => {
    if (!ready || lastProgress.current === progress) return;
    lastProgress.current = progress;
    reviews.get(reviewId).then(({ photos = [] }) => setData((d) => {
      const had = d.review.photos ?? [];
      return { ...d, review: { ...d.review, photos: [...had, ...photos.filter((p) => !had.some((h) => h.photoId === p.photoId))] } };
    })).catch(() => {});
  }, [ready, progress, reviews, reviewId]);
  useEffect(() => setLeaveGuard((to) => (parseRoute(to).id === reviewId ? null : dropUploadsAsk(reviewId))), [reviewId]);
  useUnloadWarning(sum.active || (editing && dirty));

  const form = useMemo(() => formFromReview(data?.review), [data?.review]);
  useReviewNav(data && {
    drafts: draftEntries(data.drafts), run: runState(data.review),
    fields: fieldEntries(form, {
      photos: { count: data.review.photos?.length ?? 0, active: sum.active, failed: sum.failed }, readOnly: locked, hasSponsor: sponsorChoice(form) !== SPONSOR_NONE,
    }),
  });

  /*
   * 목록 항목에 ownerFeedback 요약이 있으면 그것을 쓰고(서버 T-40bu 뒤), 없는 버전만 보고서를 한 번씩 읽는다.
   * 못 읽으면 그 버전은 한 줄 없이
   */
  const versions = data?.drafts.filter((d) => d.ownerFeedback === undefined).map((d) => d.version).join(',');
  useEffect(() => {
    if (!versions) return undefined;
    const missing = versions.split(',').map(Number).filter((v) => v !== version && !requested.current.has(`${reviewId}:${v}`) && !reportCache.has(`${reviewId}:${v}`));
    if (missing.length === 0) return undefined;
    missing.forEach((v) => requested.current.add(`${reviewId}:${v}`));
    let active = true;
    Promise.allSettled(missing.map((v) => reviews.draft(reviewId, v))).then((results) => {
      if (!active) return;
      active = false;
      setReports((r) => {
        const next = { ...r };
        results.forEach((res, i) => {
          const key = `${reviewId}:${missing[i]}`;
          const report = res.status === 'fulfilled' ? res.value?.editorReport ?? null : null;
          if (report) reportCache.set(key, report);
          next[key] = report;
        });
        return next;
      });
    });
    /* 끝나기 전에 떠나면 다음에 다시 읽게 표시를 지운다 */
    return () => {
      if (!active) return;
      active = false;
      missing.forEach((v) => requested.current.delete(`${reviewId}:${v}`));
    };
  }, [versions, version, reviews, reviewId]);

  const save = async (body, markClean) => {
    setSaving(true);
    setSaveError(null);
    try {
      const draft = await reviews.saveDraft(reviewId, version, body);
      markClean();
      setData((d) => ({ ...d, draft }));
      setEditing(false);
      reportCache.delete(`${reviewId}:${version}`);
      if (draft?.editorReport) reportCache.set(`${reviewId}:${version}`, draft.editorReport);
      setReports((r) => ({ ...r, [`${reviewId}:${version}`]: draft?.editorReport ?? null }));
      setNotice('초안을 저장했어요.');
    } catch (e) {
      setSaveError(e);
    } finally {
      setSaving(false);
    }
  };

  const confirm = async () => {
    setConfirmBusy(true);
    setConfirmError(null);
    try {
      await uploads.dropDraftAfter(reviewId, () => reviews.confirmDraft(reviewId, version));
      setConfirming(false);
      await load();
      setNotice(`이 초안으로 확정했어요. 이제 ${isVlog(data?.review) ? `vlog 전체(${DAY_WHAT}` : '리뷰 전체(포인트'}·사진·초안)가 읽기 전용이에요.`);
    } catch (e) {
      setConfirmError(e);
    } finally {
      setConfirmBusy(false);
    }
  };

  const revise = async (body) => {
    setReviseBusy(true);
    setReviseError(null);
    try {
      photoSaves.press(reviewId);
      const held = REVISE_HELD_TEXT[await photoSaves.settled(reviewId)];
      /* 기다리는 사이 떠났거나 초안을 고치기 시작했으면 보내지 않는다. 고침이 있으면 의견 칸이 까닭을 보인다 */
      if (!here.current || unsavedEdit.current) return false;
      if (held) {
        setReviseError({ local: true, message: held });
        return false;
      }
      const review = await uploads.dropDraftAfter(reviewId, () => reviews.reviseDraft(reviewId, version, body));
      setEditing(false);
      setNotice('');
      sent.current = true;
      setReview(review ?? { draftingYn: 'Y' });
      restart();
      return true;
    } catch (e) {
      if (e?.code === 'REVIEW017') {
        /* 다른 탭·기기가 이미 시작한 생성이다. 끝나면 새 버전을 따라가도록 생성 중으로 보고 기다린다 */
        sent.current = false;
        setEditing(false);
        setReview({ draftingYn: 'Y' });
        restart();
        return false;
      }
      setReviseError(e);
      return false;
    } finally {
      setReviseBusy(false);
    }
  };

  if (error) {
    return (
      <section className="card">
        <Link to={reviewPath(reviewId)} className="back-link">← 리뷰로</Link>
        <Notice action={<button type="button" className="btn btn-secondary" onClick={load}>다시 시도</button>}>
          초안을 불러오지 못했어요. {errorText(error)}
        </Notice>
      </section>
    );
  }
  if (!data) return <section className="card card-loading"><ProgressBar label="초안 불러오는 중" /><p className="muted">불러오는 중…</p></section>;

  const { review, drafts, draft } = data;
  const photos = review.photos ?? [];
  const latestDraft = latestVersion(drafts, review.latestDraftVersion);
  const drafting = review.draftingYn === 'Y';
  const editable = draft.status === 'DRAFT' && !locked;
  const confirmLock = drafting ? '초안을 만드는 중이라 끝난 뒤 확정하거나 지울 수 있어요.' : sum.active ? '사진을 올리는 중이라 다 올린 뒤 확정할 수 있어요.' : '';
  const checkErrors = draftCheckErrors(confirmError);
  const view = draftReportView(draft.editorReport, review);
  const warnings = confirmWarningView(draft.editorReport);
  const kept = drafts.map((d) => d.version); /* 남은 버전. 여기 없는 번호는 지운 버전 */
  const optionText = (d) => [versionOptionLabel(d, optionReport(d), kept), usageTotalLine(d.usageTotal)].filter(Boolean).join(' · ');
  const fork = forkLine(draft.editorReport, kept);
  const del = draftDeleteState({ reviewStatus: review.status, draftStatus: draft.status, drafting });
  /* 지우면 남은 최신 버전, 없으면 리뷰 화면. 화면이 새로 그려지므로 알림은 flash로 넘긴다 */
  const onDeleted = () => {
    const to = afterDraftDeletePath(reviewId, drafts, version);
    reportCache.delete(`${reviewId}:${version}`);
    setFlash(draftDeletedText(version, to !== reviewPath(reviewId)));
    navigate(to, { replace: true, force: true });
  };
  const pickedDraft = drafts.find((d) => d.version === picked);
  const setPhotos = (change) => setData((d) => (d ? { ...d, review: { ...d.review, photos: change(d.review.photos ?? []) } } : d));
  function optionReport(d) {
    if (d.version === version) return draft.editorReport;
    if (d.ownerFeedback !== undefined) return { ownerFeedback: d.ownerFeedback };
    return reports[`${reviewId}:${d.version}`] ?? reportCache.get(`${reviewId}:${d.version}`);
  }

  const tools = (
    <>
      <div className="draft-toolbar">
        <div className="version-pick">
          <label className="field-label" htmlFor={selectId}>버전</label>
          <select id={selectId} className="input select version-select" value={picked} disabled={editing}
                  title={pickedDraft ? optionText(pickedDraft) : undefined}
                  onChange={(e) => setPicked(Number(e.target.value))}>
            {drafts.map((d) => (
              <option key={d.version} value={d.version} title={optionText(d)}>{optionText(d)}</option>
            ))}
          </select>
          <button type="button" className="btn btn-secondary" disabled={editing || picked === version}
                  onClick={() => navigate(draftPath(reviewId, picked))}>열기</button>
        </div>
        {editable && !editing && (
          <>
            <button type="button" className="btn btn-secondary" onClick={() => { setNotice(''); setSaveError(null); setEditing(true); }}>고치기</button>
            <button type="button" className="btn btn-primary" aria-disabled={confirmLock ? true : undefined} aria-describedby={confirmLock ? 'confirm-lock' : undefined}
                    onClick={() => { if (confirmLock) return; setConfirmError(null); setConfirming(true); }}>이 초안으로 확정</button>
          </>
        )}
        {del.show && !editing && (
          <button type="button" className="btn btn-text btn-danger-text" aria-disabled={del.reason ? true : undefined}
                  aria-describedby={del.reason ? 'confirm-lock' : undefined}
                  onClick={() => { if (!del.reason) setDeleting(true); }}>이 초안 지우기</button>
        )}
      </div>
      {fork && <p className="muted small fork-line">{fork}</p>}
      {pickedDraft && !(picked === version && fork) && <p className="version-line muted small">{optionText(pickedDraft)}</p>}
      {confirmLock && editable && <p className="lock-reason" id="confirm-lock">{confirmLock}</p>}
      {upload.autoDraft && <Notice tone="info">사진을 다 올린 뒤 만들기로 한 초안은 리뷰 화면으로 돌아가면 시작해요.</Notice>}
      <UsageBox usage={draft.editorReport?.usage} total={draft.usageTotal} />
      <MissingMenusWarning menus={view.missingMenus} editable={editable} />
      {view.menuFill && <p className="muted small menu-fill">{view.menuFill}</p>}
      {draft.status === 'CONFIRMED' && <Notice tone="info">{review.status === 'CONFIRMED' ? '확정한 초안이에요. 리뷰 전체가 읽기 전용이에요.' : `확정한 초안이에요. ${lockedNotice(review.status)}`}</Notice>}
      {locked && draft.status !== 'CONFIRMED' && <Notice tone="info">{review.status === 'CONFIRMED' ? '이 리뷰는 다른 버전으로 확정했어요. 이 초안은 볼 수만 있어요.' : lockedNotice(review.status)}</Notice>}
      {arrived && <Notice tone="info">의견대로 고친 {version}번째 초안이에요. 앞 버전은 그대로 남아 있어요.</Notice>}
      {notice && <Notice tone="info">{notice}</Notice>}
      {confirmError && !confirming && (
        <Notice>
          {checkErrors.length > 0 ? (
            <>
              <p>확정 전 검사를 통과하지 못했어요. 초안을 고친 뒤 다시 확정해 주세요.</p>
              <ul className="failure-list">{checkErrors.map((c) => <li key={c.code}><b>{c.label}</b>{c.detail ? `: ${c.detail}` : ''}</li>)}</ul>
            </>
          ) : errorText(confirmError)}
        </Notice>
      )}
    </>
  );

  return (
    <div className="stack">
      <section className="card">
        <Link to={reviewPath(reviewId)} className="back-link">← {review.storeName}</Link>
        <div className="page-head">
          <h1 className="page-title" ref={titleRef} tabIndex={-1}>{version}번째 초안</h1>
          <span className={`chip chip-${String(draft.status).toLowerCase()}`}>{DRAFT_STATUS_LABELS[draft.status] ?? draft.status}</span>
          {drafting && poll?.outcome === 'wait' && <ProgressBar label="의견대로 다시 쓰는 중" placement="inline" className="head-progress" />}
        </div>
        {!narrow && tools}
      </section>
      {narrow && (
        <>
          <NavSlot />
          <section className="card" aria-label="초안 도구">{tools}</section>
        </>
      )}
      <Report report={draft.editorReport} view={view} versions={kept} />
      <PhotoPlan reviews={reviews} reviewId={reviewId} report={draft.editorReport} photos={photos} accessToken={accessToken} vlog={isVlog(review)}
                 readOnly={locked} setPhotos={setPhotos} starting={reviseBusy} />
      <DroppedWarning dropped={view.dropped} />
      {editing ? (
        <DraftEditor draft={draft} vlog={isVlog(review)} photos={photos} accessToken={accessToken} saving={saving} saveError={saveError}
                     onSave={save} onDirty={setDirty} onCancel={() => { setEditing(false); setSaveError(null); }} />
      ) : (
        <>
          <DraftMetaView tags={draftTags(draft)} cover={draft.coverPhotoId ?? null} photos={photos} editable={editable} />
          <CopyToBlog vlog={isVlog(review)} reviewId={reviewId} version={version} draft={draft} photos={photos} accessToken={accessToken} />
          <article className="card blog-preview" aria-labelledby="preview-title">
            <p className="muted small">블로그에 보일 모양 미리보기</p>
            <h2 className="blog-title" id="preview-title">{draft.title}</h2>
            {(draft.blocks ?? []).map((b, i) => <BlockView key={i} block={b} photos={photos} accessToken={accessToken} coverFile={coverFileName(draft.coverPhotoId, photos)} />)}
          </article>
        </>
      )}
      <FeedbackForm accessToken={accessToken} vlog={isVlog(review)} reviewId={reviewId} version={version} latest={latestDraft} onOpenLatest={() => navigate(draftPath(reviewId, latestDraft))} drafting={drafting} elsewhere={drafting && !sent.current} poll={poll} draftError={review.draftError} busy={reviseBusy} error={reviseError}
                    blocked={feedbackBlockReason({ reviewConfirmed: locked, draftStatus: draft.status, drafting, uploading: sum.active, dirty: editing && dirty })}
                    onSubmit={revise} />
      {deleting && (
        <DraftDeleteDialog reviews={reviews} reviewId={reviewId} version={version} title={draft.title}
                           onClose={() => setDeleting(false)} onDeleted={onDeleted} />
      )}
      {confirming && (
        <Modal
          title="이 초안으로 확정할까요?"
          busy={confirmBusy}
          onClose={() => setConfirming(false)}
          actions={(
            <>
              <button type="button" className="btn btn-secondary" aria-disabled={confirmBusy || undefined}
                      onClick={() => { if (!confirmBusy) setConfirming(false); }}>취소</button>
              <button type="button" className="btn btn-primary" aria-disabled={confirmBusy || undefined}
                      onClick={() => { if (!confirmBusy) confirm(); }}>{confirmBusy ? '확정하는 중…' : warnings.count > 0 ? '그래도 확정' : '확정'}</button>
            </>
          )}
        >
          <p>{version}번째 초안으로 확정하면 이 {isVlog(review) ? `vlog의 ${DAY_WHAT}` : '리뷰의 포인트'}·사진·초안을 더 고칠 수 없어요.</p>
          {view.missingMenus.length > 0 && <p className="inline-warning"><span aria-hidden="true">! </span>본문에 빠진 메뉴가 있어요: {view.missingMenus.join(', ')}. 그래도 확정할까요?</p>}
          {warnings.count > 0 && (
            <div className="inline-warning confirm-warning" id="confirm-warning">
              <p><b><span aria-hidden="true">! </span>남은 문제 {warnings.count}건이 있어요. 읽어 보고 정해 주세요.</b></p>
              <ul className="failure-list">{warnings.lines.map((l, i) => <li key={i}>{l.text}</li>)}</ul>
            </div>
          )}
          {view.dropped.length > 0 && <p className="inline-warning"><span aria-hidden="true">! </span>{DROPPED_WARNING}. 웹 정보 {view.dropped.length}건을 본문에서 확인해 주세요.</p>}
          {confirmError && <Notice>{checkErrors.length > 0 ? `검사를 통과하지 못했어요: ${checkErrors.map((c) => c.label).join(', ')}` : errorText(confirmError)}</Notice>}
        </Modal>
      )}
    </div>
  );
}
