/**
 * @파일명 : PostEditor
 * @설명 : 글 쓰기와 고치기(/manage/posts/new, /manage/posts/<postId>). 왼쪽은 입력칸과 마크다운 원문, 오른쪽은
 *        공개 글 화면과 같은 렌더러(Mermaid, 콜아웃 포함)로 그린 미리보기다. 좁은 화면에서는 탭으로 오간다.
 *        저장(초안 저장), 발행, 숨김, 초안으로 되돌리기를 하고, 저장하지 않은 내용이 있으면 떠나기 전에 묻는다.
 */
import { cloneElement, lazy, Suspense, useDeferredValue, useEffect, useReducer, useRef, useState } from 'react';
import { DatePicker, errorMessage } from '@myworld/ui-common';
import { absolute } from '../../api.js';
import { assetPath } from '../../admin/postApi.js';
import {
  ACTION_STATUS, DONE_MESSAGE, LEAVE_MESSAGE, STATUS, adminListPath, apiFailure, dateToIso, editorPath, editorReducer,
  NOTICE_ID, failureFocusTarget, fieldAria, firstInvalidField, hasErrors, initialEditorState, isDirty, isoToDate, publishDateLabel, statusActions, toInput,
  validate,
} from '../../admin/postEditor.js';
import { Link, navigate, setLeaveGuard } from '../../router.jsx';
import { StateNotice } from '../StateNotice.jsx';

const Markdown = lazy(() => import('../../markdown/Markdown.jsx').then((m) => ({ default: m.Markdown })));

const describe = (err) => errorMessage(err, '잠시 후 다시 시도해 주세요.');

