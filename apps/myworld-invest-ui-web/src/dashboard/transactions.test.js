/* 거래내역 한 줄의 글과 이어 읽기. 값은 모두 지어낸 것이다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { NO_PAGES, READS_AT_ONCE, kstTimeText, readTransactions, transactionRow } from './transactions.js';

const row = (over) => transactionRow({ tradeDate: '2026-01-05', currency: 'KRW', ...over });

test('유형은 type을 글자로 적는다: 매수가 아니라고 매도가 되지 않는다', () => {
  const labels = {
    BUY: ['매수', 'buy'], SELL: ['매도', 'sell'], DIVIDEND: ['배당', 'other'], INTEREST: ['이자', 'other'], DEPOSIT: ['입금', 'other'], WITHDRAWAL: ['출금', 'other'],
    FEE: ['수수료', 'other'], TRANSFER_IN: ['입고', 'other'], TRANSFER_OUT: ['출고', 'other'], OTHER: ['기타', 'other'], 지어낸유형: ['기타', 'other'],
  };
  for (const [type, [label, tone]] of Object.entries(labels)) {
    const shown = row({ type, tradeType: null });
    assert.deepEqual([shown.label, shown.tone], [label, tone], type);
  }
  /* type이 없는 옛 응답은 tradeType을 읽는다 */
  assert.equal(row({ tradeType: 'BUY' }).label, '매수');
});

test('환전은 들어온 줄과 나간 줄을 가르고 환율을 적는다. 취소 줄은 원래 방향으로 적는다', () => {
  const shown = row({ type: 'EXCHANGE', flow: 'IN', currency: 'USD', amount: 10, exchangeRate: 1380.5 });
  assert.deepEqual([shown.label, shown.price, shown.amount], ['환전 입금', '환율 1,380.5', '+$10.00']);
  assert.equal(row({ type: 'EXCHANGE', flow: 'OUT', amount: 1 }).label, '환전 출금');
  assert.equal(row({ type: 'EXCHANGE', flow: 'OUT', amount: 1, cancelled: true }).label, '환전 입금');
  assert.deepEqual([row({ type: 'EXCHANGE' }).label, row({ type: 'EXCHANGE' }).price], ['환전', '']);
});

test('시각은 한국 시각 HH:mm이고, 없거나 읽지 못하면 비운다', () => {
  assert.equal(kstTimeText('2026-01-05T00:05:00Z'), '09:05');
  assert.equal(kstTimeText('2026-01-05T23:30:00+09:00'), '23:30');
  for (const bad of [null, undefined, '', '시각 아님']) assert.equal(kstTimeText(bad), '');
});

test('금액과 단가가 null이면 0원이 아니라 "-"거나 빈 칸이다', () => {
  const pending = row({ type: 'BUY', quantity: 3, price: null, amount: null, settled: false });
  assert.deepEqual([pending.price, pending.amount, pending.pending, pending.quantity], ['-', '-', true, '3']);
  const moved = row({ type: 'TRANSFER_IN', flow: 'IN', quantityExact: '1.5', amount: null });
  assert.deepEqual([moved.price, moved.amount, moved.quantity], ['', '-', '1.5']);
});

test('소수 수량은 그대로 적고 지수 꼴이나 쓸데없는 0이 보이지 않는다', () => {
  assert.equal(row({ type: 'BUY', quantityExact: 1e-8 }).quantity, '0.00000001');
  assert.equal(row({ type: 'BUY', quantityExact: '0.00000001' }).quantity, '0.00000001');
  assert.equal(row({ type: 'SELL', quantityExact: '2.50000000' }).quantity, '2.5');
});

test('세금이나 수수료로 정산 금액이 다르면 함께 적는다', () => {
  assert.deepEqual([row({ type: 'DIVIDEND', flow: 'IN', amount: 1000, netAmount: 846 }).amount, row({ type: 'DIVIDEND', flow: 'IN', amount: 1000, netAmount: 846 }).net], ['+1,000원', '846원']);
  assert.equal(row({ type: 'DEPOSIT', amount: 1000, netAmount: 1000 }).net, '');
});

const apiOf = (pages) => {
  const asked = [];
  return { asked, listTransactions: async (query) => { asked.push(query); return pages[asked.length - 1]; } };
};

test('조건은 첫 쪽에만, 다음부터는 cursor만 보내고 내용이 같은 줄도 지우지 않는다', async () => {
  const same = { type: 'BUY', stockCode: '000001' };
  const api = apiOf([{ transactions: [same, same], nextCursor: 'c1', hasNext: true }, { transactions: [same], nextCursor: null, hasNext: false }]);
  const first = await readTransactions(api, 'BUY,SELL', NO_PAGES);
  assert.deepEqual([first.rows.length, first.hasNext], [2, true]);
  const all = await readTransactions(api, 'BUY,SELL', first);
  assert.deepEqual([all.rows.length, all.hasNext], [3, false]);
  assert.deepEqual(api.asked, [{ types: 'BUY,SELL' }, { cursor: 'c1' }]);
});

test('0건이면서 다음이 있으면 몇 쪽은 이어 읽되 끝없이 읽지 않는다', async () => {
  const empty = { transactions: [], nextCursor: 'c', hasNext: true };
  const found = apiOf([empty, { transactions: [{}], nextCursor: 'd', hasNext: true }]);
  assert.equal((await readTransactions(found, '', NO_PAGES)).rows.length, 1);
  const none = apiOf(Array.from({ length: 10 }, () => empty));
  assert.deepEqual(await readTransactions(none, '', NO_PAGES), { rows: [], cursor: 'c', hasNext: true, failed: [] });
  assert.equal(none.asked.length, READS_AT_ONCE);
});
