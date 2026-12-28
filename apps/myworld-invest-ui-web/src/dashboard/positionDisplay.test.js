/* 대시보드 표시 판정. 값은 모두 지어낸 것이다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  ACCOUNT_FALLBACK_NOTICE, MANUAL_FX_NOTICE, STALE_NOTICE,
  comparePositions, dashboardNotices, dashboardScreen, failedBrokerActions, filteredSummary, hasAccountFallback,
  hasValue, isManual, krwText, manualGroupsOf, moneyText, numberText, percentText, signedMoneyText, staleTimeText, tone,
  PENDING_LABEL, accountText, colorPnl, inRank, nextSort, positionKey, profitKrwOf, rankOf, sharesText, showsBrokerAssets, sortPositions,
  DEFAULT_SORT, sortOptions, positionWeightText, sortValue, transactionDisplay, weightText,
} from './positionDisplay.js';
import { BROKER_COLORS, BROKER_COLOR_FALLBACK, brokerColor, brokerLabel } from './brokers.js';
import { BROKER_KEY_TOUR_STEPS, INVEST_TOUR_STEPS } from '../tour/tourSteps.js';

test('brokerCode가 MANUAL인 줄만 직접 입력이다', () => {
  assert.equal(isManual({ brokerCode: 'MANUAL' }), true);
  assert.equal(isManual({ brokerCode: 'TOSS' }), false);
  assert.equal(isManual(null), false);
  assert.equal(brokerLabel('MANUAL'), '직접 입력');
  assert.equal(brokerLabel('TOSS'), '토스증권');
  assert.equal(brokerLabel('NEW'), 'NEW');
});

test('직접 입력 배지 색은 토큰이다(색 값을 직접 쓰지 않는다)', () => {
  assert.match(brokerColor('MANUAL'), /^var\(--[a-z0-9-]+\)$/);
});

test('값이 없는 칸은 0이 아니라 "-"로 보인다', () => {
  assert.equal(moneyText(null, 'KRW'), '-');
  assert.equal(moneyText(undefined, 'USD'), '-');
  assert.equal(krwText(null), '-');
  assert.equal(signedMoneyText(null, 'KRW'), '-');
  assert.equal(percentText(null), '-');
  assert.equal(numberText(null), '-');
  assert.equal(hasValue(0), true);
  assert.equal(hasValue(''), false);
  assert.equal(hasValue('abc'), false);
});

test('값이 있으면 종목 통화로 적는다', () => {
  assert.equal(moneyText(71500, 'KRW'), '71,500원');
  assert.equal(moneyText(12.5, 'USD'), '$12.50');
  assert.equal(moneyText(0, 'KRW'), '0원');
  assert.equal(krwText(1234567.4), '1,234,567원');
  assert.equal(signedMoneyText(1500, 'KRW'), '+1,500원');
  assert.equal(signedMoneyText(-2.5, 'USD'), '-$2.50');
  assert.equal(percentText(3.14159), '+3.14%');
  assert.equal(percentText(-1), '-1.00%');
  assert.equal(numberText(1234.6), '1,235');
  assert.equal(tone(null), 0);
  assert.equal(tone(-3), -3);
  assert.deepEqual([5, -5, 0, null].map(colorPnl), ['var(--color-up)', 'var(--color-down)', 'var(--color-text-2)', 'var(--color-text-2)']);
});

test('정렬: 값이 없는 줄은 어느 방향이든 맨 아래', () => {
  const rows = [{ id: 'none', currentPrice: null }, { id: 'low', currentPrice: 10 }, { id: 'high', currentPrice: 30 }];
  const order = (dir) => [...rows].sort((a, b) => comparePositions(a, b, 'currentPrice', dir)).map((r) => r.id);
  assert.deepEqual(order(-1), ['high', 'low', 'none']);
  assert.deepEqual(order(1), ['low', 'high', 'none']);
});

test('평가손익 정렬은 원화로 바꾼 값으로 견주고, 바꿀 수 없는 해외 줄은 맨 아래다', () => {
  const rows = [
    { stockCode: 'KRW1', currency: 'KRW', profitAmount: 5000 },
    { stockCode: 'USD1', currency: 'USD', profitAmount: 10, evaluationAmount: 100, evaluationAmountKrw: 130000 },
    { stockCode: 'USD2', currency: 'USD', profitAmount: 999, evaluationAmount: 100, evaluationAmountKrw: null },
    { stockCode: 'KRW2', currency: 'KRW', profitAmount: -1 },
  ];
  assert.equal(profitKrwOf(rows[1]), 13000);
  assert.equal(profitKrwOf(rows[2]), null);
  assert.equal(profitKrwOf({ currency: 'KRW', profitAmount: null }), null);
  const codes = (sort) => sortPositions(rows, sort).map((r) => r.stockCode);
  assert.deepEqual(codes({ key: 'profitKrw', dir: -1 }), ['USD1', 'KRW1', 'KRW2', 'USD2']);
  assert.deepEqual(codes({ key: 'profitKrw', dir: 1 }), ['KRW2', 'KRW1', 'USD1', 'USD2']);
  assert.equal(rows[0].stockCode, 'KRW1');
});

test('카드의 정렬 넷: 견주는 값이 없는 종목은 맨 뒤에 이름 순으로, 이름 순에서는 제자리에 둔다', () => {
  const usd = { currency: 'USD', evaluationAmount: 100, evaluationAmountKrw: null, profitAmount: 9 };
  const rows = [
    { ...usd, stockName: '하늘', profitRate: null },
    { stockName: '나무', currency: 'KRW', evaluationAmountKrw: 500, profitAmount: -10, profitRate: 1 },
    { ...usd, stockName: '가지', profitRate: null },
    { stockName: '다리', currency: 'KRW', evaluationAmountKrw: 100, profitAmount: 0, profitRate: 0 },
    { stockName: '', stockCode: '라면', currency: 'KRW', evaluationAmountKrw: 300, profitAmount: 20, profitRate: -5 },
  ];
  const options = sortOptions(DEFAULT_SORT);
  assert.deepEqual(options.map((o) => [o.label, sortPositions(rows, o.sort).map((p) => p.stockName || p.stockCode).join(' ')]), [
    ['평가금액 큰 순', '나무 라면 다리 가지 하늘'],
    ['평가손익 큰 순', '라면 다리 나무 가지 하늘'],
    ['수익률 높은 순', '나무 다리 라면 가지 하늘'],
    ['이름 순', '가지 나무 다리 라면 하늘'],
  ]);
  assert.equal(options[0].value, sortValue(DEFAULT_SORT));
});

test('표의 어느 열 머리로 정렬해도 고르기에 그 이름이 있다', () => {
  for (const key of ['quantity', 'avgPrice', 'currentPrice', 'evaluationAmountKrw', 'profitKrw']) {
    for (const dir of [-1, 1]) assert.equal(sortOptions({ key, dir }).filter((o) => o.value === sortValue({ key, dir })).length, 1, `${key} ${dir}`);
  }
  assert.deepEqual(sortOptions({ key: 'profitKrw', dir: 1 }).map((o) => o.label), ['평가금액 큰 순', '평가손익 큰 순', '수익률 높은 순', '이름 순', '평가손익 작은 순']);
});

test('열 머리: 같은 열은 방향을 뒤집고 다른 열은 큰 값부터', () => {
  assert.deepEqual(nextSort({ key: 'quantity', dir: -1 }, 'quantity'), { key: 'quantity', dir: 1 });
  assert.deepEqual(nextSort({ key: 'quantity', dir: 1 }, 'avgPrice'), { key: 'avgPrice', dir: -1 });
});

test('보유 종목의 글: 소수 수량은 0이 되지 않고, 계좌는 증권사 이름과 명칭이다', () => {
  assert.equal(sharesText(0.25), '0.25');
  assert.equal(sharesText(1200), '1,200');
  assert.equal(sharesText(1e-8), '0.00000001');
  assert.equal(sharesText('2.50000000'), '2.5');
  assert.equal(sharesText(null), '-');
  assert.equal(accountText('토스 일반', '토스증권'), '토스증권 · 토스 일반');
  assert.equal(accountText('', '토스증권'), '토스증권');
  assert.notEqual(positionKey({ keyId: 'K1', stockCode: 'A' }), positionKey({ keyId: 'K2', stockCode: 'A' }));
});

test('증권사 배지의 흰 글자는 바탕과 4.5:1 이상이다', () => {
  const channel = (c) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
  const luminance = (hex) => [1, 3, 5].map((i) => channel(parseInt(hex.slice(i, i + 2), 16) / 255))
    .reduce((sum, v, i) => sum + v * [0.2126, 0.7152, 0.0722][i], 0);
  const colors = [...Object.values(BROKER_COLORS).filter((c) => c.startsWith('#')), BROKER_COLOR_FALLBACK];
  assert.ok(colors.length > 4);
  for (const color of colors) assert.ok(1.05 / (luminance(color) + 0.05) >= 4.5, color);
});

test('키도 직접 입력도 없을 때만 안내 화면이다', () => {
  assert.equal(dashboardScreen(null), 'none');
  assert.equal(dashboardScreen({ hasKeys: false, hasManual: false }), 'guide');
  assert.equal(dashboardScreen({ hasKeys: false }), 'guide');
  assert.equal(dashboardScreen({ hasKeys: false, hasManual: true }), 'dashboard');
  assert.equal(dashboardScreen({ hasKeys: true, hasManual: false }), 'dashboard');
  assert.equal(dashboardScreen({ hasKeys: true }), 'dashboard');
});

test('평소에는 합계 안내가 없고, 없는 칸(옛 응답)은 false로 다룬다', () => {
  assert.deepEqual(dashboardNotices(null, []), []);
  assert.deepEqual(dashboardNotices({}, undefined), []);
  assert.deepEqual(dashboardNotices({ stale: false, staleAt: null, manualFxMissing: false, brokerAssets: [{ keyId: 'K1' }] }, [{ id: 'K1' }]), []);
});

test('manualFxMissing이면 환율 안내 한 줄', () => {
  assert.deepEqual(dashboardNotices({ manualFxMissing: true }, []), [{ key: 'manual-fx', text: MANUAL_FX_NOTICE, action: null }]);
  assert.equal(MANUAL_FX_NOTICE, '환율을 받지 못해 해외 종목은 합계에서 빠졌어요');
});

test('stale이면 조금 전 값 안내, 받은 시각이 있으면 함께', () => {
  assert.equal(STALE_NOTICE, '토스에서 일부를 받지 못해 조금 전 값을 보여 드려요.');
  assert.deepEqual(dashboardNotices({ stale: true, staleAt: null }, []), [{ key: 'stale', text: STALE_NOTICE, action: null }]);
  const at = '2026-01-01T18:04:05Z';
  const [notice] = dashboardNotices({ stale: true, staleAt: at }, []);
  assert.equal(notice.text, `${STALE_NOTICE} (${staleTimeText(at)} 기준)`);
  assert.match(staleTimeText(at), /^\d{2}:\d{2}:05$/);
  assert.equal(staleTimeText('시각 아님'), '');
  assert.equal(staleTimeText(null), '');
  /* stale이 아니면 staleAt이 있어도 보이지 않는다 */
  assert.deepEqual(dashboardNotices({ stale: false, staleAt: at }, []), []);
});

