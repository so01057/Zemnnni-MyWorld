/**
 * @파일명 : ConceptPicker
 * @설명 : 포스팅 컨셉 고르기. 고를 수 있는(ACTIVE) 컨셉을 순서대로 카드(이름·설명)로 보이는 라디오 묶음.
 *        목록을 못 받으면 다시 시도, 목록이 비면 안내만(서버가 맨 앞 컨셉을 쓰거나 REVIEW023). 이름·설명은 React 글로만 넣는다.
 */
import { Notice } from './Notice.jsx';

export function ConceptPicker({ idBase, concepts, value, onChange, error, disabled, previousName, onRetry }) {
  const labelId = `${idBase}-conceptId-label`;
  if (concepts.error) {
    return (
      <Notice action={<button type="button" className="btn btn-secondary" onClick={onRetry}>다시 시도</button>}>
        컨셉 목록을 불러오지 못했어요.
      </Notice>
    );
  }
  if (!concepts.list) return <p className="muted">컨셉 목록을 불러오는 중…</p>;
  if (concepts.list.length === 0) return <p className="muted">고를 수 있는 컨셉이 아직 없어요. 관리자가 컨셉을 만들면 여기서 고를 수 있어요.</p>;
  return (
    <div role="radiogroup" aria-labelledby={labelId} aria-invalid={error ? 'true' : undefined}
         aria-describedby={error ? `${idBase}-conceptId-error` : undefined} className="concept-grid">
      {previousName && !value && (
        <p className="lock-reason concept-previous">예전에 고른 컨셉({previousName})은 지금 쓰지 않아요. 다시 골라 주세요.</p>
      )}
      {concepts.list.map((c, i) => (
        <label key={c.id} className="concept-card">
          <input type="radio" name={`${idBase}-concept`} value={c.id} checked={value === c.id} disabled={disabled}
                 id={i === 0 ? `${idBase}-conceptId` : undefined}
                 onChange={() => onChange(c.id)} />
          <span className="concept-text">
            <span className="concept-name">{c.name}</span>
            {c.description && <span className="concept-desc">{c.description}</span>}
          </span>
        </label>
      ))}
      {error && <p className="field-error" id={`${idBase}-conceptId-error`}><span aria-hidden="true">! </span>{error}</p>}
    </div>
  );
}
