/* 종목 상세를 열고 닫을 때 포커스와 스크롤이 가는 자리. 요소는 필요한 것만 흉내 낸다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { enterDetail, leaveDetail } from './detailFocus.js';

function screen({ detail = false, keys = [], rowTop = 300 } = {}) {
  const log = [];
  const doc = { body: {}, activeElement: null };
  doc.activeElement = doc.body;
  const spot = (name, extra = {}) => ({ name, isConnected: true, setAttribute() {}, focus(options) { log.push(['focus', name, options?.preventScroll === true]); doc.activeElement = this; }, ...extra });
  const row = { getBoundingClientRect: () => ({ top: rowTop, bottom: rowTop + 60 }), scrollIntoView: () => log.push(['reveal']) };
  const holdings = keys.map((key) => spot(key, { dataset: { positionKey: key }, closest: () => row }));
  const name = spot('종목 이름');
  const heading = spot('본문 제목');
  const shown = { detail };
  const main = {
    querySelector: (css) => {
      if (css === '.stock-page') return shown.detail ? {} : null;
      if (css === '.stock-page-stock-name') return shown.detail ? name : null;
      return css === 'h1, h2' ? heading : null;
    },
    querySelectorAll: () => holdings,
  };
  const win = { innerHeight: 800, scrollTo: (x, y) => log.push(['scroll', y]) };
  return { log, doc, win, shown, findMain: () => main, search: spot('종목검색') };
}

test('열 때: 상세가 그려지기를 기다렸다가 맨 위로 올리고 종목 이름에 포커스를 둔다', () => {
  const s = screen();
  const enter = enterDetail(s.findMain, s.win);
  assert.equal(enter(), false);
  assert.deepEqual(s.log, []);
  s.shown.detail = true;
  assert.equal(enter(), true);
  assert.deepEqual(s.log, [['scroll', 0], ['focus', '종목 이름', true]]);
});

test('목록에서 열었다 닫으면: 보던 스크롤 자리로 돌아가고 누른 종목에 포커스를 둔다', () => {
  const s = screen({ detail: true, keys: ['A', 'B'] });
  const leave = leaveDetail(s.findMain, { key: 'B', scrollY: 640 }, () => s.search, s);
  assert.equal(leave(), false);
  s.shown.detail = false;
  assert.equal(leave(), true);
  assert.deepEqual(s.log, [['scroll', 640], ['focus', 'B', true]]);
});

test('그사이 순서가 바뀌어 누른 종목이 화면 밖이나 헤더 밑이면 보이게 옮긴다', () => {
  for (const rowTop of [900, -20]) {
    const s = screen({ keys: ['A'], rowTop });
    leaveDetail(s.findMain, { key: 'A', scrollY: 0 }, () => s.search, s)();
    assert.deepEqual(s.log.at(-1), ['reveal'], String(rowTop));
  }
});

test('그사이 종목이 없어졌으면 본문 제목으로 간다', () => {
  const s = screen({ keys: ['A'] });
  assert.equal(leaveDetail(s.findMain, { key: 'B', scrollY: 640 }, () => s.search, s)(), true);
  assert.deepEqual(s.log.at(-1), ['focus', '본문 제목', false]);
});

test('종목 검색에서 열었다 닫으면 종목검색 버튼으로, 버튼이 없으면 본문 제목으로 간다', () => {
  const s = screen({ keys: ['A'] });
  leaveDetail(s.findMain, { key: null, scrollY: 120 }, () => s.search, s)();
  assert.deepEqual(s.log, [['scroll', 120], ['focus', '종목검색', true]]);
  const gone = screen();
  leaveDetail(gone.findMain, { key: null, scrollY: 0 }, () => null, gone)();
  assert.deepEqual(gone.log.at(-1), ['focus', '본문 제목', false]);
});
