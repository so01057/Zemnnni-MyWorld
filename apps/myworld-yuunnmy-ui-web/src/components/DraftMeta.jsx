/**
 * @파일명 : DraftMeta
 * @설명 : 초안의 태그와 대표사진(T-40db). 둘 다 블록이 아니라 초안 저장(PUT)에 tags·coverPhotoId로 함께 보낸다.
 *        TagsField: 태그를 칩으로 보이고 하나씩 지우기·더하기(Enter·쉼표·여러 개 붙여 넣기). 개수와 "10~20개 추천", 20개를 넘으면 넣지 않는다.
 *        20개를 채워도 개수 줄은 보통 색이고, 더 넣으려 할 때만 거절 안내를 보인다. 빈 입력 칸의 Backspace는 마지막 태그를 지운다(한글 조합 중은 아니다).
 *        CoverPicker: 초안에 쓴 사진(낱장·콜라주·슬라이드 안)마다 "대표로 설정". 하나만, 다시 누르면 푼다. 안 쓴 사진은 목록에 없다.
 *        블록을 고쳐 대표가 저절로 풀리면 notice("대표사진이 블록에서 빠져 풀렸어요.")를 보인다(알림은 DraftPage의 알림 칸).
 *        DraftMetaView: 고치지 않을 때(확정 뒤 포함) 읽기 전용 요약. 규칙은 lib/draftTags.js·lib/draftCover.js.
 */
import { useEffect, useId, useRef, useState } from 'react';
import { AuthorizedImage } from '@myworld/ui-common';
import { absolute } from '../api.js';
import { COVER_NONE_TEXT, coverChoices, coverFileName } from '../lib/draftCover.js';
import { MAX_TAGS, TAGS_INPUT_HINT, addTags, backspaceTagIndex, rejectedText, removeTag, removedTagText, splitTagInput, tagCountText } from '../lib/draftTags.js';
import { photoUrl } from '../lib/review.js';

/* 쉼표·줄바꿈 앞까지는 태그로 넣고, 뒤는 칸에 남긴다 */
const SEPARATOR = /[,，、\n\r]/;

export function TagsField({ tags, onChange, error, vlog = false }) {
  const id = useId();
  const [text, setText] = useState('');
  const [message, setMessage] = useState('');
  const [status, setStatus] = useState('');
  const inputRef = useRef(null);
  const chipRefs = useRef([]);
  const focusAt = useRef(null);
  const full = tags.length >= MAX_TAGS;

  useEffect(() => {
    if (focusAt.current === null) return;
    (chipRefs.current[focusAt.current] ?? inputRef.current)?.focus();
    focusAt.current = null;
  }, [tags]);

  const commit = (raw, rest = '') => {
    if (!splitTagInput(raw).length) { setText(rest); return; }
    const r = addTags(tags, raw);
    setText(rest);
    setMessage(rejectedText(r.rejected));
    if (r.added) {
      onChange(r.tags);
      setStatus(`태그 ${r.added}개를 더했어요. ${tagCountText(r.tags)}`);
    }
  };
  const onInput = (value) => {
    if (!SEPARATOR.test(value)) { setText(value); return; }
    const cut = Math.max(...[',', '，', '、', '\n', '\r'].map((c) => value.lastIndexOf(c)));
    commit(value.slice(0, cut), value.slice(cut + 1));
  };
  const onKeyDown = (e) => {
    if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
      e.preventDefault();
      commit(text);
      return;
    }
    const last = backspaceTagIndex({ key: e.key, isComposing: e.nativeEvent.isComposing, keyCode: e.keyCode, repeat: e.repeat }, text, tags);
    if (last >= 0) {
      e.preventDefault();
      remove(last, true);
    }
  };
  const onPaste = (e) => {
    const pasted = e.clipboardData?.getData('text') ?? '';
    if (splitTagInput(pasted).length < 2) return;
    e.preventDefault();
    commit(`${text}${pasted}`);
  };
  /* fromInput: 입력 칸의 Backspace로 지운 때. 포커스를 칩으로 옮기지 않고 칸에 둔다 */
  const remove = (i, fromInput = false) => {
    focusAt.current = fromInput ? null : i < tags.length - 1 ? i : (i > 0 ? i - 1 : null);
    if (focusAt.current === null) inputRef.current?.focus();
    const next = removeTag(tags, i);
    onChange(next);
    setMessage('');
    setStatus(removedTagText(tags[i], next));
  };
  const describedBy = [`${id}-count`, `${id}-hint`, message ? `${id}-msg` : null, error ? `${id}-err` : null].filter(Boolean).join(' ');

  return (
    <div className="field tags-field" role="group" aria-labelledby={`${id}-label`}>
      <span className="field-label" id={`${id}-label`}>태그</span>
      <p className="small field-count" id={`${id}-count`}>{tagCountText(tags)}</p>
      {tags.length > 0 ? (
        <ul className="tag-chips" aria-label="지금 태그">
          {tags.map((t, i) => (
            <li key={t} className="tag-chip">
              <span>#{t}</span>
              <button type="button" className="tag-chip-remove" ref={(el) => { chipRefs.current[i] = el; }} aria-label={`${t} 태그 지우기`} onClick={() => remove(i)}>✕</button>
            </li>
          ))}
        </ul>
      ) : <p className="muted small">아직 태그가 없어요. 아래 칸에 적어 넣어요.</p>}
      <label className="visually-hidden" htmlFor={id}>태그 더하기</label>
      <input id={id} ref={inputRef} className="input" value={text} enterKeyHint="enter" autoComplete="off"
             placeholder={full ? `${MAX_TAGS}개를 다 채웠어요. 지운 뒤 더해요.` : vlog ? '예: 비오는날산책, 산책일상' : '예: 지어낸국수, 국수맛집'}
             aria-describedby={describedBy} aria-invalid={error ? true : undefined}
             onChange={(e) => onInput(e.target.value)} onKeyDown={onKeyDown} onPaste={onPaste}
             onBlur={() => { if (text.trim()) commit(text); }} />
      <p className="muted small" id={`${id}-hint`}>{TAGS_INPUT_HINT}</p>
      {message && <p className="inline-warning small" id={`${id}-msg`}>{message}</p>}
      {error && <p className="field-error small" id={`${id}-err`}>{error}</p>}
      <p className="visually-hidden" role="status">{status}</p>
    </div>
  );
}