test('accountFallback이 실려 오면 계좌를 다시 고르라는 안내와 키 관리 버튼', () => {
  assert.equal(ACCOUNT_FALLBACK_NOTICE, '저장한 계좌를 찾지 못해 첫 계좌를 보여 드려요. 계좌를 다시 골라 주세요.');
  const expected = [{ key: 'account-fallback', text: ACCOUNT_FALLBACK_NOTICE, action: 'keys' }];
  assert.deepEqual(dashboardNotices({ brokerAssets: [{ keyId: 'K1', accountFallback: true }] }, []), expected);
  assert.deepEqual(dashboardNotices({ keys: [{ id: 'K1', accountFallback: true }] }, []), expected);
  assert.deepEqual(dashboardNotices({}, [{ id: 'K1', accountFallback: true }]), expected);
  assert.equal(hasAccountFallback({ brokerAssets: [{ accountFallback: 'true' }] }, null), false);
});

test('안내는 조금 전 값, 환율, 계좌 순서로 쌓인다', () => {
  const keys = dashboardNotices({ stale: true, manualFxMissing: true, brokerAssets: [{ accountFallback: true }] }, []).map((n) => n.key);
  assert.deepEqual(keys, ['stale', 'manual-fx', 'account-fallback']);
});

test('실패 목록의 버튼: 옛 증권사 키는 키 관리와 직접 입력, 읽지 못한 키는 키 관리만', () => {
  assert.deepEqual(failedBrokerActions({ reason: 'UNSUPPORTED_BROKER' }), ['keys', 'manual']);
  assert.deepEqual(failedBrokerActions({ reason: 'DECRYPT_FAILED' }), ['keys']);
  assert.deepEqual(failedBrokerActions({ reason: 'UNAVAILABLE' }), []);
  assert.deepEqual(failedBrokerActions(null), []);
});

