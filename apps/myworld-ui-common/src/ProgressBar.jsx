import { useEffect, useState } from 'react';
import { prefersReducedMotion, progressMotion, watchReducedMotion } from './reducedMotion.js';
import './themeTokens.css';
import './progressBar.css';

/**
 * @파일명 : ProgressBar
 * @설명 : 카드나 영역 맨 위에 붙는 3px 불확정 진행 막대. 부모에 position: relative를 준다.
 *         움직임 줄이기 설정이면 움직이지 않는 막대로 보인다.
 *
 * @param label     스크린 리더가 읽을 이름(예: '일정 불러오는 중')
 * @param placement 'top'(부모 맨 위에 겹쳐 붙음, 기본) | 'inline'(흐름 안에 놓임)
 */
export default function ProgressBar({ label = '불러오는 중', placement = 'top', className = '' }) {
  const [reduced, setReduced] = useState(() => prefersReducedMotion());
  useEffect(() => watchReducedMotion(setReduced), []);

  return (
    <div
      role="progressbar"
      aria-label={label}
      aria-busy="true"
      data-motion={progressMotion(reduced)}
      className={`mw-progress mw-progress-${placement === 'inline' ? 'inline' : 'top'} ${className}`.trim()}
    >
      <span className="mw-progress-indicator" />
    </div>
  );
}
