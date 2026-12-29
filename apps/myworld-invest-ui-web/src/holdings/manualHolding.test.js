/* 보유 종목 직접 입력 폼의 판단. 값은 모두 지어낸 것이다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  EMPTY_HOLDING_FORM, HOLDINGS_EMPTY_NOTE, INVEST_BASIS_NOTE,
  avgPriceLabel, avgPriceText, dividendLabel, groupByLabel, holdingFormOf, holdingPatch, labelsOf, normalizeDividend, normalizePrice, normalizeQuantity, pickStock, quantityText, saveFailure,
  searchStatusText, stockOfSearchItem, validateHolding,
} from './manualHolding.js';

test('종목 검색 상태 글: 찾는 중, 없음, 건수. 찾기 전에는 비어 있다', () => {
  assert.equal(searchStatusText(true, null), '찾는 중…');
  assert.equal(searchStatusText(false, null), '');
  assert.equal(searchStatusText(false, []), '검색 결과가 없습니다');
  assert.equal(searchStatusText(false, [{}, {}]), '검색 결과 2건');
});

const KR = { stockCode: '000001', name: '지어낸전자', market: 'KOSPI', currency: 'KRW' };
const US = { stockCode: 'FAKE', name: 'Made Up Inc', market: 'NASDAQ', currency: 'USD' };
const filled = (over = {}) => ({ accountLabel: '키움 일반', stock: KR, quantity: '10', avgPrice: '71500', memo: '', ...over });

test('안내 문구는 spec에 적힌 글 그대로다', () => {
  assert.equal(INVEST_BASIS_NOTE, 'invest는 토스증권 Open API 기반입니다. 다른 증권사 종목은 직접 입력으로 함께 볼 수 있습니다.');
  assert.equal(HOLDINGS_EMPTY_NOTE, '키움 같은 다른 증권사 종목을 직접 적어 두면 함께 보입니다.');
});

test('다 맞으면 보낼 본문을 준다: 앞뒤 공백을 다듬고 평균단가는 글자열로', () => {
  const { errors, body } = validateHolding(filled({ accountLabel: '  키움 일반 ', quantity: ' 10 ', avgPrice: '071500.50', memo: ' 장기 ' }));
  assert.deepEqual(errors, {});
  assert.deepEqual(body, { accountLabel: '키움 일반', stockCode: '000001', quantity: '10', avgPrice: '71500.5', dividendPerShare: null, memo: '장기' });
});

test('빈 폼은 틀린 칸을 한 번에 모두 알려 준다(메모는 비워도 된다)', () => {
  const { errors, body } = validateHolding(EMPTY_HOLDING_FORM);
  assert.equal(body, null);
  assert.deepEqual(Object.keys(errors).sort(), ['accountLabel', 'avgPrice', 'quantity', 'stockCode']);
  assert.equal(errors.stockCode, '종목을 골라 주세요.');
});

test('묶음 이름은 1~20자다(글자 수로 센다)', () => {
  assert.equal(validateHolding(filled({ accountLabel: '가'.repeat(20) })).errors.accountLabel, undefined);
  assert.equal(validateHolding(filled({ accountLabel: '가'.repeat(21) })).errors.accountLabel, '계좌 묶음 이름은 1~20자로 적어 주세요.');
  assert.equal(validateHolding(filled({ accountLabel: '   ' })).errors.accountLabel, '계좌 묶음 이름은 1~20자로 적어 주세요.');
  assert.equal(validateHolding(filled({ accountLabel: '😀'.repeat(20) })).errors.accountLabel, undefined);
});

test('수량은 0보다 크고 10억 이하, 소수 8자리까지다(글자열로 견준다)', () => {
  const message = '수량은 0보다 크고 10억 이하로, 소수 8자리까지 적을 수 있습니다.';
  for (const bad of ['', '0', '0.0', '-1', '1e3', '1,000', '.5', '5.', '0.000000001', '1.123456789', '1000000000.00000001', '1000000001', '10000000000', '열']) {
    assert.equal(validateHolding(filled({ quantity: bad })).errors.quantity, message, bad);
  }
  for (const [raw, sent] of [['0.00000001', '0.00000001'], ['0.25', '0.25'], ['1000000000', '1000000000'], ['999999999.99999999', '999999999.99999999'], ['003.500', '3.5']]) {
    assert.equal(normalizeQuantity(raw), sent, raw);
    assert.equal(validateHolding(filled({ quantity: raw })).body.quantity, sent, raw);
  }
});

test('평균단가는 0 초과 1조 미만, 소수 8자리까지다', () => {
  assert.equal(normalizePrice('0.00000001'), '0.00000001');
  assert.equal(normalizePrice('12.500'), '12.5');
  assert.equal(normalizePrice('999999999999'), '999999999999');
  assert.equal(normalizePrice('007'), '7');
  for (const bad of ['', '0', '0.0', '-1', '1e5', '1,000', '.5', '5.', '0.000000001', '1000000000000', '$10']) {
    assert.equal(normalizePrice(bad), null, bad);
    assert.equal(validateHolding(filled({ avgPrice: bad })).errors.avgPrice, '평균단가는 0보다 크고 소수 8자리까지 적을 수 있습니다.', bad);
  }
});

test('메모는 100자까지다', () => {
  assert.equal(validateHolding(filled({ memo: '가'.repeat(100) })).errors.memo, undefined);
  assert.equal(validateHolding(filled({ memo: '가'.repeat(101) })).errors.memo, '메모는 100자까지 적을 수 있습니다.');
});

test('스크립트 꼴 글자도 값 그대로 본문에 담긴다(바꾸거나 지우지 않는다. 화면은 글자로만 그린다)', () => {
  const label = '<b>묶음</b>';
  const memo = '<script>alert(1)</script>';
  const { body } = validateHolding(filled({ accountLabel: label, memo }));
  assert.equal(body.accountLabel, label);
  assert.equal(body.memo, memo);
});

test('평균단가 이름표는 고른 종목의 통화를 따른다', () => {
  assert.equal(avgPriceLabel(null), '평균단가');
  assert.equal(avgPriceLabel(KR), '평균단가 (원)');
  assert.equal(avgPriceLabel(US), '평균단가 (USD)');
});

test('검색 결과를 폼의 종목으로: 국내는 원화, 그 밖은 달러', () => {
  assert.deepEqual(stockOfSearchItem({ stockCode: '000001', nameKr: '지어낸전자', nameEn: 'Made Up', market: 'KOSPI', country: 'KR' }), KR);
  assert.deepEqual(stockOfSearchItem({ stockCode: 'FAKE', nameKr: null, nameEn: 'Made Up Inc', market: 'NASDAQ', country: 'US' }), US);
  assert.equal(stockOfSearchItem({ nameKr: '코드 없음' }), null);
  assert.equal(stockOfSearchItem(null), null);
});

test('저장된 줄을 고치기 폼으로 바꾼다', () => {
  const form = holdingFormOf({ id: 'ROW1', accountLabel: '키움 일반', stockCode: 'FAKE', stockName: 'Made Up Inc', market: 'NASDAQ', currency: 'USD', quantity: 3, avgPrice: 12.5, memo: null });
  assert.deepEqual(form, { accountLabel: '키움 일반', stock: US, quantity: '3', avgPrice: '12.5', dividendPerShare: '', dividendFor: 'FAKE', memo: '' });
  assert.equal(holdingFormOf({ stockCode: 'FAKE', currency: 'USD', quantity: 1, avgPrice: 1e-7 }).avgPrice, '0.0000001');
  assert.deepEqual(holdingFormOf(null), EMPTY_HOLDING_FORM);
});

test('메모만 고쳐 보내면 수량과 평균단가는 저장된 글자열 그대로다', () => {
  /* 숫자 칸은 브라우저가 double로 읽어 끝자리를 잃은 값이다 */
  const rowOf = (quantity, avgPrice) => ({
    accountLabel: '키움 일반', stockCode: 'FAKE', stockName: 'Made Up Inc', currency: 'USD', memo: null,
    quantity: Number(quantity), quantityText: quantity, avgPrice: Number(avgPrice), avgPriceText: avgPrice,
  });
  const rows = [
    ...['98765432.12345678', '1234567890.12345678', '123456789012.12345678'].map((price) => rowOf('3', price)),
    ...['0.25', '3.5', '0.00000001', '12.34567891'].map((quantity) => rowOf(quantity, '12.5')),
  ];
  for (const row of rows) {
    const { errors, body } = validateHolding({ ...holdingFormOf(row), memo: '메모만 고침' });
    assert.deepEqual(errors, {}, row.avgPriceText);
    assert.equal(body.quantity, row.quantityText);
    assert.equal(body.avgPrice, row.avgPriceText);
  }
});

