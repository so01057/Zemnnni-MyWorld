/**
 * @파일명 : PhotoPlan
 * @설명 : 초안 보기의 "사진 배치"(T-40bm, 서버 editorReport.plan T-40bl). 접힌 칸에 칸 순서대로 칸 이름·모양과 사진 썸네일 줄,
 *        메뉴판 칸에는 서버가 옮긴 메뉴·가격 목록과 "못 읽은 메뉴 n개"(틀린 글자는 초안 고치기로 고친다), 서버가 바로잡은 것.
 *        그 아래 접힌 "이번 글에 안 넣은 사진 n장"(점수·이유)과 사진마다 넣기/빼기(use: IN·OUT·자동) select. 바꾸면 바로 PATCH하고
 *        "초안을 다시 만들면 반영돼요"를 보인다. 계획이 없으면 이유(planNote) 한 줄. 확정 뒤 상태에서는 넣기/빼기를 글로만 보인다.
 *        넣기/빼기는 보내면서 lib/photoSaves.js에 적어 초안과 의견이 기다리게 하고, 의견을 보내는 동안(starting)에는 막는다(T-128j).
 *        썸네일은 ?size=thumb(긴 변 640px)라 사진이 많아도 가볍다.
 */
import { useRef, useState } from 'react';
import { AuthorizedImage } from '@myworld/ui-common';
import { absolute } from '../api.js';
import { errorText } from '../lib/messages.js';
import { photoUseBody } from '../lib/photoGroups.js';
import { USE_CHANGED_TEXT, USE_OPTIONS, photoPlanSummary, photoPlanView, pickedUse } from '../lib/photoPlan.js';
import { photoSaves } from '../lib/photoSaves.js';
import { photoUrl } from '../lib/review.js';
import { createSerial } from '../lib/serial.js';
import { Notice } from './Notice.jsx';

const patchQueue = createSerial();

function Thumb({ file, photo, accessToken, alt }) {
  if (!photo) return <span className="plan-thumb plan-thumb-missing" role="img" aria-label={`사진을 찾을 수 없음: ${file}`} title={file}>?</span>;
  return (
    <span className="plan-thumb" title={file}>
      <AuthorizedImage url={photoUrl(absolute(photo.url), 'thumb')} accessToken={accessToken} alt={alt ?? file} className="plan-thumb-img" />
    </span>
  );
}

function MenuBoardList({ board }) {
  return (
    <div className="plan-menuboard">
      {board.lines.length > 0
        ? <ul className="plan-menuboard-list" aria-label="메뉴판 목록">{board.lines.map((l, i) => <li key={i}>{l}</li>)}</ul>
        : <p className="muted small">{board.note || '메뉴판에서 읽은 메뉴가 없어요.'}</p>}
      {board.unreadable > 0 && <p className="inline-warning small"><span aria-hidden="true">! </span>못 읽은 메뉴 {board.unreadable}개</p>}
      <p className="muted small">틀린 글자는 초안 고치기에서 고쳐 주세요.</p>
    </div>
  );
}

