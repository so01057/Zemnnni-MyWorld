/**
 * @파일명 : PointsEditor
 * @설명 : 리뷰 포인트 줄 편집. 한 줄에 포인트 하나, 줄마다 지우기, "줄 추가"(최대 15줄), 줄당 200자 표시.
 *        what은 화면에 보이는 카드 이름이다(vlog는 "그날 있었던 일"). 칸과 단추의 이름, 둘째 줄부터의 예시에 쓴다.
 *        Enter는 아래에 새 줄을 만들고, 여러 줄을 붙여넣으면 줄로 나눈다(points.js). 글자 크기 16px(iOS 확대 방지).
 */
import { useEffect, useRef } from 'react';
import { POINT_MAX_CHARS, POINT_MAX_LINES, addPointLine, pointLength, removePointLine, setPointLine } from '../lib/points.js';

export function PointsEditor({ idBase, lines, onChange, errors, disabled, what = '포인트', example = '예: 국물이 맑고 면이 쫄깃했다' }) {
  const refs = useRef([]);
  const focusAt = useRef(null);

  useEffect(() => {
    if (focusAt.current === null) return;
    refs.current[focusAt.current]?.focus();
    focusAt.current = null;
  }, [lines]);

  const apply = ({ lines: next, focus }) => {
    focusAt.current = focus;
    onChange(next);
  };

  const onKeyDown = (e, index) => {
    if (e.key !== 'Enter' || e.nativeEvent.isComposing) return;
    e.preventDefault();
    if (lines.length >= POINT_MAX_LINES) return;
    const next = [...lines];
    next.splice(index + 1, 0, '');
    apply({ lines: next, focus: index + 1 });
  };

  /* 한 줄 입력칸은 붙여넣은 줄바꿈을 지우므로, 여러 줄이면 직접 넣어 줄로 나눈다 */
  const onPaste = (e, index) => {
    const text = e.clipboardData?.getData('text') ?? '';
    if (!/[\r\n]/.test(text)) return;
    e.preventDefault();
    const el = e.currentTarget;
    const value = el.value.slice(0, el.selectionStart ?? el.value.length) + text + el.value.slice(el.selectionEnd ?? el.value.length);
    apply(setPointLine(lines, index, value));
  };

  const full = lines.length >= POINT_MAX_LINES;
  return (
    <div className="points" role="group" aria-labelledby={`${idBase}-points-label`} aria-describedby={`${idBase}-points-hint`}>
      <ol className="point-list">
        {lines.map((line, i) => {
          const error = errors[`points.${i}`];
          const count = pointLength(line.trim());
          return (
            <li key={i} className="point-row">
              <span className="point-bullet" aria-hidden="true">{i + 1}</span>
              <div className="point-field">
                <input
                  id={`${idBase}-points-${i}`}
                  ref={(el) => { refs.current[i] = el; }}
                  className="input point-input"
                  value={line}
                  placeholder={i === 0 ? example : `${what} 한 줄`}
                  aria-label={`${what} ${i + 1}번째 줄`}
                  aria-invalid={error ? 'true' : undefined}
                  aria-describedby={error ? `${idBase}-points-${i}-error` : undefined}
                  enterKeyHint="next"
                  disabled={disabled}
                  onChange={(e) => apply(setPointLine(lines, i, e.target.value))}
                  onKeyDown={(e) => onKeyDown(e, i)}
                  onPaste={(e) => onPaste(e, i)}
                />
                {(error || count > POINT_MAX_CHARS - 40) && (
                  <div className="field-foot">
                    {error ? <span className="field-error" id={`${idBase}-points-${i}-error`}><span aria-hidden="true">! </span>{error}</span> : <span />}
                    <span className="field-count" aria-hidden="true">{count}/{POINT_MAX_CHARS}</span>
                  </div>
                )}
              </div>
              <button type="button" className="btn btn-icon" disabled={disabled || (lines.length === 1 && !line)}
                      aria-label={`${what} ${i + 1}번째 줄 지우기`} onClick={() => apply(removePointLine(lines, i))}>✕</button>
            </li>
          );
        })}
      </ol>
      <div className="points-foot">
        <button type="button" className="btn btn-secondary" disabled={disabled || full} onClick={() => apply(addPointLine(lines))}>+ 줄 추가</button>
        <span className="muted small" id={`${idBase}-points-hint`}>
          {lines.length}/{POINT_MAX_LINES}줄 · 한 줄에 {POINT_MAX_CHARS}자까지
        </span>
      </div>
      {errors.points && <p className="field-error" id={`${idBase}-points-error`} role="alert"><span aria-hidden="true">! </span>{errors.points}</p>}
    </div>
  );
}