export function PostEditor({ posts, postId, dark }) {
  const [state, dispatch] = useReducer(editorReducer, initialEditorState);
  const [codes, setCodes] = useState({ categories: [], series: [] });
  const [view, setView] = useState('write');
  const [focusRequest, setFocusRequest] = useState(null);
  const { post, form, saved, errors, notice, message, pending, publishDate, loading } = state;
  const dirty = isDirty(form, saved);
  const dirtyRef = useRef(dirty);
  dirtyRef.current = dirty;

  useEffect(() => {
    Promise.all([posts.categories(), posts.series()])
      .then(([categories, series]) => setCodes({ categories, series }))
      .catch(() => setCodes({ categories: [], series: [] }));
  }, [posts]);

  /* 주소의 글을 불러온다. 방금 만든 글로 주소만 바뀐 경우는 이미 가진 글이라 다시 부르지 않는다 */
  const loadedId = post?.postId ?? null;
  useEffect(() => {
    if (!postId) {
      if (loadedId) dispatch({ type: 'reset' });
      return undefined;
    }
    if (postId === loadedId) return undefined;
    let cancelled = false;
    dispatch({ type: 'load' });
    posts.get(postId)
      .then((p) => { if (!cancelled) dispatch({ type: 'loaded', post: p }); })
      .catch((err) => { if (!cancelled) dispatch({ type: 'loadFailed', notice: apiFailure(err, describe) }); });
    return () => { cancelled = true; };
    // 주소가 바뀔 때만 다시 부른다
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [posts, postId]);

  useEffect(() => {
    document.title = `${postId ? '글 고치기' : '새 글'} — myworld Blog`;
  }, [postId]);

  /* 앱 안 이동과 탭 닫기 모두 저장하지 않은 내용이 있으면 묻는다 */
  useEffect(() => {
    const release = setLeaveGuard(() => !dirtyRef.current || window.confirm(LEAVE_MESSAGE));
    const onBeforeUnload = (e) => {
      if (!dirtyRef.current) return;
      e.preventDefault();
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => {
      release();
      window.removeEventListener('beforeunload', onBeforeUnload);
    };
  }, []);

  /* 저장이나 발행이 막히면 쓰기 화면으로 돌아가 첫 문제 칸에 포커스를 둔다. 칸이 그려진 뒤에 옮긴다.
     칸이 없는 오류 안내 상자는 폼 맨 위에 있어서 포커스가 아래 칸으로 가도 첫 화면에 보이고, role="alert"로 읽힌다.
     칸 오류 없이 안내 상자만 있으면 안내 상자에 포커스를 두고 화면 안으로 스크롤한다 */
  useEffect(() => {
    if (!focusRequest) return;
    /* 발행일 칸은 DatePicker가 id를 연도 조각에 붙여서 id로 찾으면 바로 첫 입력이다 */
    const target = document.getElementById(focusRequest.field);
    target?.focus();
    if (focusRequest.field === NOTICE_ID) target?.scrollIntoView?.({ block: 'nearest' });
  }, [focusRequest]);

  const focusField = (field) => {
    if (!field) return;
    setView('write');
    setFocusRequest({ field });
  };

  const deferredBody = useDeferredValue(form.body);
  const deferredSlug = useDeferredValue(form.slug.trim());

  if (loading) return <p className="state-loading">불러오는 중…</p>;
  if (postId && !post && notice) {
    return (
      <StateNotice title={notice.title} body={notice.body} alert>
        <button type="button" className="button-primary" onClick={() => navigate('/manage')}>글 목록 보기</button>
      </StateNotice>
    );
  }

  const change = (field) => (e) => dispatch({ type: 'change', field, value: e.target.value });
  const status = post?.status ?? STATUS.DRAFT;
  const actions = post ? statusActions(status) : { publish: true, draft: false, hide: false };

  /* 바뀐 내용이 있거나 새 글이면 먼저 저장하고, 그다음 상태를 바꾼다. 둘째 단계가 실패해도 저장한 글은 남는다 */
  const run = async (kind) => {
    const needsSave = !post || dirty;
    if (needsSave) {
      const found = validate(form);
      if (hasErrors(found)) {
        dispatch({ type: 'invalid', errors: found });
        focusField(firstInvalidField(found));
        return;
      }
    }
    dispatch({ type: 'request', kind });
    try {
      let current = post;
      if (needsSave) {
        const sent = form;
        current = current ? await posts.update(current.postId, toInput(sent)) : await posts.create(toInput(sent));
        dispatch({ type: 'saved', post: current, sent });
        if (!post) navigate(editorPath(current.postId), { replace: true, force: true });
      }
      if (kind !== 'save') {
        current = await posts.setStatus(current.postId, ACTION_STATUS[kind], kind === 'publish' ? publishDate : '');
        dispatch({ type: 'saved', post: current });
      }
      dispatch({ type: 'done', message: DONE_MESSAGE[kind] });
    } catch (err) {
      const failure = apiFailure(err, describe);
      dispatch({ type: 'failed', failure });
      focusField(failureFocusTarget(failure));
    }
  };

  const seriesOptions = codes.series.filter((s) => s.useYn === 'Y' || s.code === form.seriesCode);
  const categoryOptions = codes.categories.filter((c) => c.useYn === 'Y' || c.code === form.categoryCode);
  const busy = pending !== '';

  return (
    <div className="editor">
      <div className="editor-head">
        <div>
          <Link to={adminListPath('')} className="editor-back">← 글 목록</Link>
          <h1 className="manage-title">{post ? '글 고치기' : '새 글'}</h1>
        </div>
        <div className="editor-state">
          <span className={`status-badge status-${status.toLowerCase()}`}>{post?.statusName ?? '새 초안'}</span>
          {post && <span className="editor-date">{publishDateLabel(post)}</span>}
          {post?.public && post.publicUrl && (
            <a href={post.publicUrl} className="pill-button" target="_blank" rel="noreferrer noopener">글 보기 ↗</a>
          )}
        </div>
      </div>

      <div className="editor-switch" role="tablist" aria-label="편집 화면">
        <button type="button" role="tab" aria-selected={view === 'write'} className={view === 'write' ? 'active' : ''} onClick={() => setView('write')}>쓰기</button>
        <button type="button" role="tab" aria-selected={view === 'preview'} className={view === 'preview' ? 'active' : ''} onClick={() => setView('preview')}>미리보기</button>
      </div>

      <div className={`editor-grid show-${view}`}>
        <form className="editor-form" onSubmit={(e) => { e.preventDefault(); run('save'); }} noValidate>
          {notice && <StateNotice id={NOTICE_ID} title={notice.title} body={notice.body} alert />}

          <Field id="title" label="제목" error={errors.title}>
            <input id="title" value={form.title} onChange={change('title')} maxLength={200} />
          </Field>
          <Field id="slug" label="주소" hint="영문 소문자, 숫자, 하이픈. 독자 주소는 /posts/<주소> 입니다." error={errors.slug}>
            <input id="slug" value={form.slug} onChange={change('slug')} maxLength={120} autoCapitalize="off" spellCheck={false} />
          </Field>
          <Field id="summary" label="요약" error={errors.summary}>
            <textarea id="summary" rows={2} value={form.summary} onChange={change('summary')} />
          </Field>
          <div className="field-row">
            <Field id="categoryCode" label="카테고리" error={errors.categoryCode}>
              <select id="categoryCode" value={form.categoryCode} onChange={change('categoryCode')}>
                <option value="">고르기</option>
                {categoryOptions.map((c) => <option key={c.code} value={c.code}>{c.name}</option>)}
              </select>
            </Field>
            <Field id="seriesCode" label="시리즈" error={errors.seriesCode}>
              <select id="seriesCode" value={form.seriesCode} onChange={change('seriesCode')}>
                <option value="">없음</option>
                {seriesOptions.map((s) => <option key={s.code} value={s.code}>{s.title}</option>)}
              </select>
            </Field>
          </div>
          <div className="field-row">
            {form.seriesCode && (
              <Field id="seriesOrder" label="시리즈 순서" error={errors.seriesOrder}>
                <input id="seriesOrder" inputMode="numeric" value={form.seriesOrder} onChange={change('seriesOrder')} />
              </Field>
            )}
            <Field id="prNumber" label="PR 번호" error={errors.prNumber}>
              <input id="prNumber" inputMode="numeric" value={form.prNumber} onChange={change('prNumber')} />
            </Field>
          </div>
          <Field id="tags" label="태그" hint="쉼표로 나눕니다. 10개까지." error={errors.tags}>
            <input id="tags" value={form.tags} onChange={change('tags')} />
          </Field>
          <Field id="body" label="본문 (Markdown)" error={errors.body}>
            <textarea id="body" className="editor-body" value={form.body} onChange={change('body')} spellCheck={false} />
          </Field>

          {actions.publish && post && (
            <Field
              id="publishDate"
              label="발행일 (선택)"
              group
              error={errors.publishDate}
              hint={post.publishDate
                ? `비워 두면 처음 발행한 날짜(${post.publishDate})를 그대로 씁니다.`
                : '비워 두면 발행하는 오늘 날짜를 씁니다.'}
            >
              <DatePicker id="publishDate" mode="date" selected={isoToDate(publishDate)} onChange={(d) => dispatch({ type: 'publishDate', value: dateToIso(d) })} />
            </Field>
          )}

          <div className="editor-actions">
            <span className="editor-message" role="status">
              {message || (dirty ? '저장하지 않은 변경이 있어요.' : '')}
            </span>
            {actions.hide && <button type="button" className="pill-button" disabled={busy} onClick={() => run('hide')}>{pending === 'hide' ? '숨기는 중…' : '숨기기'}</button>}
            {actions.draft && <button type="button" className="pill-button" disabled={busy} onClick={() => run('draft')}>{pending === 'draft' ? '되돌리는 중…' : '초안으로'}</button>}
            <button type="submit" className="pill-button" disabled={busy || (post && !dirty)}>
              {pending === 'save' ? '저장 중…' : status === STATUS.PUBLISHED ? '변경 저장' : '초안 저장'}
            </button>
            {actions.publish && (
              <button type="button" className="button-primary" disabled={busy} onClick={() => run('publish')}>
                {pending === 'publish' ? '발행 중…' : '발행'}
              </button>
            )}
          </div>
        </form>

        <section className="editor-preview" aria-label="미리보기">
          <p className="editor-preview-label">미리보기</p>
          <article className="post">
            <h1 className="editor-preview-title">{form.title || '제목 없음'}</h1>
            {form.summary.trim() && <p className="summary-box">{form.summary}</p>}
            {deferredBody.trim() ? (
              <Suspense fallback={<p className="state-loading">본문을 그리는 중…</p>}>
                <Markdown source={deferredBody} assetBase={absolute(assetPath(deferredSlug))} dark={dark} />
              </Suspense>
            ) : <p className="state-empty">본문을 쓰면 여기에 독자 화면처럼 보입니다.</p>}
          </article>
        </section>
      </div>
    </div>
  );
}

/*
 * 입력칸 하나. 문제가 있으면 칸에 aria-invalid 와 오류 문구 연결을 붙이고, 칸 아래에 오류색 문구를 보인다.
 * group이면 칸이 날짜 조각처럼 입력 여러 개라 role="group"으로 감싸 label을 묶음 이름으로 준다.
 * 오류 속성은 묶음이 아니라 안쪽 DatePicker에 주고, DatePicker가 조각 input 모두에, id를 연도 조각에 붙인다.
 * label의 htmlFor는 그대로 두어 라벨을 누르면 연도 조각으로 간다.
 */
function Field({ id, label, hint, error, group = false, children }) {
  const input = cloneElement(children, fieldAria(id, { error, hint }));
  return (
    <div className="field">
      <label className="field-label" htmlFor={id} id={group ? `${id}-label` : undefined}>{label}</label>
      {group ? <div role="group" aria-labelledby={`${id}-label`}>{input}</div> : input}
      {error ? (
        <p className="field-error" id={`${id}-error`}>
          <span className="field-error-icon" aria-hidden="true">!</span>
          <span><span className="sr-only">오류: </span>{error}</span>
        </p>
      ) : hint && <p className="field-hint" id={`${id}-hint`}>{hint}</p>}
    </div>
  );
}
