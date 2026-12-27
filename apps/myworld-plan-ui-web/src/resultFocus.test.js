import assert from 'node:assert/strict';
import test from 'node:test';
import { keepsResultFocus } from './resultFocus.js';

const result = { contains: (el) => el.inResult === true };
const element = (control, inResult = false) => ({ inResult, closest: () => control });
const roleOf = (role) => ({ getAttribute: () => role });

test('결과 안내에 포커스가 있을 때 빈 곳 누름은 포커스를 옮기지 않는다', () => {
  assert.equal(keepsResultFocus(element(null), result, result), true);
  assert.equal(keepsResultFocus(element(roleOf('dialog')), result, result), true);
});

test('단추·입력칸을 누르거나 안내 안을 누르면 막지 않는다', () => {
  assert.equal(keepsResultFocus(element(roleOf(null)), result, result), false);
  assert.equal(keepsResultFocus(element(null, true), result, result), false);
});

test('포커스가 결과 안내에 없거나 안내가 없으면 막지 않는다', () => {
  assert.equal(keepsResultFocus(element(null), {}, result), false);
  assert.equal(keepsResultFocus(element(null), null, null), false);
});
