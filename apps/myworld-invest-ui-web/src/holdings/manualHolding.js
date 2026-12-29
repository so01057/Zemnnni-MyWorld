/**
 * @작성자 : zemnnni
 * @파일명 : manualHolding
 * @작성일 : 2026-12-25
 * @설명 : 보유 종목 직접 입력 폼의 판단(입력 검사, 서버 오류를 칸에 잇기, 통화 표시). 화면 없이 돌 수 있는 순수 함수만 둔다.
 *        검사 규칙과 문구는 서버(myworld-invest internal/holding)와 같다. 서버가 다시 검사하므로 여기서는
 *        보내기 전에 틀린 칸을 바로 알려 주는 데까지만 한다.
 */

export const LABEL_MAX = 20;
export const MEMO_MAX = 100;
export const QUANTITY_MAX = 1_000_000_000;
export const QUANTITY_SCALE_MAX = 8;
export const PRICE_SCALE_MAX = 8;
/* 평균단가는 1조 미만: 정수부 12자리까지 */
export const PRICE_INTEGER_DIGITS_MAX = 12;

export const HOLDING_FIELDS = ['accountLabel', 'stockCode', 'quantity', 'avgPrice', 'dividendPerShare', 'memo'];

export const EMPTY_HOLDING_FORM = { accountLabel: '', stock: null, quantity: '', avgPrice: '', dividendPerShare: '', memo: '' };

export const INVEST_BASIS_NOTE = 'invest는 토스증권 Open API 기반입니다. 다른 증권사 종목은 직접 입력으로 함께 볼 수 있습니다.';
export const HOLDINGS_EMPTY_NOTE = '키움 같은 다른 증권사 종목을 직접 적어 두면 함께 보입니다.';

const text = (v) => (typeof v === 'string' ? v : '');

/* 종목 검색 결과 한 줄을 폼이 들고 있을 종목으로 바꾼다. 통화는 서버 규칙과 같다(국내 KRW, 그 밖은 USD) */
export function stockOfSearchItem(item) {
  if (!item || !text(item.stockCode)) return null;
  return {
    stockCode: item.stockCode,
    name: text(item.nameKr) || text(item.nameEn) || item.stockCode,
    market: text(item.market),
    currency: item.country === 'KR' ? 'KRW' : 'USD',
  };
}

/* 종목 검색 칸 아래 상태 글. 찾기 전(results가 null)과 결과가 있을 때는 건수만 알리거나 비운다 */
export function searchStatusText(searching, results) {
  if (searching) return '찾는 중…';
  if (!Array.isArray(results)) return '';
  return results.length === 0 ? '검색 결과가 없습니다' : `검색 결과 ${results.length}건`;
}

/*
 * 저장된 줄을 고치기 폼으로 바꾼다. 수량·단가는 서버의 글자열(quantityText·avgPriceText)을 그대로 쓴다:
 * JS 숫자는 16자리쯤부터 끝자리를 잃어, 메모만 고쳐 보내도 값이 바뀐다. 두 칸이 없는 옛 응답만 숫자로 채운다.
 */
export function holdingFormOf(row) {
  if (!row) return { ...EMPTY_HOLDING_FORM };
  return {
    accountLabel: text(row.accountLabel),
    stock: {
      stockCode: text(row.stockCode),
      name: text(row.stockName) || text(row.stockCode),
      market: text(row.market),
      currency: row.currency === 'KRW' ? 'KRW' : 'USD',
    },
    quantity: text(row.quantityText) || plainDecimal(row.quantity),
    avgPrice: text(row.avgPriceText) || plainDecimal(row.avgPrice),
    dividendPerShare: text(row.dividendPerShareText) || plainDecimal(row.dividendPerShare),
    dividendFor: text(row.stockCode),
    memo: text(row.memo),
  };
}

/*
 * 폼에서 종목을 고르거나(stock) 비운다(null). 다른 종목으로 바꾸면 적혀 있던 주당 배당금은 앞 종목의 것이라 비운다.
 * dividendFor는 그 배당금이 어느 종목의 것인지다. 종목을 고르기 전에 적은 배당금은 처음 고른 종목의 것이다
 */
export function pickStock(form, stock) {
  if (!stock) return { ...form, stock };
  const others = Boolean(form.dividendFor) && form.dividendFor !== stock.stockCode;
  return { ...form, stock, dividendFor: stock.stockCode, dividendPerShare: others ? '' : form.dividendPerShare };
}