test('서버의 칸별 오류는 그 칸 아래로, 그 밖의 실패는 폼 아래 한 줄로', () => {
  assert.deepEqual(
    saveFailure({ stockCode: '종목 목록에 없는 종목입니다.', quantity: '수량은 1 이상 10억 이하의 정수로 적어 주세요.' }, '요청 값이 올바르지 않습니다.'),
    { fields: { stockCode: '종목 목록에 없는 종목입니다.', quantity: '수량은 1 이상 10억 이하의 정수로 적어 주세요.' }, message: '' },
  );
  assert.deepEqual(saveFailure({}, '같은 묶음에 이미 있는 종목입니다.'), { fields: {}, message: '같은 묶음에 이미 있는 종목입니다.' });
  assert.deepEqual(saveFailure(undefined, '서버에 연결할 수 없습니다.'), { fields: {}, message: '서버에 연결할 수 없습니다.' });
  /* 폼에 없는 칸의 오류가 섞여 있으면 숨기지 않고 한 줄도 같이 보인다 */
  assert.deepEqual(saveFailure({ id: '잘못된 값', memo: '메모는 100자까지 적을 수 있습니다.' }, '요청 값이 올바르지 않습니다.'),
    { fields: { memo: '메모는 100자까지 적을 수 있습니다.' }, message: '요청 값이 올바르지 않습니다.' });
});

