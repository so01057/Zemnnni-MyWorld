/**
 * @작성자 : zemnnni
 * @파일명 : positionDisplay
 * @작성일 : 2026-12-25
 * @설명 : 대시보드가 무엇을 어떻게 보일지 정하는 판단. 화면 없이 돌 수 있는 순수 함수만 둔다.
 *        직접 입력 줄(brokerCode MANUAL) 구분, 값이 없는 칸(null)을 0이 아니라 "-"로 보이기,
 *        키도 직접 입력도 없을 때만 안내 화면, 합계 가까이의 한 줄 안내(환율 없음·조금 전 값·첫 계좌)를 맡는다.
 */

export const BROKER_MANUAL = 'MANUAL';
export const BROKER_TOSS = 'TOSS';
export const MANUAL_LABEL = '직접 입력';
export const NO_VALUE = '-';

export const REASON_UNSUPPORTED_BROKER = 'UNSUPPORTED_BROKER';

export const MANUAL_FX_NOTICE = '환율을 받지 못해 해외 종목은 합계에서 빠졌어요';
export const STALE_NOTICE = '토스에서 일부를 받지 못해 조금 전 값을 보여 드려요.';
export const ACCOUNT_FALLBACK_NOTICE = '저장한 계좌를 찾지 못해 첫 계좌를 보여 드려요. 계좌를 다시 골라 주세요.';

export const isManual = (row) => row?.brokerCode === BROKER_MANUAL;

/* 숫자로 보일 값이 있는가. null·빈 글자·숫자가 아닌 값은 없는 것으로 본다(0은 있는 값) */
export function hasValue(v) {
  if (v === null || v === undefined || v === '') return false;
  return Number.isFinite(Number(v));
}

const krw = (n) => Math.round(n).toLocaleString('ko-KR');
const usd = (n) => n.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });

/* 종목 통화로 적은 금액. 값이 없으면 "-" */
export function moneyText(value, currency) {
  if (!hasValue(value)) return NO_VALUE;
  const n = Number(value);
  return currency === 'USD' ? `$${usd(n)}` : `${krw(n)}원`;
}

/* 원화 금액. 값이 없으면 "-" (환율이 없어 원화로 바꾸지 못한 해외 종목. 직접 입력이든 토스 보유분이든 같다) */
export function krwText(value) {
  return hasValue(value) ? `${krw(Number(value))}원` : NO_VALUE;
}

/* 부호를 붙인 손익 금액 */
export function signedMoneyText(value, currency) {
  if (!hasValue(value)) return NO_VALUE;
  const n = Number(value);
  const sign = n >= 0 ? '+' : '-';
  return currency === 'USD' ? `${sign}$${usd(Math.abs(n))}` : `${sign}${krw(Math.abs(n))}원`;
}

export function percentText(value) {
  if (!hasValue(value)) return NO_VALUE;
  const n = Number(value);
  return `${n >= 0 ? '+' : ''}${n.toFixed(2)}%`;
}

/* 비중. 값이 없으면 "-" */
export const weightText = (value) => (hasValue(value) ? `${Number(value).toFixed(1)}%` : NO_VALUE);

/* 종목의 비중. 서버는 원화로 바꾸지 못해 합계에서 뺀 종목에 0을 준다. 0%가 아니라 모르는 값이라 "-"로 보인다 */
export const positionWeightText = (position) => (hasValue(position?.evaluationAmountKrw) ? weightText(position.weight) : NO_VALUE);

/* 단위 없는 숫자(워크 모드의 표). 값이 없으면 "-" */
export function numberText(value) {
  return hasValue(value) ? krw(Number(value)) : NO_VALUE;
}

/* 손익 색을 정할 값. 없으면 0(보통 색) */
export const tone = (value) => (hasValue(value) ? Number(value) : 0);

/* 손익 글자색. 색만으로 뜻을 전하지 않게 늘 부호가 붙은 글과 함께 쓴다 */
export function colorPnl(value) {
  const n = tone(value);
  if (n > 0) return 'var(--color-up)';
  return n < 0 ? 'var(--color-down)' : 'var(--color-text-2)';
}

/* 보유 수량. 소수 주식이 0으로 보이지 않게 8자리까지 적는다 */
export function sharesText(quantity) {
  return hasValue(quantity) ? Number(quantity).toLocaleString('ko-KR', { maximumFractionDigits: 8 }) : NO_VALUE;
}

/* 종목 이름 아래의 계좌 글. 직접 입력 줄은 증권사 이름 자리에 "직접 입력"이 온다 */
export function accountText(nickname, brokerName) {
  return [brokerName, nickname].filter(Boolean).join(' · ');
}

/* 같은 종목이 여러 계좌에 있을 수 있다 */
export const positionKey = (p) => `${p.keyId ?? ''}|${p.currency ?? ''}|${p.stockCode}`;

