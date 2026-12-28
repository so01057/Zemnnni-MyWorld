/**
 * @작성자 : zemnnni
 * @파일명 : donut
 * @작성일 : 2026-12-28
 * @설명 : 종목별 구성 도넛의 조각과 그 모양(SVG path). 화면 없이 돌 수 있는 순수 함수만 둔다.
 *        호는 시작점과 끝점이 같으면 그려지지 않는다. 남는 조각이 하나면 호가 아니라 고리 전체를 그린다.
 */
import { brokerLabel } from './brokers.js';
import { accountText, hasValue, nameOf } from './positionDisplay.js';

export const CHART_COLORS = ['#3172E0', '#2F9E44', '#E03131', '#6741D9', '#E67700', '#0CA678', '#F06595', '#74C0FC', '#A9E34B', '#FFD43B'];
export const TOP_STOCKS = 5;
/* 이보다 작은 조각(%)은 눈에 보이지 않아 그리지 않는다 */
const MIN_PCT = 0.1;

const pctOf = (position) => (hasValue(position?.weight) ? Number(position.weight) : 0);

/*
 * 비중이 큰 순서로 온 종목에서 위 다섯과 나머지 합("기타")을 { label, account, pct, color }로. 비중이 0뿐이면 빈 배열이다.
 * account는 보일 종목 가운데 이름이 같은 것이 또 있을 때만 있다(같은 종목을 두 계좌에 가진 때 줄을 구별한다).
 */
export function stockShares(positions) {
  const list = Array.isArray(positions) ? positions : [];
  const shown = list.filter((p) => pctOf(p) > MIN_PCT);
  const named = shown.slice(0, TOP_STOCKS);
  const repeated = (p) => named.filter((other) => nameOf(other) === nameOf(p)).length > 1;
  const top = named.map((p) => ({
    label: nameOf(p), pct: pctOf(p),
    ...(repeated(p) && { account: accountText(p.accountNickname, brokerLabel(p.brokerCode)) }),
  }));
  const rest = shown.slice(TOP_STOCKS).reduce((sum, p) => sum + pctOf(p), 0);
  const shares = rest > 0 ? [...top, { label: '기타', pct: rest }] : top;
  return shares.map((share, i) => ({ ...share, color: CHART_COLORS[i % CHART_COLORS.length] }));
}

/* 반지름 r의 고리 한쪽 원. 반 바퀴씩 두 번 돌아 시작점으로 온다 */
const circle = (c, r) => `M ${c} ${c - r} A ${r} ${r} 0 1 1 ${c} ${c + r} A ${r} ${r} 0 1 1 ${c} ${c - r} Z`;

/*
 * 조각들을 { path, color }로 바꾼다. 그릴 조각이 하나면 고리 전체(바깥 원과 안쪽 원, fill-rule: evenodd)이고,
 * 없으면 빈 배열이다. 작은 조각을 뺀 만큼은 남은 조각이 나눠 가져 고리에 틈이 생기지 않는다.
 */
export function donutSlices(shares, size) {
  const c = size / 2;
  const outer = size * 0.38;
  const inner = size * 0.22;
  const kept = (shares ?? []).filter((s) => s.pct > MIN_PCT);
  if (kept.length === 1) return [{ path: `${circle(c, outer)} ${circle(c, inner)}`, color: kept[0].color }];

  const whole = kept.reduce((sum, s) => sum + s.pct, 0);
  let done = 0;
  return kept.map((share) => {
    const start = (done / whole) * Math.PI * 2 - Math.PI / 2;
    done += share.pct;
    const end = (done / whole) * Math.PI * 2 - Math.PI / 2;
    const at = (r, angle) => `${c + r * Math.cos(angle)} ${c + r * Math.sin(angle)}`;
    const large = end - start > Math.PI ? 1 : 0;
    const path = `M ${at(outer, start)} A ${outer} ${outer} 0 ${large} 1 ${at(outer, end)} L ${at(inner, end)} A ${inner} ${inner} 0 ${large} 0 ${at(inner, start)} Z`;
    return { path, color: share.color };
  });
}
