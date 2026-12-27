/**
 * @작성자 : zemnnni
 * @파일명 : dividend
 * @작성일 : 2026-12-27
 * @설명 : 배당 계산기의 계산. 종목 줄과 합계가 같은 함수를 쓴다.
 *        환율을 모르면(null·빈 값·0 이하) 해외 배당은 원화로 바꾸지 않고 합계에서 뺀다. 환율을 지어내지 않는다.
 */
import { hasValue } from './positionDisplay.js';

export const FREQ_OPTIONS = [
  { value: 'ANNUAL', label: '연 1회', factor: 1 },
  { value: 'SEMI', label: '연 2회', factor: 2 },
  { value: 'QUARTERLY', label: '분기(4회)', factor: 4 },
  { value: 'MONTHLY', label: '월배당', factor: 12 },
];

export const dividendKey = (p) => `${p.stockCode}_${p.keyId}`;

/*
 * 한 종목의 예상 연간 배당. native는 종목 통화 금액이고 배당을 넣지 않았으면 0이다.
 * krw는 원화 금액이고 환율을 몰라 바꾸지 못하면 null이다.
 */
export function annualDividend(position, entry, usdKrwRate) {
  const dps = Number(entry?.dps);
  const factor = FREQ_OPTIONS.find((f) => f.value === (entry?.frequency ?? 'QUARTERLY'))?.factor ?? 4;
  const native = dps > 0 ? dps * factor * Number(position.quantity) : 0;
  if (position.currency !== 'USD') return { native, krw: native };
  const rate = hasValue(usdKrwRate) ? Number(usdKrwRate) : 0;
  return { native, krw: rate > 0 ? native * rate : null };
}

/*
 * 배당을 넣은 종목의 합계. annual·monthly는 원화로 아는 것만 더하고, 하나도 없으면 null이다.
 * fxMissing은 환율이 없어 빠진 해외 종목이 있다는 뜻이다.
 */
export function dividendTotals(positions, dividendData, usdKrwRate) {
  const set = positions
    .map((p) => annualDividend(p, dividendData[dividendKey(p)], usdKrwRate))
    .filter((d) => d.native > 0);
  const known = set.filter((d) => d.krw !== null);
  const annual = known.length > 0 ? known.reduce((sum, d) => sum + d.krw, 0) : null;
  return {
    annual,
    monthly: annual === null ? null : annual / 12,
    count: set.length,
    fxMissing: known.length < set.length,
  };
}
