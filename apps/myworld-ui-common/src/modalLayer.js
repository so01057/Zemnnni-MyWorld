/**
 * @작성자 : zemnnni
 * @파일명 : modalLayer
 * @작성일 : 2026-12-17
 * @설명 : 겹쳐 열린 모달 층(overlay) 목록과 처리 중 닫기 규칙. React 없이 판단만 두어 node:test로 확인한다.
 *        맨 위 층 하나만 Escape·바탕 누름을 받고, 그 형제(뒤 화면)를 inert·aria-hidden으로 막는다.
 *        그날 창 위에 사진 창이 뜨면 그날 창도 뒤 화면이 된다. 맨 위가 바뀔 때마다 앞서 막은 것을 풀고 새 맨 위 기준으로 다시 막는다.
 */
import { inertSiblings } from './modalFocus.js';

/*
 * 형제여도 막지 않는 body 자식. 공통 DatePicker는 달력 팝업을 body 아래 이 id의 칸에 그린다.
 * 모달을 body에 포털로 그리면 이 칸이 모달의 형제가 되는데, 막으면 모달 안 날짜 칸의 달력을 쓸 수 없다.
 */
export const POPUP_ROOT_IDS = new Set(['myworld-datepicker-portal']);

/* 처리 중이면 null(닫지 않음), 아니면 onClose. 바탕 누름·Escape·✕ 도우미는 null을 받으면 닫지 않는다 */
export function closeUnlessBusy(onClose, busy) {
  return busy ? null : onClose;
}

/* inert는 테스트에서 가짜를 넣는다. 기본은 modalFocus.inertSiblings */
export function createLayerStack(inert = inertSiblings) {
  const layers = [];
  let release = null;

  const apply = () => {
    release?.();
    release = null;
    const top = layers[layers.length - 1];
    if (!top?.parentElement) return;
    const siblings = [...top.parentElement.children].filter((el) => !POPUP_ROOT_IDS.has(el.id));
    release = inert(siblings, top);
  };

  return {
    open(layer) {
      layers.push(layer);
      apply();
    },
    close(layer) {
      const at = layers.indexOf(layer);
      if (at >= 0) layers.splice(at, 1);
      apply();
    },
    isTop(layer) {
      return layer != null && layers[layers.length - 1] === layer;
    },
  };
}

/* 한 앱(번들)의 모든 모달이 함께 쓰는 층 목록 */
export const modalLayers = createLayerStack();