test('목록의 수량과 평균단가 글', () => {
  assert.equal(quantityText(1200), '1,200주');
  assert.equal(quantityText('1000000000'), '1,000,000,000주');
  assert.equal(quantityText('999999999.99999999'), '999,999,999.99999999주');
  assert.equal(quantityText('0.00000001'), '0.00000001주');
  assert.equal(quantityText(1e-8), '0.00000001주');
  assert.equal(quantityText(null), '-');
  assert.equal(avgPriceText(71500, 'KRW'), '71,500원');
  assert.equal(avgPriceText(12.5, 'USD'), '$12.50');
  assert.equal(avgPriceText(0.12345678, 'USD'), '$0.12345678');
  assert.equal(avgPriceText(null, 'USD'), '-');
});

test('목록의 평균단가는 서버의 글자열 그대로다: 숫자로 바꾸면 잃는 끝자리도 남는다', () => {
  assert.equal(avgPriceText('123456789012.12345678', 'USD'), '$123,456,789,012.12345678');
  assert.equal(avgPriceText('987654321098.87654321', 'KRW'), '987,654,321,098.87654321원');
  assert.equal(avgPriceText('12.5', 'USD'), '$12.50');
  assert.equal(avgPriceText('12', 'USD'), '$12.00');
  assert.equal(avgPriceText('숫자 아님', 'KRW'), '-');
});

test('고쳐 보낼 때 저장된 주당 배당금을 글자열 그대로 함께 보낸다(PUT은 줄 전체를 바꾼다)', () => {
  const row = {
    accountLabel: '키움 일반', stockCode: 'FAKE', stockName: 'Made Up Inc', currency: 'USD', memo: null,
    quantityText: '3', avgPriceText: '12.5', dividendPerShare: 1.23456789, dividendPerShareText: '1.23456789',
  };
  const edited = validateHolding({ ...holdingFormOf(row), memo: '메모만 고침' }).body;
  assert.equal(edited.dividendPerShare, '1.23456789');
  assert.equal(validateHolding(holdingFormOf({ ...row, dividendPerShare: 0, dividendPerShareText: '0' })).body.dividendPerShare, '0');
  /* 글자열 칸이 없는 옛 응답은 숫자로, 값이 없거나 비우면 null을 보내 지운다 */
  assert.equal(validateHolding(holdingFormOf({ ...row, dividendPerShareText: undefined })).body.dividendPerShare, '1.23456789');
  assert.equal(validateHolding(holdingFormOf({ ...row, dividendPerShare: null, dividendPerShareText: null })).body.dividendPerShare, null);
  assert.equal(validateHolding({ ...holdingFormOf(row), dividendPerShare: ' ' }).body.dividendPerShare, null);
});