/* 1e-7 같은 지수 표기를 입력 칸에 넣지 않는다 */
function plainDecimal(value) {
  if (value === null || value === undefined) return '';
  const s = String(value);
  if (!/e/i.test(s)) return s;
  const n = Number(value);
  return Number.isFinite(n) ? n.toFixed(PRICE_SCALE_MAX).replace(/\.?0+$/, '') : '';
}

export function avgPriceLabel(stock) {
  if (!stock) return '평균단가';
  return stock.currency === 'KRW' ? '평균단가 (원)' : '평균단가 (USD)';
}

export function dividendLabel(stock) {
  if (!stock) return '주당 배당금 (선택)';
  return stock.currency === 'KRW' ? '주당 배당금 (원, 선택)' : '주당 배당금 (USD, 선택)';
}

export function avgPriceUnit(stock) {
  if (!stock) return '';
  return stock.currency === 'KRW' ? '원' : '$';
}

const countChars = (s) => Array.from(s).length;

/* 폼의 칸을 보낼 모양으로. 읽지 못하는 수는 null이고, 비운 배당금은 빈 글자다 */
function normalizedForm(form) {
  return {
    accountLabel: text(form?.accountLabel).trim(),
    stockCode: text(form?.stock?.stockCode).trim(),
    quantity: normalizeQuantity(text(form?.quantity)),
    avgPrice: normalizePrice(text(form?.avgPrice)),
    dividendPerShare: normalizeDividend(text(form?.dividendPerShare)),
    memo: text(form?.memo).trim(),
  };
}

/*
 * 폼을 검사한다. 틀린 칸은 errors에 칸 이름으로 한 번에 모두 담고, 다 맞으면 보낼 본문(body)을 준다.
 * 수량, 평균단가, 주당 배당금은 자릿수를 잃지 않게 글자열로 보낸다(서버가 숫자 글자열을 그대로 읽는다).
 */
export function validateHolding(form) {
  const errors = {};
  const { accountLabel, stockCode, quantity, avgPrice, dividendPerShare, memo } = normalizedForm(form);
  const labelLength = countChars(accountLabel);
  if (labelLength < 1 || labelLength > LABEL_MAX) errors.accountLabel = '계좌 묶음 이름은 1~20자로 적어 주세요.';

  if (!stockCode) errors.stockCode = '종목을 골라 주세요.';

  if (quantity === null) errors.quantity = '수량은 0보다 크고 10억 이하로, 소수 8자리까지 적을 수 있습니다.';

  if (avgPrice === null) errors.avgPrice = '평균단가는 0보다 크고 소수 8자리까지 적을 수 있습니다.';

  if (dividendPerShare === null) errors.dividendPerShare = '주당 배당금은 0 이상으로, 소수 8자리까지 적을 수 있습니다.';

  if (countChars(memo) > MEMO_MAX) errors.memo = '메모는 100자까지 적을 수 있습니다.';

  if (Object.keys(errors).length > 0) return { errors, body: null };
  return { errors, body: { accountLabel, stockCode, quantity, avgPrice, dividendPerShare: dividendPerShare || null, memo } };
}

/*
 * 창을 열 때의 줄(row)에서 body로 고칠 때 보낼 것(PATCH). 열 때와 달라진 칸만 담는다: 그대로인 칸까지 보내면 그사이
 * 다른 곳에서 고친 값을 옛값으로 덮는다. 종목을 바꿨으면 수량과 단가는 새 종목의 것이라 늘 담고, 배당금은 적었을 때만 담는다
 * (보내지 않으면 서버가 앞 종목의 것을 지운다). 달라진 것이 없으면 null
 */
export function holdingPatch(row, body) {
  const opened = normalizedForm(holdingFormOf(row));
  const before = { ...opened, dividendPerShare: opened.dividendPerShare || null };
  const moves = body.stockCode !== before.stockCode;
  const sent = HOLDING_FIELDS.filter((field) => {
    if (moves && ['quantity', 'avgPrice'].includes(field)) return true;
    if (moves && field === 'dividendPerShare') return body.dividendPerShare !== null;
    return body[field] !== before[field];
  });
  if (sent.length === 0) return null;
  return { expectedStockCode: before.stockCode, ...Object.fromEntries(sent.map((field) => [field, body[field]])) };
}

/* "0012.500" → { integer: "12", decimals: "5", value: "12.5" }. 0 이상의 십진수 글자열이 아니면 null */
function decimalOf(raw) {
  const s = raw.trim();
  if (!/^\d+(\.\d+)?$/.test(s)) return null;
  const [whole, fraction = ''] = s.split('.');
  const integer = whole.replace(/^0+(?=\d)/, '');
  const decimals = fraction.replace(/0+$/, '');
  return { integer, decimals, value: decimals ? `${integer}.${decimals}` : integer };
}

