/* 장 마감 글과 지수 줄. 값은 모두 지어낸 것이다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { indicatorRows, marketClosedText } from './market.js';

/* 한국 시각 2026-01-05(월) 21:00 */
const NOW = Date.parse('2026-01-05T12:00:00Z');
const closed = (KR, US) => ({ KR: { state: 'CLOSED', nextOpen: KR }, US: { state: 'CLOSED', nextOpen: US } });

test('두 장이 모두 닫혔을 때만 장 마감이고, 먼저 여는 장의 한국 시각을 적는다', () => {
  assert.equal(marketClosedText(closed('2026-01-05T23:00:00Z', '2026-01-05T14:30:00Z'), NOW), '장 마감 · 해외 오늘 23:30 개장');
  assert.equal(marketClosedText(closed('2026-01-05T23:00:00Z', '2026-01-06T14:30:00Z'), NOW), '장 마감 · 국내 내일 08:00 개장');
  assert.equal(marketClosedText(closed('2026-01-08T00:00:00Z', null), NOW), '장 마감 · 국내 1월 8일(목) 09:00 개장');
  assert.equal(marketClosedText(closed(null, null), NOW), '장 마감');
});

test('하나라도 열렸거나 모르거나, 여는 시각이 이미 지났으면 장 마감이라고 하지 않는다', () => {
  assert.equal(marketClosedText({ ...closed(null, null), US: { state: 'OPEN' } }, NOW), '');
  assert.equal(marketClosedText({ KR: { state: 'CLOSED' } }, NOW), '');
  for (const unknown of [null, undefined, {}]) assert.equal(marketClosedText(unknown, NOW), '');
  assert.equal(marketClosedText(closed('2026-01-05T11:59:00Z', null), NOW), '');
});

test('지수는 부호와 함께 적고, 견줄 값이 없으면 등락을, 값이 없으면 항목을 뺀다', () => {
  const rows = indicatorRows([
    { code: 'A', name: '지어낸 지수', value: 1234.5, changeRate: -1.2 }, { code: 'B', name: '지어낸 환율', value: '1380', changeRate: null }, { code: 'C', name: '빈 값', value: null },
  ]);
  assert.deepEqual(rows.map(({ name, value, change }) => [name, value, change]), [['지어낸 지수', '1,234.50', '-1.20%'], ['지어낸 환율', '1,380.00', '']]);
  assert.deepEqual(indicatorRows(null), []);
});