/* 표 정렬. 값이 없는 줄은 오름·내림 어느 쪽이든 맨 아래에 둔다 */
export function comparePositions(a, b, key, dir) {
  const left = hasValue(a?.[key]);
  const right = hasValue(b?.[key]);
  if (!left && !right) return 0;
  if (!left) return 1;
  if (!right) return -1;
  return (Number(a[key]) - Number(b[key])) * dir;
}

/*
 * 평가손익은 종목 통화로 와서 원과 달러를 그대로 견줄 수 없다. 평가금액의 원화 환산 비율로 원화 손익을 구한다.
 * 원화로 바꿀 수 없으면 null이고, 정렬에서는 값이 없는 줄이 된다.
 */
export function profitKrwOf(p) {
  if (!hasValue(p?.profitAmount)) return null;
  if (p.currency !== 'USD') return Number(p.profitAmount);
  if (!hasValue(p.evaluationAmountKrw) || !(Number(p.evaluationAmount) > 0)) return null;
  return Number(p.profitAmount) * (Number(p.evaluationAmountKrw) / Number(p.evaluationAmount));
}

export const nameOf = (p) => p.stockName || p.stockCode;

const compareNames = (a, b) => nameOf(a).localeCompare(nameOf(b), 'ko');

/*
 * 표와 카드에 보일 순서. sort는 { key, dir }(dir -1은 큰 값부터)이고 받은 배열은 바꾸지 않는다.
 * 견주는 값이 없는 줄은 맨 아래에 이름 순으로 둔다. 이름 순(key가 name)은 이름만 견주므로 시세가 없어도 제자리다.
 */
export function sortPositions(positions, { key, dir }) {
  if (key === 'name') return [...positions].sort((a, b) => compareNames(a, b) * dir);
  const valueOf = (p) => ({ [key]: key === 'profitKrw' ? profitKrwOf(p) : p[key] });
  return positions
    .map((p) => ({ p, value: valueOf(p) }))
    .sort((a, b) => comparePositions(a.value, b.value, key, dir)
      || (hasValue(a.value[key]) ? 0 : compareNames(a.p, b.p)))
    .map(({ p }) => p);
}

/* 늘어놓은 순서를 적어 둔다(positionKey → 차례). 값이 바뀌어도 자리는 그대로 두려고 쓴다 */
export const rankOf = (sorted) => new Map(sorted.map((p, i) => [positionKey(p), i]));

/* 적어 둔 순서로 늘어놓는다. 적히지 않은 종목은 뒤에 온다 */
export function inRank(positions, rank) {
  const place = (p) => rank.get(positionKey(p)) ?? rank.size;
  return [...positions].sort((a, b) => place(a) - place(b));
}

export const DEFAULT_SORT = { key: 'evaluationAmountKrw', dir: -1 };

const sortOption = (key, dir, label) => ({ value: `${key}:${dir}`, label, sort: { key, dir } });

/* 정렬 고르기에 늘 있는 넷 */
const PICKER_SORTS = [
  sortOption('evaluationAmountKrw', -1, '평가금액 큰 순'),
  sortOption('profitKrw', -1, '평가손익 큰 순'),
  sortOption('profitRate', -1, '수익률 높은 순'),
  sortOption('name', 1, '이름 순'),
];

/* 표의 열 머리로만 고를 수 있는 것. 고르면 고르기에도 그 이름으로 보인다 */
const HEADER_ONLY_SORTS = [
  sortOption('evaluationAmountKrw', 1, '평가금액 작은 순'),
  sortOption('profitKrw', 1, '평가손익 작은 순'),
  sortOption('quantity', -1, '수량 많은 순'),
  sortOption('quantity', 1, '수량 적은 순'),
  sortOption('avgPrice', -1, '평균단가 높은 순'),
  sortOption('avgPrice', 1, '평균단가 낮은 순'),
  sortOption('currentPrice', -1, '현재가 높은 순'),
  sortOption('currentPrice', 1, '현재가 낮은 순'),
];

export const sortValue = ({ key, dir }) => `${key}:${dir}`;

/* 정렬 고르기에 보일 것: 늘 있는 넷과, 지금 정렬이 그 밖이면 그것까지 */
export const sortOptions = (sort) => [...PICKER_SORTS, ...HEADER_ONLY_SORTS.filter((o) => o.value === sortValue(sort))];

/* 열 머리를 눌렀을 때: 같은 열이면 방향을 뒤집고, 다른 열이면 큰 값부터 */
export const nextSort = (sort, key) => ({ key, dir: sort.key === key ? -sort.dir : -1 });

/*
 * 대시보드 자리에 무엇을 보일까.
 *   'guide'     — 키도 직접 입력도 없다. 토스 키 등록과 직접 입력 두 길을 안내한다
 *   'dashboard' — 키가 있거나(hasKeys) 직접 입력이 있다(hasManual)
 */
