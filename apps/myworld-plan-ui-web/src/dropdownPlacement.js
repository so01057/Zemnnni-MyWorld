/**
 * @작성자 : zemnnni
 * @파일명 : dropdownPlacement
 * @작성일 : 2026-12-16
 * @설명 : 버튼 아래로 여는 드롭다운 패널(캘린더 옵션)의 가로 위치. 버튼 오른쪽 끝에 맞추되, 보이는 화면(visualViewport)의
 *        좌우 여백 margin 안에 들어오게 민다. 값만 보고 정하므로 node:test로 확인한다.
 */

/*
 * anchorRight: 패널을 감싼 기준 요소(position: relative)의 오른쪽 끝 x(getBoundingClientRect().right).
 * viewportLeft·viewportWidth: 보이는 화면의 왼쪽 x와 폭(visualViewport.offsetLeft·width).
 * preferredWidth: 화면이 넉넉할 때의 패널 폭.
 * 돌려주는 right는 기준 요소 오른쪽 끝에서 패널 오른쪽 끝까지의 거리(CSS right), width는 패널 폭이다.
 * 오른쪽 정렬이 기본이고, 오른쪽이 넘치면 왼쪽으로, 왼쪽이 넘치면 왼쪽 끝을 viewportLeft + margin에 맞춘다.
 */
export function dropdownPlacement({ anchorRight, viewportLeft = 0, viewportWidth, preferredWidth, margin = 12 }) {
  const width = Math.max(0, Math.min(preferredWidth, viewportWidth - margin * 2));
  let panelRight = Math.min(anchorRight, viewportLeft + viewportWidth - margin);
  if (panelRight - width < viewportLeft + margin) panelRight = viewportLeft + margin + width;
  return { right: anchorRight - panelRight, width };
}