export function PhotoPlan({ reviews, reviewId, report, photos, accessToken, readOnly, setPhotos, starting = false, vlog = false }) {
  const view = photoPlanView(report, photos, { vlog });
  const [pending, setPending] = useState({}); /* photoId → 저장 중 값 */
  const [error, setError] = useState(null);
  const [changed, setChanged] = useState(false);
  const [status, setStatus] = useState('');
  const seq = useRef(new Map());
  if (!view) return null;

  const saveUse = async (photo, value) => {
    const id = photo.photoId;
    const n = (seq.current.get(id) ?? 0) + 1;
    seq.current.set(id, n);
    const latest = () => seq.current.get(id) === n;
    const clear = () => setPending((m) => { const rest = { ...m }; delete rest[id]; return rest; });
    setError(null);
    setPending((m) => ({ ...m, [id]: value }));
    try {
      const next = await photoSaves.track(reviewId, patchQueue(`${reviewId}:${id}:use`, () => reviews.updatePhoto(reviewId, id, photoUseBody(value))));
      if (!latest()) return;
      const use = next && typeof next === 'object' && 'use' in next ? next.use : photoUseBody(value).use;
      setPhotos((list) => list.map((p) => (p.photoId === id ? { ...p, use } : p)));
      clear();
      setChanged(true);
      setStatus(`${photo.fileName}: ${USE_OPTIONS.find((o) => o.value === (use ?? ''))?.label ?? '자동'}. ${USE_CHANGED_TEXT}`);
    } catch (e) {
      if (!latest()) return;
      clear();
      setError(errorText(e, 'photoEdit'));
    }
  };

  return (
    <details className="card photo-plan">
      <summary className="photo-plan-summary">{photoPlanSummary(view)}</summary>
      {view.note && <p className="muted small">{view.note}</p>}
      {view.slots.length > 0 && (
        <ol className="plan-slots">
          {view.slots.map((slot) => (
            <li key={slot.key} className="plan-slot">
              <p className="plan-slot-head"><b>{slot.label}</b> <span className="muted small">{slot.shape}</span></p>
              <div className="plan-thumbs">
                {slot.files.map((f, i) => <Thumb key={`${i}-${f.file}`} file={f.file} photo={f.photo} accessToken={accessToken} />)}
              </div>
              {slot.menuBoard && <MenuBoardList board={slot.menuBoard} />}
            </li>
          ))}
        </ol>
      )}
      {view.fixes.length > 0 && (
        <details className="web-sources">
          <summary>서버가 바로잡은 것 {view.fixes.length}건</summary>
          <ul className="issue-list">{view.fixes.map((f, i) => <li key={i}>{f}</li>)}</ul>
        </details>
      )}
      {view.unused.length > 0 && (
        <details className="plan-unused">
          <summary>이번 글에 안 넣은 사진 {view.unused.length}장</summary>
          {starting && <p className="lock-reason" id="plan-lock">의견을 보내는 중이라 사진 배치를 바꿀 수 없어요.</p>}
          <ul className="plan-unused-list">
            {view.unused.map((u) => (
              <li key={u.file} className="plan-unused-item">
                <Thumb file={u.file} photo={u.photo} accessToken={accessToken} alt={[u.kind, u.menu].filter(Boolean).join(' ') || '안 넣은 사진'} />
                <div className="plan-unused-body">
                  <p className="photo-name" title={u.file}>{u.file}</p>
                  <p className="small">
                    {[u.kind, u.menu].filter(Boolean).join(' · ')}
                    {u.stars && <span className="score-stars" role="img" aria-label={u.stars.label}> {u.stars.stars}</span>}
                  </p>
                  {u.reason && <p className="muted small">{u.reason}</p>}
                  {u.photo && (readOnly
                    ? <p className="muted small">넣기·빼기: {USE_OPTIONS.find((o) => o.value === pickedUse(u.photo))?.label}</p>
                    : (
                      <label className="photo-menu">
                        <span className="photo-menu-label" aria-hidden="true">넣기</span>
                        <select className="input photo-menu-select" value={pending[u.photo.photoId] ?? pickedUse(u.photo)}
                                disabled={starting} aria-describedby={starting ? 'plan-lock' : undefined}
                                aria-busy={pending[u.photo.photoId] !== undefined} aria-label={`${u.file} 넣기·빼기`}
                                onChange={(e) => saveUse(u.photo, e.target.value)}>
                          {USE_OPTIONS.map((o) => <option key={o.value || 'auto'} value={o.value}>{o.label}</option>)}
                        </select>
                      </label>
                    ))}
                </div>
              </li>
            ))}
          </ul>
        </details>
      )}
      {changed && <Notice tone="info" quiet>{USE_CHANGED_TEXT}</Notice>}
      {error && <Notice>{error}</Notice>}
      <p className="visually-hidden" role="status" aria-live="polite">{status}</p>
    </details>
  );
}