export function dashboardScreen(dashboard) {
  if (!dashboard) return 'none';
  return dashboard.hasKeys === true || dashboard.hasManual === true ? 'dashboard' : 'guide';
}

const two = (n) => String(n).padStart(2, '0');

/* staleAt(UTC RFC 3339)을 보는 사람의 시각 "HH:mm:ss"로. 읽지 못하면 빈 글자 */
export function staleTimeText(staleAt) {
  if (typeof staleAt !== 'string' || staleAt === '') return '';
  const at = new Date(staleAt);
  if (Number.isNaN(at.getTime())) return '';
  return `${two(at.getHours())}:${two(at.getMinutes())}:${two(at.getSeconds())}`;
}

/* 키 정보에 accountFallback: true가 실린 것이 있는가. 서버가 아직 주지 않으면 false */
export function hasAccountFallback(dashboard, keys) {
  const flagged = (list) => Array.isArray(list) && list.some((item) => item?.accountFallback === true);
  return flagged(dashboard?.brokerAssets) || flagged(dashboard?.keys) || flagged(keys);
}

/*
 * 합계 가까이에 보일 한 줄 안내들. 없는 칸(옛 응답)은 false로 다룬다.
 * 한 줄은 { key, text, action }이고 action은 'keys'(키 관리로) 또는 null이다.
 */
export function dashboardNotices(dashboard, keys) {
  const notices = [];
  if (!dashboard) return notices;
  if (dashboard.stale === true) {
    const at = staleTimeText(dashboard.staleAt);
    notices.push({ key: 'stale', text: at ? `${STALE_NOTICE} (${at} 기준)` : STALE_NOTICE, action: null });
  }
  if (dashboard.manualFxMissing === true) {
    notices.push({ key: 'manual-fx', text: MANUAL_FX_NOTICE, action: null });
  }
  if (hasAccountFallback(dashboard, keys)) {
    notices.push({ key: 'account-fallback', text: ACCOUNT_FALLBACK_NOTICE, action: 'keys' });
  }
  return notices;
}

/* 실패한 계좌 한 줄에 둘 버튼. 옛 증권사 키는 키를 지우고 직접 입력하게 두 길을 다 준다 */
export function failedBrokerActions(failed, decryptFailedReason = 'DECRYPT_FAILED') {
  if (failed?.reason === REASON_UNSUPPORTED_BROKER) return ['keys', 'manual'];
  if (failed?.reason === decryptFailedReason) return ['keys'];
  return [];
}

/* "증권사별 자산"은 계좌·묶음이 둘 이상일 때만 뜻이 있다(하나면 총 자산과 같은 숫자다) */
export const showsBrokerAssets = (brokerAssets) => Array.isArray(brokerAssets) && brokerAssets.length >= 2;

/* 계좌 필터에 넣을 직접 입력 묶음(brokerAssets의 MANUAL 줄) */
export function manualGroupsOf(dashboard) {
  const assets = Array.isArray(dashboard?.brokerAssets) ? dashboard.brokerAssets : [];
  return assets.filter(isManual).map((a) => ({ id: a.keyId, label: a.accountNickname ?? '', brokerCode: BROKER_MANUAL }));
}

/*
 * 필터로 고른 종목들의 요약. 시세가 없거나 원화로 바꾸지 못한 줄은 평가금액도 손익도 세지 않는다
 * (평가는 빠지고 손익만 들어가면 수익률이 틀린다).
 */
export function filteredSummary(positions, usdKrwRate) {
  const rate = hasValue(usdKrwRate) ? Number(usdKrwRate) : 0;
  let evalKrw = 0;
  let profitKrw = 0;
  (positions ?? []).forEach((p) => {
    if (!hasValue(p.evaluationAmountKrw) || !hasValue(p.profitAmount)) return;
    const profit = Number(p.profitAmount);
    if (p.currency === 'USD' && rate <= 0) return;
    evalKrw += Number(p.evaluationAmountKrw);
    profitKrw += p.currency === 'USD' ? profit * rate : profit;
  });
  const purchaseKrw = evalKrw - profitKrw;
  const profitRate = purchaseKrw > 0 ? (profitKrw / purchaseKrw) * 100 : 0;
  return { evalKrw, profitKrw, purchaseKrw, profitRate, count: (positions ?? []).length };
}

export const PENDING_LABEL = '미결제';

/*
 * 체결내역 한 줄에 보일 글자. 단가·금액이 null이면(미결제 매매의 단가 등) 0이 아니라 "-"로 보이고,
 * 결제가 끝나지 않은 줄(settled === false)은 "미결제"로 표시한다. settled 칸이 없는 옛 응답은 결제된 것으로 본다.
 */
export function transactionDisplay(t) {
  return {
    price: moneyText(t?.price, t?.currency),
    amount: moneyText(t?.amount, t?.currency),
    pending: t?.settled === false,
  };
}
