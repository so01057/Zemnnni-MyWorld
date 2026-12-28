import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const css = readFileSync(new URL('./index.css', import.meta.url), 'utf8');
const rule = (selector) => css.split(/\r?\n/).find((line) => line.startsWith(`${selector} {`)) ?? '';

test('기프티콘 포커스 테두리는 틈을 채우는 반대색 선을 함께 그린다', () => {
  const focus = rule('.gifticon-card:focus-visible');
  assert.match(focus, /outline: 3px solid var\(--color-primary\); outline-offset: 2px;/);
  assert.match(focus, /box-shadow: 0 0 0 2px var\(--color-text-1\);/);
});

test('사용 완료의 흐림은 그림에만 걸려 카드의 테두리를 흐리지 않는다', () => {
  assert.equal(rule('.gifticon-card.used'), '');
  assert.match(rule('.gifticon-card.used .gifticon-image img'), /filter: blur/);
});
