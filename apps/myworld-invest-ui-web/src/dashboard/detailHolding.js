/**
 * @작성자 : zemnnni
 * @파일명 : detailHolding
 * @작성일 : 2026-12-29
 * @설명 : 열어 둔 종목 상세가 대시보드의 어느 줄을 따라가는지 정한다. 직접 입력 줄의 열쇠(positionKey)에는 묶음 이름이 들어 있어,
 *        상세를 연 채 묶음 이름을 바꾸면 열쇠도 바뀐다. 그때는 새 열쇠를 따라가고, 새 대시보드가 올 때까지는 옛 열쇠의 줄을 보인다.
 */
import { positionKey } from './positionDisplay.js';

/* 서버(dashboard.ManualKeyID)와 같은 꼴 */
const manualKeyId = (label) => `MANUAL:${label}`;

/* 직접 입력 줄(row)을 body로 고쳤을 때 묶음 이름만 바뀌었으면 { from, to(바뀌기 전과 뒤의 열쇠), keyId, accountNickname }. 종목이 바뀌었으면 다른 줄이라 null이다 */
export function holdingRename(row, body) {
  if (row.stockCode !== body.stockCode || row.accountLabel === body.accountLabel) return null;
  const keyId = manualKeyId(body.accountLabel);
  return { from: positionKey({ ...row, keyId: manualKeyId(row.accountLabel) }), to: positionKey({ ...row, keyId }), keyId, accountNickname: body.accountLabel };
}

/* 상세(ctx)가 바로 그 줄이면 새 이름을 따라가게 한 ctx, 아니면 그대로 */
export function followRename(ctx, rename) {
  if (!rename || !ctx?.position || positionKey(ctx.position) !== rename.from) return ctx;
  const { from, keyId, accountNickname } = rename;
  return { ...ctx, position: { ...ctx.position, keyId, accountNickname }, renamedFrom: from };
}

/* 상세가 보일 지금 줄. 대시보드에 없으면 null */
export function detailHoldingOf(positions, ctx) {
  if (!ctx?.position) return null;
  const find = (key) => positions?.find((p) => positionKey(p) === key);
  return find(positionKey(ctx.position)) ?? (ctx.renamedFrom ? find(ctx.renamedFrom) : null) ?? null;
}