test('계좌 필터에 직접 입력 묶음이 들어간다', () => {
  const dashboard = { brokerAssets: [
    { keyId: 'K1', accountNickname: '토스 일반', brokerCode: 'TOSS' },
    { keyId: 'MANUAL:키움 일반', accountNickname: '키움 일반', brokerCode: 'MANUAL' },
  ] };
  assert.deepEqual(manualGroupsOf(dashboard), [{ id: 'MANUAL:키움 일반', label: '키움 일반', brokerCode: 'MANUAL' }]);
  assert.deepEqual(manualGroupsOf(null), []);
});

test('증권사별 자산은 계좌·묶음이 둘 이상일 때만 보인다', () => {
  assert.equal(showsBrokerAssets([{ keyId: 'K1' }, { keyId: 'MANUAL:키움 일반' }]), true);
  assert.equal(showsBrokerAssets([{ keyId: 'K1' }]), false);
  assert.equal(showsBrokerAssets([]), false);
  assert.equal(showsBrokerAssets(undefined), false);
  assert.equal(weightText('12.34'), '12.3%');
  assert.equal(weightText(null), '-');
});

test('원화로 바꾸지 못해 합계에서 빠진 종목의 비중은 0%가 아니라 "-"이다', () => {
  assert.equal(positionWeightText({ evaluationAmountKrw: null, weight: 0 }), '-');
  assert.equal(positionWeightText({ evaluationAmountKrw: 0, weight: 0 }), '0.0%');
  assert.equal(positionWeightText({ evaluationAmountKrw: 5000, weight: 33.5 }), '33.5%');
});

