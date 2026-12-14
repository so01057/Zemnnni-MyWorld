import { useRef } from 'react';
import { useScrollEdges } from './useScrollEdges.js';

/**
 * @파일명 : ScrollFade
 * @설명 : 가로 스크롤 영역(카테고리 탭, 다이어그램 등). 뒤에 내용이 남아 있으면 오른쪽
 *         가장자리를 흐리게 하고, 끝까지 넘기면 흐림을 없앤다. 앞으로 넘긴 뒤에는 왼쪽도 흐린다.
 *
 * Props:
 *   as        — 그릴 태그 (기본 'div'. 탭 목록이면 'nav' 등)
 *   className — 추가 클래스. 탭처럼 flex 배치가 필요하면 여기서 준다
 *   그 밖의 props는 그대로 요소에 붙는다
 */
export default function ScrollFade({ as: Tag = 'div', className = '', children, ...rest }) {
  const ref = useRef(null);
  useScrollEdges(ref);
  return (
    <Tag ref={ref} className={`mw-scroll-fade${className ? ` ${className}` : ''}`} {...rest}>
      {children}
    </Tag>
  );
}
