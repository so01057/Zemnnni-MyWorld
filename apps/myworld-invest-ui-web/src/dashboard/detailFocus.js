/**
 * @작성자 : zemnnni
 * @파일명 : detailFocus
 * @작성일 : 2026-12-28
 * @설명 : 종목 상세를 열고 닫을 때 포커스와 스크롤을 둘 자리. 상세가 목록을 통째로 대신하므로 누른 버튼이 사라진다.
 *        만든 함수는 usePendingFocus에 넘긴다. 화면 없이 돌 수 있게 본문 찾기와 window·document는 받아 쓴다.
 */
import { focusContentIfLost } from '../common/focusAfter.js';

/* 고정 헤더 높이. 이보다 위에 있는 줄은 헤더에 가려 보이지 않는다 */
const HEADER_HEIGHT = 60;

/* 상세가 그려지면 맨 위로 올리고 종목 이름에 포커스를 둔다 */
export function enterDetail(findMain, win = globalThis.window) {
  return () => {
    const name = findMain()?.querySelector('.stock-page-stock-name');
    if (!name) return false;
    win.scrollTo(0, 0);
    name.focus({ preventScroll: true });
    return true;
  };
}

const holdingOf = (main, key) => [...main.querySelectorAll('.holding-open')].find((button) => button.dataset.positionKey === key);

/*
 * 상세가 사라지면 보던 스크롤 자리로 돌아가 포커스를 둔다. origin은 열 때 적어 둔 { key, scrollY }다.
 *   - 목록에서 열었으면(key) 그 종목의 이름 버튼. 그사이 순서가 바뀌어 줄이 화면 밖이면 보이게 옮긴다.
 *   - 종목 검색에서 열었으면(key가 null) 종목검색 버튼.
 *   - 그 자리가 없으면 본문 제목.
 */
export function leaveDetail(findMain, origin, findSearchButton, { win = globalThis.window, doc = globalThis.document } = {}) {
  return () => {
    const main = findMain();
    if (!main || main.querySelector('.stock-page')) return false;
    win.scrollTo(0, origin.scrollY);
    const holding = origin.key === null ? null : holdingOf(main, origin.key);
    const target = origin.key === null ? findSearchButton() : holding;
    if (!target) {
      focusContentIfLost(main, doc);
      return true;
    }
    target.focus({ preventScroll: true });
    const row = holding?.closest('tr, li');
    if (row) {
      const { top, bottom } = row.getBoundingClientRect();
      if (bottom <= HEADER_HEIGHT || top >= win.innerHeight) row.scrollIntoView({ block: 'center' });
    }
    return true;
  };
}
