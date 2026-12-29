/* 상세를 연 채 묶음 이름을 바꾼 뒤에도 같은 줄을 따라가는지. 값은 모두 지어낸 것이다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { detailHoldingOf, followRename, holdingRename } from './detailHolding.js';
import { positionKey } from './positionDisplay.js';

const position = (label, stockCode = '000001') => ({ keyId: `MANUAL:${label}`, currency: 'KRW', stockCode, accountNickname: label });
const row = { stockCode: '000001', currency: 'KRW', accountLabel: '가 묶음' };

test('묶음 이름만 바뀌었을 때만 바뀜이고, 열쇠는 대시보드 줄의 것과 같다', () => {
  const rename = holdingRename(row, { stockCode: '000001', accountLabel: '나 묶음' });
  assert.equal(rename.from, positionKey(position('가 묶음')));
  assert.equal(rename.to, positionKey(position('나 묶음')));
  assert.equal(holdingRename(row, { stockCode: '000001', accountLabel: '가 묶음' }), null);
  assert.equal(holdingRename(row, { stockCode: '000002', accountLabel: '나 묶음' }), null);
});

test('새 대시보드가 오기 전에는 옛 줄을, 온 뒤에는 새 이름의 줄을 보인다', () => {
  const [before, after] = [position('가 묶음'), position('나 묶음')];
  const opened = { stockCode: '000001', position: before };
  const ctx = followRename(opened, holdingRename(row, { stockCode: '000001', accountLabel: '나 묶음' }));
  assert.equal(ctx.position.accountNickname, '나 묶음');
  assert.equal(detailHoldingOf([before], ctx), before);
  assert.equal(detailHoldingOf([after], ctx), after);
  assert.equal(detailHoldingOf([], ctx), null);
});

test('다른 줄의 이름을 바꿨거나 종목 검색으로 연 상세는 그대로다', () => {
  const rename = holdingRename(row, { stockCode: '000001', accountLabel: '나 묶음' });
  const other = { stockCode: '000001', position: { ...position('가 묶음'), keyId: 'K1' } };
  const searched = { stockCode: '000001' };
  assert.equal(followRename(other, rename), other);
  assert.equal(followRename(searched, rename), searched);
  assert.equal(followRename(null, rename), null);
  assert.equal(followRename(other, null), other);
  assert.equal(detailHoldingOf([position('가 묶음')], searched), null);
});
