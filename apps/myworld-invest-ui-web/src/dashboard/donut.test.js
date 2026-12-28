/* 도넛의 조각과 모양. 종목과 비중은 모두 지어낸 것이다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { donutSlices, stockShares } from './donut.js';

const SIZE = 140;
const share = (pct, color = 'c') => ({ label: '지어낸 종목', pct, color });

/* 호의 시작점과 끝점이 화면에서 갈라져 있는가. 같으면 브라우저가 호를 그리지 않는다 */
function arcs(path) {
  const n = '(-?[\\d.e-]+)';
  const out = [];
  let from = null;
  for (const [, cmd, args] of path.matchAll(/([MLAZ])([^MLAZ]*)/g)) {
    const v = [...args.matchAll(new RegExp(n, 'g'))].map((m) => Number(m[1]));
    const to = v.slice(-2);
    if (cmd === 'A') out.push(Math.hypot(to[0] - from[0], to[1] - from[1]));
    if (cmd !== 'Z') from = to;
  }
  return out;
}
const isFullRing = (path) => (path.match(/Z/g) ?? []).length === 2 && !path.includes('L') && arcs(path).length === 4;

test('한 조각이 100%면 고리 전체를 그리고, 어느 호도 시작점과 끝점이 같지 않다', () => {
  const slices = donutSlices([share(100, 'one')], SIZE);
  assert.equal(slices.length, 1);
  assert.equal(slices[0].color, 'one');
  assert.ok(isFullRing(slices[0].path));
  for (const chord of arcs(slices[0].path)) assert.ok(chord > 1, String(chord));
});

test('다른 조각이 아주 작아 거의 100%여도(99.999%) 고리 전체다', () => {
  const slices = donutSlices([share(99.999, 'big'), share(0.001, 'tiny')], SIZE);
  assert.deepEqual(slices.map((s) => s.color), ['big']);
  assert.ok(isFullRing(slices[0].path));
});

test('그리는 가장 작은 조각 곁의 큰 조각도 호가 이어진다', () => {
  const slices = donutSlices([share(99.89), share(0.11)], SIZE);
  assert.equal(slices.length, 2);
  for (const slice of slices) for (const chord of arcs(slice.path)) assert.ok(chord > 0.1, String(chord));
});

test('값이 모두 0이거나 없으면 조각이 없다', () => {
  assert.deepEqual(donutSlices([share(0), share(0)], SIZE), []);
  assert.deepEqual(donutSlices([], SIZE), []);
  assert.deepEqual(stockShares([{ stockCode: 'A', weight: 0 }, { stockCode: 'B', weight: null }]), []);
  assert.deepEqual(stockShares(null), []);
});

test('위 다섯 종목과 나머지 합(기타)', () => {
  const positions = [40, 20, 15, 10, 8, 4, 3].map((weight, i) => ({ stockCode: `FAKE${i}`, stockName: i ? `지어낸${i}` : '', weight }));
  const shares = stockShares(positions);
  assert.deepEqual(shares.map((s) => [s.label, s.pct]), [['FAKE0', 40], ['지어낸1', 20], ['지어낸2', 15], ['지어낸3', 10], ['지어낸4', 8], ['기타', 7]]);
  assert.equal(new Set(shares.map((s) => s.color)).size, 6);
  assert.deepEqual(stockShares([{ stockCode: 'ONE', weight: '100' }]).map((s) => s.label), ['ONE']);
});

test('이름이 같은 종목이 두 계좌에 있으면 그 줄에만 계좌를 적어 구별한다', () => {
  const held = (stockName, weight, brokerCode, accountNickname) => ({ stockCode: 'FAKE', stockName, weight, brokerCode, accountNickname });
  const shares = stockShares([held('지어낸전자', 50, 'TOSS', '지어낸 일반'), held('지어낸화학', 30, 'TOSS', '지어낸 일반'), held('지어낸전자', 20, 'MANUAL', '지어낸 연금')]);
  assert.deepEqual(shares.map((s) => [s.label, s.account]), [
    ['지어낸전자', '토스증권 · 지어낸 일반'], ['지어낸화학', undefined], ['지어낸전자', '직접 입력 · 지어낸 연금'],
  ]);
});
