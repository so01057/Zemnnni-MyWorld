/**
 * @작성자 : zemnnni
 * @파일명 : transactions
 * @작성일 : 2026-12-29
 * @설명 : 거래내역 탭의 판단(유형 칩, 한 줄에 보일 글)과 이어 읽기. 유형은 색이 아니라 글자로 구분한다.
 *        tradeType은 매수·매도만 말하므로 읽지 않고 type을 읽는다. 배당이나 입출금이 매도로 보이지 않게 한다.
 */
import { NO_VALUE, hasValue, moneyText, sharesText, transactionDisplay } from './positionDisplay.js';

/* types는 서버의 types 조건이다. 비어 있으면 모든 유형(이자, 수수료, 입출고까지)이다 */
export const TRANSACTION_FILTERS = [
  { key: 'all', label: '전체', types: '' },
  { key: 'trade', label: '매매', types: 'BUY,SELL' },
  { key: 'dividend', label: '배당', types: 'DIVIDEND' },
  { key: 'cash', label: '입출금·환전', types: 'DEPOSIT,WITHDRAWAL,EXCHANGE' },
];

const TYPE_LABELS = {
  BUY: '매수', SELL: '매도', DIVIDEND: '배당', INTEREST: '이자', DEPOSIT: '입금', WITHDRAWAL: '출금',
  EXCHANGE: '환전', FEE: '수수료', TRANSFER_IN: '입고', TRANSFER_OUT: '출고',
};
const TRADES = ['BUY', 'SELL'];
const KST_OFFSET_MS = 9 * 60 * 60 * 1000;

/* 시간대가 든 시각을 한국 시각 "HH:mm"으로. 없거나 읽지 못하면 빈 글자 */
export function kstTimeText(iso) {
  const at = typeof iso === 'string' ? Date.parse(iso) : NaN;
  return Number.isNaN(at) ? '' : new Date(at + KST_OFFSET_MS).toISOString().slice(11, 16);
}

/* 환전은 들어온 줄과 나간 줄이 따로 온다. 취소 줄의 flow는 이미 뒤집힌 값이라 원래 방향으로 되돌려 적는다 */
function typeLabel(type, t) {
  if (type !== 'EXCHANGE') return TYPE_LABELS[type] ?? '기타';
  const cameIn = (t.flow === 'IN') !== (t.cancelled === true);
  return t.flow === 'IN' || t.flow === 'OUT' ? `환전 ${cameIn ? '입금' : '출금'}` : '환전';
}

function priceText(type, t, price) {
  if (type === 'EXCHANGE') {
    return hasValue(t.exchangeRate) ? `환율 ${Number(t.exchangeRate).toLocaleString('ko-KR', { maximumFractionDigits: 4 })}` : '';
  }
  return TRADES.includes(type) || hasValue(t.price) ? price : '';
}

/* 매매가 아닌 줄은 돈이 들어왔는지 나갔는지 부호로도 적는다 */
function amountText(type, t, amount) {
  if (TRADES.includes(type) || amount === NO_VALUE) return amount;
  return `${{ IN: '+', OUT: '-' }[t.flow] ?? ''}${amount}`;
}

/* 거래 한 줄에 보일 글. 그 유형에 없는 칸은 빈 글자다 */
export function transactionRow(t) {
  const type = t.type || t.tradeType || 'OTHER';
  const { price, amount, pending } = transactionDisplay(t);
  const quantity = t.quantityExact ?? (TRADES.includes(type) ? t.quantity : null);
  const settledApart = hasValue(t.netAmount) && hasValue(t.amount) && Number(t.netAmount) !== Number(t.amount);
  return {
    date: t.tradeDate ?? '',
    time: kstTimeText(t.transactionTime),
    label: typeLabel(type, t),
    tone: { BUY: 'buy', SELL: 'sell' }[type] ?? 'other',
    pending,
    cancelled: t.cancelled === true,
    name: t.stockName || t.stockCode || '',
    quantity: hasValue(quantity) ? sharesText(quantity) : '',
    price: priceText(type, t, price),
    amount: amountText(type, t, amount),
    net: settledApart ? moneyText(t.netAmount, t.currency) : '',
  };
}

export const NO_PAGES = { rows: [], cursor: null, hasNext: false };
/* 서버는 0건이면서 다음이 있다고 할 수 있다. 눌러도 아무 일이 없는 것처럼 보이지 않게 이만큼은 이어 읽는다 */
export const READS_AT_ONCE = 3;

/* from(NO_PAGES면 처음) 뒤를 읽어 이어 붙인다. 조건은 cursor 안에 있어 첫 쪽에만 보낸다. 내용이 같은 줄도 지우지 않는다 */
export async function readTransactions(investApi, types, from, options) {
  let pages = from;
  for (let i = 0; i < READS_AT_ONCE; i += 1) {
    const query = pages.cursor ? { cursor: pages.cursor } : { types: types || undefined };
    const got = await investApi.listTransactions(query, options);
    const cursor = got?.nextCursor ?? null;
    pages = { rows: [...pages.rows, ...(got?.transactions ?? [])], cursor, hasNext: got?.hasNext === true && cursor !== null };
    if (!pages.hasNext || pages.rows.length > from.rows.length) break;
  }
  return pages;
}
