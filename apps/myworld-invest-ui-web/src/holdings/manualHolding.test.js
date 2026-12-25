/* 보유 종목 직접 입력 폼의 판단. 값은 모두 지어낸 것이다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  EMPTY_HOLDING_FORM, HOLDINGS_EMPTY_NOTE, INVEST_BASIS_NOTE,
  avgPriceLabel, avgPriceText, groupByLabel, holdingFormOf, labelsOf, normalizePrice, quantityText, saveFailure,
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
  assert.deepEqual(body, { accountLabel: '키움 일반', stockCode: '000001', quantity: 10, avgPrice: '71500.5', memo: '장기' });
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

test('수량은 1 이상 10억 이하의 정수만 받는다', () => {
  for (const bad of ['', '0', '-1', '1.5', '1e3', '1,000', '1000000001', '열']) {
    assert.equal(validateHolding(filled({ quantity: bad })).errors.quantity, '수량은 1 이상 10억 이하의 정수로 적어 주세요.', bad);
  }
  for (const good of ['1', '1000000000']) {
    assert.equal(validateHolding(filled({ quantity: good })).errors.quantity, undefined, good);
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
  assert.deepEqual(form, { accountLabel: '키움 일반', stock: US, quantity: '3', avgPrice: '12.5', memo: '' });
  assert.equal(holdingFormOf({ stockCode: 'FAKE', currency: 'USD', quantity: 1, avgPrice: 1e-7 }).avgPrice, '0.0000001');
  assert.deepEqual(holdingFormOf(null), EMPTY_HOLDING_FORM);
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
  assert.equal(quantityText(null), '-');
  assert.equal(avgPriceText(71500, 'KRW'), '71,500원');
  assert.equal(avgPriceText(12.5, 'USD'), '$12.50');
  assert.equal(avgPriceText(0.12345678, 'USD'), '$0.12345678');
  assert.equal(avgPriceText(null, 'USD'), '-');
});

test('같은 묶음끼리 모으고 묶음 이름순으로 보인다', () => {
  const rows = [
    { id: 'A', accountLabel: '키움 일반' }, { id: 'B', accountLabel: '가나다' }, { id: 'C', accountLabel: '키움 일반' },
  ];
  assert.deepEqual(groupByLabel(rows).map((g) => [g.label, g.items.map((r) => r.id)]), [['가나다', ['B']], ['키움 일반', ['A', 'C']]]);
  assert.deepEqual(labelsOf(rows), ['가나다', '키움 일반']);
  assert.deepEqual(groupByLabel(null), []);
});
