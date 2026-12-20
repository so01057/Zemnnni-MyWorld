/**
 * @파일명 : SponsorPicker
 * @설명 : 리뷰 입력의 협찬처 고르기(T-40aq). 협찬을 켜면 보인다. "선택 안 함"과 고를 수 있는(켜진) 협찬처를 순서대로
 *        카드 라디오로 보인다(GET /review/sponsors). 고른 협찬처의 문구는 협찬 문구 칸의 자리표시로 보인다(ReviewPage).
 *        리뷰가 고른 협찬처가 지금 목록에 없으면(관리자가 껐음) 그 자리를 한 칸 더 두어 그대로 둘 수 있게 한다(서버도 그대로 둔다).
 *        이름은 React 글로만 넣는다.
 */
import { findSponsor } from '../lib/sponsors.js';
import { Notice } from './Notice.jsx';

export function SponsorPicker({ idBase, sponsors, value, onChange, disabled, onRetry }) {
  const labelId = `${idBase}-sponsorId-label`;
  const name = `${idBase}-sponsor`;
  if (sponsors.error) {
    return (
      <Notice action={<button type="button" className="btn btn-secondary" onClick={onRetry}>다시 시도</button>}>
        협찬처 목록을 불러오지 못했어요. 협찬처 없이도 저장돼요.
      </Notice>
    );
  }
  if (!sponsors.list) return <p className="muted small">협찬처 목록을 불러오는 중…</p>;
  const missing = value && !findSponsor(sponsors.list, value);
  const option = (key, checked, label, desc, onPick, id) => (
    <label key={key} className="concept-card sponsor-card">
      <input type="radio" name={name} checked={checked} disabled={disabled} id={id} onChange={onPick} />
      <span className="concept-text">
        <span className="concept-name">{label}</span>
        {desc && <span className="concept-desc">{desc}</span>}
      </span>
    </label>
  );
  return (
    <div className="field">
      <span className="field-label" id={labelId}>협찬처</span>
      <div role="radiogroup" aria-labelledby={labelId} aria-describedby={`${idBase}-sponsorId-hint`} className="concept-grid sponsor-grid">
        {option('none', !value, '선택 안 함', '배너 없이 협찬 문구만 넣어요.', () => onChange(''), `${idBase}-sponsorId`)}
        {sponsors.list.map((s) => option(s.sponsorId, value === s.sponsorId, s.name, s.bannerUrl ? '배너 있음' : '배너 없음', () => onChange(s.sponsorId)))}
        {missing && option('missing', true, '지금 고른 협찬처', '목록에 없어요(관리자가 껐을 수 있어요). 그대로 두면 초안에 그대로 써요.', () => onChange(value))}
      </div>
      <span className="field-hint" id={`${idBase}-sponsorId-hint`}>
        {sponsors.list.length === 0 ? '고를 수 있는 협찬처가 아직 없어요. 관리자가 협찬처를 등록하면 여기서 골라요.' : '고르면 초안 맨 위에 그 협찬처의 기본 배너와 링크를 넣어요. 아래 협찬 코드가 있으면 배너 대신 코드를 넣어요.'}
      </span>
    </div>
  );
}