export function CoverPicker({ blocks, photos, accessToken, cover, onToggle, error, notice }) {
  const id = useId();
  const choices = coverChoices(blocks, photos);
  const [status, setStatus] = useState('');
  const describedBy = [`${id}-hint`, notice ? `${id}-notice` : null, error ? `${id}-err` : null].filter(Boolean).join(' ');
  return (
    <div className="field cover-field" role="group" aria-labelledby={`${id}-label`} aria-describedby={describedBy}>
      <span className="field-label" id={`${id}-label`}>대표사진</span>
      <p className="muted small" id={`${id}-hint`}>
        {cover ? '고른 사진을 다시 누르면 풀어요.' : COVER_NONE_TEXT} 초안에 넣은 사진에서만 골라요.
      </p>
      {choices.length === 0 ? <p className="muted small">초안에 넣은 사진이 없어요.</p> : (
        <ul className="cover-grid">
          {choices.map(({ photo, file }) => {
            const on = cover === photo.photoId;
            return (
              <li key={photo.photoId} className={`cover-item${on ? ' cover-item-on' : ''}`}>
                <AuthorizedImage url={photoUrl(absolute(photo.url), 'thumb')} accessToken={accessToken} alt="" className="cover-img" />
                {on && <span className="cover-badge" aria-hidden="true">대표</span>}
                <button type="button" className="btn btn-small btn-secondary" aria-pressed={on}
                        aria-label={`${photo.caption || file} 대표로 설정`}
                        onClick={() => { onToggle(photo.photoId); setStatus(on ? '대표사진을 풀었어요.' : `${photo.caption || file}을 대표로 정했어요.`); }}>
                  {on ? '대표' : '대표로 설정'}
                </button>
              </li>
            );
          })}
        </ul>
      )}
      {notice && <p className="inline-warning small" id={`${id}-notice`}><span aria-hidden="true">! </span>{notice}</p>}
      {error && <p className="field-error small" id={`${id}-err`}>{error}</p>}
      <p className="visually-hidden" role="status">{status}</p>
    </div>
  );
}

/* 고치지 않을 때의 요약. 태그도 대표도 없으면 안내 한 줄 */
export function DraftMetaView({ tags, cover, photos, editable }) {
  const file = coverFileName(cover, photos);
  const photo = (photos ?? []).find((p) => p.photoId === cover);
  return (
    <section className="card draft-meta" aria-labelledby="draft-meta-title">
      <h2 className="section-title" id="draft-meta-title">태그와 대표사진</h2>
      <p className="small field-count">{tagCountText(tags)}</p>
      {tags.length > 0
        ? <ul className="tag-chips" aria-label="태그">{tags.map((t) => <li key={t} className="tag-chip"><span>#{t}</span></li>)}</ul>
        : <p className="muted small">{editable ? '태그가 없어요. "고치기"에서 넣을 수 있어요.' : '태그가 없어요.'}</p>}
      <p className="small"><b>대표사진:</b> {file ? `${photo?.caption || file} (미리보기에 "대표" 표시)` : COVER_NONE_TEXT}</p>
    </section>
  );
}
