/**
 * @작성자 : zemnnni
 * @파일명 : onboardingPosition
 * @작성일 : 2026-12-16
 * @설명 : 온보딩 투어 말풍선의 폭과 자리. 화면(visualViewport, 없으면 window) 안 좌우·위아래 여백 12px 안에 들어오게 자른다.
 *        DOM 없이 값만 보고 정하므로 node:test로 확인한다.
 */

export const TOOLTIP_MAX_WIDTH = 300;
export const TOOLTIP_MARGIN = 12;
export const TOOLTIP_HEIGHT_ESTIMATE = 190;
const NARROW_VIEWPORT = 480;

/* 말풍선을 놓을 화면. 핀치 확대·가상 키보드로 보이는 영역이 줄면 visualViewport를 쓴다 */
export function readViewport(win) {
  const vv = win.visualViewport;
  if (vv) return { left: vv.offsetLeft, top: vv.offsetTop, width: vv.width, height: vv.height };
  return { left: 0, top: 0, width: win.innerWidth, height: win.innerHeight };
}

/* 말풍선 폭. 좁은 화면(480px 이하)은 좌우 여백만 남기고 꽉 채우고, 넓은 화면은 300px. 어느 쪽이든 화면 폭 - 24px을 넘지 않는다 */
export function tooltipWidth(viewportWidth) {
  const room = Math.max(0, viewportWidth - TOOLTIP_MARGIN * 2);
  return viewportWidth <= NARROW_VIEWPORT ? room : Math.min(TOOLTIP_MAX_WIDTH, room);
}

const clamp = (value, min, max) => Math.max(min, Math.min(value, max));

/*
 * 대상(rect, 하이라이트 여백 포함) 아래쪽을 먼저 쓰고, 아래 공간이 말풍선 높이보다 좁고 위가 더 넓으면 위쪽에 둔다.
 * 왼쪽은 대상 왼쪽에 맞추되 말풍선 오른쪽 끝이 화면 오른쪽 여백을 넘지 않게 자른다.
 * height는 그린 말풍선의 실제 높이(아직 모르면 추정치).
 */
export function tooltipPosition(rect, viewport, height = TOOLTIP_HEIGHT_ESTIMATE) {
  const width = tooltipWidth(viewport.width);
  const left = clamp(
    rect.left,
    viewport.left + TOOLTIP_MARGIN,
    viewport.left + viewport.width - width - TOOLTIP_MARGIN,
  );
  const viewportBottom = viewport.top + viewport.height;
  const spaceBelow = viewportBottom - (rect.top + rect.height);
  const spaceAbove = rect.top - viewport.top;
  const placeAbove = spaceBelow < height && spaceAbove > spaceBelow;
  const top = clamp(
    placeAbove ? rect.top - TOOLTIP_MARGIN - height : rect.top + rect.height + TOOLTIP_MARGIN,
    viewport.top + TOOLTIP_MARGIN,
    viewportBottom - height - TOOLTIP_MARGIN,
  );
  return { top, left, width };
}