function positiveDecimal(raw) {
  const n = decimalOf(raw);
  return n?.value === '0' ? null : n;
}

/* 0보다 크고 10억 이하, 소수 8자리까지. JS 숫자로 바꾸지 않고 글자열의 자릿수로 견준다. 벗어나면 null */
export function normalizeQuantity(raw) {
  const n = positiveDecimal(raw);
  if (!n || n.decimals.length > QUANTITY_SCALE_MAX) return null;
  const max = String(QUANTITY_MAX);
  if (n.integer.length < max.length) return n.value;
  return n.value === max ? n.value : null;
}

/* 숫자가 아니거나 0 이하, 1조 이상, 소수 8자리 초과면 null */
export function normalizePrice(raw) {
  const n = positiveDecimal(raw);
  if (!n || n.integer.length > PRICE_INTEGER_DIGITS_MAX || n.decimals.length > PRICE_SCALE_MAX) return null;
  return n.value;
}

/* 비웠으면 빈 글자. 0보다 작거나 숫자가 아니거나 1조 이상, 소수 8자리 초과면 null */
export function normalizeDividend(raw) {
  if (raw.trim() === '') return '';
  const n = decimalOf(raw);
  if (!n || n.integer.length > PRICE_INTEGER_DIGITS_MAX || n.decimals.length > PRICE_SCALE_MAX) return null;
  return n.value;
}

/*
 * 저장 실패를 화면에 어떻게 보일지 정한다. 서버가 칸별 오류(fields)를 줬으면 그 칸 아래에 보이고,
 * 폼에 없는 칸의 오류이거나 칸별 오류가 없으면(겹침 409, 상한 400 등) 폼 맨 아래 한 줄(message)로 보인다.
 */
export function saveFailure(fields, message) {
  const known = {};
  let unknown = false;
  Object.entries(fields && typeof fields === 'object' ? fields : {}).forEach(([key, value]) => {
    if (typeof value !== 'string' || value === '') return;
    if (HOLDING_FIELDS.includes(key)) known[key] = value;
    else unknown = true;
  });
  const hasKnown = Object.keys(known).length > 0;
  return { fields: known, message: hasKnown && !unknown ? '' : text(message) };
}

/* "1234567.5" → { whole: "1,234,567", fraction: "5" }. 천 단위 쉼표는 글자열에 넣고 숫자로 바꾸지 않는다(끝자리를 잃는다) */
function grouped(value) {
  const plain = plainDecimal(value);
  if (!/^\d+(\.\d+)?$/.test(plain)) return null;
  const [whole, fraction = ''] = plain.split('.');
  return { whole: whole.replace(/\B(?=(\d{3})+(?!\d))/g, ','), fraction };
}

/* 목록 한 줄의 수량·평균단가 글. 소수 8자리까지 모두 보인다 */
export function quantityText(quantity) {
  const n = grouped(quantity);
  return n ? `${[n.whole, n.fraction].filter(Boolean).join('.')}주` : '-';
}

/* 달러는 소수 둘째 자리까지 채운다($12.50) */
export function avgPriceText(avgPrice, currency) {
  const n = grouped(avgPrice);
  if (!n) return '-';
  if (currency === 'KRW') return `${[n.whole, n.fraction].filter(Boolean).join('.')}원`;
  return `$${n.whole}.${n.fraction.padEnd(2, '0')}`;
}

/* 한 해의 주당 배당금을 말하는 문장의 끝. 통화는 칸의 이름(dividendLabel)과 같게 적는다 */
export function dividendText(value, currency) {
  const n = grouped(value);
  if (!n) return '-';
  const amount = [n.whole, n.fraction].filter(Boolean).join('.');
  return currency === 'KRW' ? `${amount}원이에요` : `${amount} USD예요`;
}

/* 같은 묶음끼리 모아 묶음 이름순으로 보인다. 묶음 안은 받은 순서 그대로 */
export function groupByLabel(rows) {
  const groups = new Map();
  (Array.isArray(rows) ? rows : []).forEach((row) => {
    const label = text(row?.accountLabel);
    if (!groups.has(label)) groups.set(label, []);
    groups.get(label).push(row);
  });
  return [...groups.entries()]
    .sort(([a], [b]) => a.localeCompare(b, 'ko'))
    .map(([label, items]) => ({ label, items }));
}

/* 이미 쓴 묶음 이름(다음 입력의 제안으로 쓴다) */
export function labelsOf(rows) {
  return groupByLabel(rows).map((g) => g.label).filter(Boolean);
}
