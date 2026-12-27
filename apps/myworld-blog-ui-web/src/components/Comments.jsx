/**
 * @파일명 : Comments
 * @설명 : 글 아래 댓글. 로그인 없이 닉네임과 비밀번호로 쓰고, 같은 비밀번호로 고치거나 지운다.
 *        답글은 한 단계까지 보이고(서버가 정리), 작성 시각·개수·상태 문구도 서버 값을 그대로 쓴다.
 *        website 칸은 사람 눈에 안 보이는 스팸 덫이다. 채워서 오면 서버가 거절한다.
 */
import { useCallback, useEffect, useState } from 'react';
import { errorMessage } from '@myworld/ui-common';
import { blogApi } from '../api.js';
import { loadCommentName, saveCommentName } from '../lib/commentName.js';

export function Comments({ slug, nameKey }) {
  const [data, setData] = useState(null);
  const [error, setError] = useState('');
  const [replyTo, setReplyTo] = useState(null);

  const load = useCallback(() => {
    blogApi.comments(slug)
      .then((d) => { setData(d); setError(''); })
      .catch((err) => setError(errorMessage(err, '댓글을 불러오지 못했습니다.')));
  }, [slug]);

  useEffect(() => { setData(null); setReplyTo(null); load(); }, [load]);

  /* 답글의 답글은 서버가 같은 부모 아래로 붙이고 '@이름'을 앞에 단다. 그래서 누른 댓글의 id를 그대로 보낸다 */
  const toggleReply = (top, target) => setReplyTo(replyTo?.target === target.id ? null : { top: top.id, target: target.id, name: target.authorName });

  return (
    <section className="comments" aria-label="댓글">
      <h2>댓글 {data ? <span className="count">{data.count}</span> : null}</h2>
      {data && !data.open
        ? <p className="comment-closed">지금은 댓글을 받지 않습니다.</p>
        : <CommentForm slug={slug} nameKey={nameKey} onDone={load} />}
      {error && <p className="state-error" role="alert"><span className="field-error-icon" aria-hidden="true">!</span>{error}</p>}
      {!data && !error && <p className="state-loading">댓글을 불러오는 중…</p>}
      {data && data.comments.length === 0 && <p className="state-empty">첫 댓글을 남겨 주세요.</p>}
      {data && data.comments.length > 0 && (
        <ul className="comment-list">
          {data.comments.map((c) => (
            <li key={c.id}>
              <CommentItem comment={c} onChanged={load} onReply={() => toggleReply(c, c)} />
              {(c.replies?.length > 0 || replyTo?.top === c.id) && (
                <ul className="comment-replies">
                  {c.replies?.map((r) => (
                    <li key={r.id}>
                      <CommentItem comment={r} onChanged={load} onReply={() => toggleReply(c, r)} />
                    </li>
                  ))}
                  {replyTo?.top === c.id && (
                    <li>
                      <CommentForm key={replyTo.target} slug={slug} nameKey={nameKey} parentId={replyTo.target} replyName={replyTo.name} compact onDone={() => { setReplyTo(null); load(); }} onCancel={() => setReplyTo(null)} />
                    </li>
                  )}
                </ul>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function CommentItem({ comment, onChanged, onReply }) {
  const [mode, setMode] = useState('');
  const [password, setPassword] = useState('');
  const [body, setBody] = useState(comment.body);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  if (comment.deleted) {
    return <div className="comment comment-deleted">삭제된 댓글입니다.</div>;
  }

  const close = () => { setMode(''); setPassword(''); setError(''); setBody(comment.body); };
  const submit = (e) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    const call = mode === 'edit' ? blogApi.editComment(comment.id, password, body) : blogApi.deleteComment(comment.id, password);
    call
      .then(() => { close(); onChanged(); })
      .catch((err) => setError(errorMessage(err, mode === 'edit' ? '고치지 못했습니다.' : '지우지 못했습니다.')))
      .finally(() => setBusy(false));
  };

  return (
    <div className="comment">
      <div className="comment-head">
        <strong>{comment.authorName}</strong>
        {comment.member && <span className="comment-badge">회원</span>}
        <span className="comment-time">{comment.createdText}{comment.edited ? ' · 수정됨' : ''}</span>
      </div>
      {mode === 'edit' ? null : <p className="comment-body">{comment.body}</p>}
      {mode === '' && (
        <div className="comment-actions">
          <button type="button" onClick={onReply}>답글</button>
          {!comment.member && <button type="button" onClick={() => setMode('edit')}>수정</button>}
          {!comment.member && <button type="button" onClick={() => setMode('delete')}>삭제</button>}
        </div>
      )}
      {mode !== '' && (
        <form className="comment-manage" onSubmit={submit}>
          {mode === 'edit' && (
            <textarea value={body} onChange={(e) => setBody(e.target.value)} maxLength={2000} rows={3} required aria-label="댓글 내용" />
          )}
          <div className="comment-manage-row">
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="비밀번호" aria-label="비밀번호" autoComplete="off" required />
            <button type="submit" className="primary" disabled={busy}>{mode === 'edit' ? '고치기' : '지우기'}</button>
            <button type="button" onClick={close}>취소</button>
          </div>
          {error && <p className="state-error" role="alert"><span className="field-error-icon" aria-hidden="true">!</span>{error}</p>}
        </form>
      )}
    </div>
  );
}

function CommentForm({ slug, nameKey, parentId, replyName, compact, onDone, onCancel }) {
  const [name, setName] = useState(() => loadCommentName(nameKey));
  const [loadedKey, setLoadedKey] = useState(nameKey);
  /* 누구인지 뒤늦게 알게 되면 그 사람의 이름을 채운다. 모를 때 적기 시작한 이름은 두고, 사람이 바뀌면 앞 이름은 지운다 */
  if (loadedKey !== nameKey) {
    setLoadedKey(nameKey);
    if (loadedKey !== null || !name) setName(loadCommentName(nameKey));
  }
  const [password, setPassword] = useState('');
  const [body, setBody] = useState('');
  const [website, setWebsite] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = (e) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    setNotice('');
    blogApi.writeComment(slug, { parentId, authorName: name, password, body, website })
      .then((res) => {
        saveCommentName(name, nameKey);
        setBody('');
        setPassword('');
        if (res?.message) setNotice(res.message);
        onDone?.();
      })
      .catch((err) => setError(errorMessage(err, '댓글을 남기지 못했습니다.')))
      .finally(() => setBusy(false));
  };

  return (
    <form className={compact ? 'comment-form compact' : 'comment-form'} onSubmit={submit}>
      <div className="comment-form-row">
        <input value={name} onChange={(e) => setName(e.target.value)} placeholder="닉네임" aria-label="닉네임" maxLength={30} required />
        <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="비밀번호 (4자 이상)" aria-label="비밀번호" minLength={4} maxLength={72} autoComplete="new-password" required />
      </div>
      <textarea value={body} onChange={(e) => setBody(e.target.value)} placeholder={replyName ? `${replyName}님에게 답글` : '댓글을 남겨 주세요'} aria-label="댓글 내용" maxLength={2000} rows={compact ? 2 : 3} required />
      <input className="comment-trap" tabIndex={-1} autoComplete="off" aria-hidden="true" value={website} onChange={(e) => setWebsite(e.target.value)} name="website" />
      <div className="comment-form-foot">
        <span className="comment-hint">비밀번호는 고치거나 지울 때 씁니다.</span>
        {onCancel && <button type="button" onClick={onCancel}>취소</button>}
        <button type="submit" className="primary" disabled={busy}>{busy ? '남기는 중…' : parentId ? '답글 남기기' : '댓글 남기기'}</button>
      </div>
      {notice && <p className="comment-notice" role="status">{notice}</p>}
      {error && <p className="state-error" role="alert"><span className="field-error-icon" aria-hidden="true">!</span>{error}</p>}
    </form>
  );
}
