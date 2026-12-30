/**
 * @작성자 : zemnnni
 * @파일명 : ExtractCard
 * @작성일 : 2026-12-30
 * @설명 : 뽑은 일정 후보 하나의 카드. 확실하지 않은 칸에는 색이 아니라 "확인 필요" 글자를 붙인다. 버린 후보는 부모가 그리지 않는다.
 *
 * Props:
 *   item         후보(서버 응답)
 *   calendars    내 캘린더 목록
 *   calendarId   저장할 캘린더. 없으면 null
 *   needsPick    후보의 캘린더가 비어 있어 여기서 고르는지
 *   note         실패했을 때의 안내
 *   busy         창이 처리 중인지(단추는 포커스를 잃지 않게 disabled 대신 aria-disabled로 막는다), saving 이 카드를 저장하는 중인지
 *   onPick(캘린더 id), onSave(), onEdit(), onDiscard(), onShow()
 */
import AlbumWarning from './AlbumWarning.jsx';
import { unsureParts, whenText } from './extraction.js';

const unsureMark = <span className="extract-unsure">확인 필요</span>;

export default function ExtractCard({ item, calendars, calendarId, needsPick, note, busy, saving, onPick, onSave, onEdit, onDiscard, onShow }) {
  const titleId = `extract-title-${item.id}`;
  const card = { className: 'extract-card', 'data-item': item.id, tabIndex: -1, 'aria-labelledby': titleId };
  if (item.status === 'SAVED') {
    return (
      <li {...card}>
        <h3 className="extract-card-title" id={titleId}>{item.title}</h3>
        <div className="extract-saved">
          <p className="extract-saved-text">저장했어요</p>
          <button type="button" className="btn-secondary" aria-describedby={titleId} aria-disabled={busy} onClick={busy ? undefined : onShow}>달력에서 보기</button>
        </div>
        {note && <AlbumWarning>{note}</AlbumWarning>}
      </li>
    );
  }
  const unsure = unsureParts(item);
  const calendarName = calendars.find((c) => c.id === calendarId)?.calendarName;
  return (
    <li {...card}>
      <h3 className="extract-card-title" id={titleId}>{item.title}{unsure.title && unsureMark}</h3>
      <dl className="extract-facts">
        <div><dt>언제</dt><dd>{whenText(item)}{unsure.when && unsureMark}</dd></div>
        {(item.memo || unsure.memo) && <div><dt>메모</dt><dd className="extract-memo">{item.memo ?? '없음'}{unsure.memo && unsureMark}</dd></div>}
        <div>
          <dt>캘린더</dt>
          <dd>
            {needsPick && calendars.length > 0 ? (
              <select className="form-select" aria-label={`${item.title} 캘린더`} value={calendarId ?? ''} disabled={busy} onChange={(e) => onPick(e.target.value)}>
                {calendars.map((c) => <option key={c.id} value={c.id}>{c.calendarName}</option>)}
              </select>
            ) : (calendarName ?? '캘린더 없음')}
            {unsure.calendar && unsureMark}
          </dd>
        </div>
        {item.sourceLine && <div><dt>원문</dt><dd className="extract-source">{item.sourceLine}</dd></div>}
      </dl>
      {note && <AlbumWarning>{note}</AlbumWarning>}
      <div className="extract-card-actions">
        <button type="button" className="btn-danger" aria-describedby={titleId} aria-disabled={busy} onClick={busy ? undefined : onDiscard}>버리기</button>
        <button type="button" className="btn-secondary" aria-describedby={titleId} aria-disabled={busy} onClick={busy ? undefined : onEdit}>고치기</button>
        <button type="button" className="btn-primary" aria-describedby={titleId} aria-disabled={busy} onClick={busy ? undefined : onSave}>{saving ? '저장 중…' : '저장'}</button>
      </div>
    </li>
  );
}