test('종목을 바꾸면 앞 종목의 배당금을 비우고, 같은 종목을 다시 고르거나 처음 고르면 둔다', () => {
  const form = { ...filled({ stock: US, dividendPerShare: '1.5' }), dividendFor: 'FAKE' };
  const cleared = pickStock(form, null);
  assert.deepEqual([cleared.stock, cleared.dividendPerShare], [null, '1.5']);
  assert.equal(pickStock(cleared, US).dividendPerShare, '1.5');
  const changed = pickStock(cleared, KR);
  assert.deepEqual([changed.dividendPerShare, changed.dividendFor], ['', '000001']);
  assert.equal(pickStock({ ...EMPTY_HOLDING_FORM, dividendPerShare: '2' }, KR).dividendPerShare, '2');
});

test('주당 배당금은 비우거나 0 이상, 소수 8자리까지다', () => {
  for (const [raw, sent] of [['', ''], [' ', ''], ['0', '0'], ['0.00', '0'], ['1200', '1200'], ['1.50', '1.5'], ['0.00000001', '0.00000001']]) assert.equal(normalizeDividend(raw), sent, raw);
  for (const bad of ['-1', '1e3', '1,000', '0.000000001', '1000000000000', '열']) {
    assert.equal(validateHolding(filled({ dividendPerShare: bad })).errors.dividendPerShare, '주당 배당금은 0 이상으로, 소수 8자리까지 적을 수 있습니다.', bad);
  }
  assert.deepEqual([null, KR, US].map(dividendLabel), ['주당 배당금 (선택)', '주당 배당금 (원, 선택)', '주당 배당금 (USD, 선택)']);
});

test('같은 묶음끼리 모으고 묶음 이름순으로 보인다', () => {
  const rows = [
    { id: 'A', accountLabel: '키움 일반' }, { id: 'B', accountLabel: '가나다' }, { id: 'C', accountLabel: '키움 일반' },
  ];
  assert.deepEqual(groupByLabel(rows).map((g) => [g.label, g.items.map((r) => r.id)]), [['가나다', ['B']], ['키움 일반', ['A', 'C']]]);
  assert.deepEqual(labelsOf(rows), ['가나다', '키움 일반']);
  assert.deepEqual(groupByLabel(null), []);
});

/* 저장된 줄을 연 폼에서 change만 고쳐 보낼 것을 낸다 */
const SAVED = { id: 'ROW1', accountLabel: '키움 일반', stockCode: '000001', stockName: '지어낸전자', market: 'KOSPI', currency: 'KRW', quantity: 3, quantityText: '3', avgPrice: 100, avgPriceText: '100', memo: '메모', dividendPerShare: 12, dividendPerShareText: '12' };
const patchOf = (change, row = SAVED) => holdingPatch(row, validateHolding({ ...holdingFormOf(row), ...change }).body);

test('고치기는 창을 열 때와 달라진 칸만, 검사를 거친 모양으로 보낸다', () => {
  assert.deepEqual(patchOf({ memo: ' 새 메모 ' }), { expectedStockCode: '000001', memo: '새 메모' });
  assert.deepEqual(patchOf({ quantity: '04.50', accountLabel: '키움 연금' }), { expectedStockCode: '000001', quantity: '4.5', accountLabel: '키움 연금' });
  assert.deepEqual(patchOf({ dividendPerShare: '' }), { expectedStockCode: '000001', dividendPerShare: null });
  assert.deepEqual(patchOf({ memo: '' }), { expectedStockCode: '000001', memo: '' });
  /* 같은 값을 다르게 적은 것은 고친 것이 아니다 */
  assert.equal(patchOf({ quantity: '3.0', avgPrice: '0100', dividendPerShare: '12.00', memo: '메모 ' }), null);
  assert.equal(patchOf({}, { ...SAVED, memo: null, dividendPerShare: null, dividendPerShareText: null }), null);
});

test('종목을 바꾸면 수량과 단가를 늘 함께 보내고, 배당금은 적었을 때만 보낸다', () => {
  const moved = pickStock(holdingFormOf(SAVED), US);
  assert.deepEqual(patchOf(moved), { expectedStockCode: '000001', stockCode: 'FAKE', quantity: '3', avgPrice: '100' });
  assert.deepEqual(patchOf({ ...moved, dividendPerShare: '12' }), { expectedStockCode: '000001', stockCode: 'FAKE', quantity: '3', avgPrice: '100', dividendPerShare: '12' });
});