test('필터 요약: 시세가 없거나 원화로 바꾸지 못한 줄은 평가도 손익도 세지 않는다', () => {
  const positions = [
    { currency: 'KRW', evaluationAmountKrw: 1100, profitAmount: 100 },
    { currency: 'USD', evaluationAmountKrw: 13000, profitAmount: 1 },
    { currency: 'USD', evaluationAmountKrw: null, profitAmount: 5 },
    { currency: 'KRW', evaluationAmountKrw: null, profitAmount: null },
  ];
  const summary = filteredSummary(positions, 1300);
  assert.equal(summary.count, 4);
  assert.equal(summary.evalKrw, 14100);
  assert.equal(summary.profitKrw, 1400);
  assert.equal(summary.purchaseKrw, 12700);
  assert.ok(Math.abs(summary.profitRate - (1400 / 12700) * 100) < 1e-9);
  /* 환율이 없으면 해외 줄은 모두 뺀다 */
  assert.deepEqual(filteredSummary(positions, null), { evalKrw: 1100, profitKrw: 100, purchaseKrw: 1000, profitRate: 10, count: 4 });
  assert.deepEqual(filteredSummary([], 1300), { evalKrw: 0, profitKrw: 0, purchaseKrw: 0, profitRate: 0, count: 0 });
});

