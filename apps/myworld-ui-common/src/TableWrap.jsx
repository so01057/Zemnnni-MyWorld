import { useRef } from 'react';
import { useScrollEdges } from './useScrollEdges.js';

/**
 * @파일명 : TableWrap
 * @설명 : 표를 감싸는 공통 컨테이너. 표가 화면보다 넓으면 가로로 스크롤하고, 더 볼 내용이
 *         있는 가장자리에 그림자를 보인다. 좁은 화면(720px 이하)에서는 첫 열을 고정해
 *         넘겨도 행 이름이 남는다(WCAG 1.4.10 Reflow: 표는 2차원 스크롤 예외).
 *
 * Props:
 *   label       — 스크롤 영역 이름. 주면 키보드로 포커스해 화살표로 넘길 수 있는 region이 된다
 *   stickyFirst — 좁은 화면에서 첫 열 고정 (기본 true)
 *   className   — 바깥 요소에 붙일 추가 클래스
 *   children    — <table>
 */
export default function TableWrap({ label, stickyFirst = true, className = '', children }) {
  const ref = useRef(null);
  useScrollEdges(ref);
  const classes = ['mw-table-wrap', stickyFirst ? 'mw-table-wrap--sticky' : '', className].filter(Boolean).join(' ');
  return (
    <div className={classes}>
      <div
        ref={ref}
        className="mw-table-wrap-scroll"
        {...(label ? { role: 'region', 'aria-label': label, tabIndex: 0 } : {})}
      >
        {children}
      </div>
    </div>
  );
}