test('체결내역: 단가·금액이 null이면 0이 아니라 "-", 결제 전이면 미결제', () => {
  /* 토스의 미결제 매매는 단가가 null이다 */
  const pending = transactionDisplay({ currency: 'KRW', price: null, amount: 70000, settled: false });
  assert.deepEqual(pending, { price: '-', amount: '70,000원', pending: true });
  assert.equal(PENDING_LABEL, '미결제');
  const usdPending = transactionDisplay({ currency: 'USD', price: null, amount: null, settled: false });
  assert.deepEqual(usdPending, { price: '-', amount: '-', pending: true });
  /* 결제된 줄은 그대로. 0은 있는 값이다 */
  assert.deepEqual(transactionDisplay({ currency: 'KRW', price: 70000, amount: 0, settled: true }), { price: '70,000원', amount: '0원', pending: false });
  assert.deepEqual(transactionDisplay({ currency: 'USD', price: 12.5, amount: 25, settled: true }), { price: '$12.50', amount: '$25.00', pending: false });
  /* settled 칸이 없는 옛 응답은 결제된 것으로 본다 */
  assert.equal(transactionDisplay({ currency: 'KRW', price: 1, amount: 1 }).pending, false);
  assert.equal(transactionDisplay(null).pending, false);
});

test('가이드는 토스만 말하고 "토스증권 기반" 한 줄과 직접 입력 단계가 있다', () => {
  const all = [...INVEST_TOUR_STEPS, ...BROKER_KEY_TOUR_STEPS];
  const words = all.map((s) => `${s.title} ${s.description}`).join('\n');
  assert.doesNotMatch(words, /키움|KIS|한국투자|이베스트/);
  const basis = 'invest는 토스증권 Open API 기반입니다. 다른 증권사 종목은 직접 입력으로 함께 볼 수 있습니다.';
  assert.ok(INVEST_TOUR_STEPS.some((s) => s.description.includes(basis)));
  assert.ok(BROKER_KEY_TOUR_STEPS.some((s) => s.description.includes(basis)));
  assert.ok(INVEST_TOUR_STEPS.some((s) => s.selector === '[data-tour="manual-holdings"]'));
  /* 증권사 고르기 칸은 없어졌다 */
  assert.ok(!BROKER_KEY_TOUR_STEPS.some((s) => s.selector.includes('key-broker')));
});

test('적어 둔 순서(rankOf)로 늘어놓으면 값이 바뀌어도 자리가 그대로고, 거른 목록에서도 앞뒤가 같다', () => {
  const held = (stockCode, evaluationAmountKrw) => ({ keyId: 'K1', currency: 'KRW', stockCode, evaluationAmountKrw });
  const rank = rankOf(sortPositions([held('A', 1), held('B', 3), held('C', 2)], { key: 'evaluationAmountKrw', dir: -1 }));
  const codes = (list) => inRank(list, rank).map((p) => p.stockCode).join('');
  assert.equal(codes([held('A', 9), held('B', 1), held('C', 5)]), 'BCA');
  assert.equal(codes([held('A', 9), held('C', 5)]), 'CA');
  /* 순서를 정한 뒤 생긴 종목은 맨 뒤다 */
  assert.equal(codes([held('NEW', 99), held('A', 9), held('B', 1)]), 'BANEW');
});
