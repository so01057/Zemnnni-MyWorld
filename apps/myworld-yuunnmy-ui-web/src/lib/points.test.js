import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  POINT_MAX_LINES, addPointLine, cleanPoints, pointErrors, pointLength, pointsFromReview, removePointLine, samePoints, setPointLine,
} from './points.js';

test('서버 points로 편집 줄을 만든다. 없으면 빈 줄 하나', () => {
  assert.deepEqual(pointsFromReview(['a', 'b']), ['a', 'b']);
  assert.deepEqual(pointsFromReview([]), ['']);
  assert.deepEqual(pointsFromReview(null), ['']);
});

test('한 줄 고치기, 여러 줄 붙여넣기는 그 자리에서 나눈다', () => {
  assert.deepEqual(setPointLine(['a', 'b'], 1, 'c'), { lines: ['a', 'c'], focus: 1 });
  const pasted = setPointLine(['a', 'b', 'z'], 1, '하나\n둘\r\n셋');
  assert.deepEqual(pasted.lines, ['a', '하나', '둘', '셋', 'z']);
  assert.equal(pasted.focus, 3);
});

test('붙여넣기로 최대 줄 수를 넘는 줄은 버리고 몇 줄 버렸는지 알린다', () => {
  const lines = Array.from({ length: POINT_MAX_LINES - 1 }, (_, i) => `p${i}`);
  const r = setPointLine(lines, 0, 'x\ny\nz');
  assert.equal(r.lines.length, POINT_MAX_LINES);
  assert.equal(r.dropped, 1);
  assert.deepEqual(r.lines.slice(0, 2), ['x', 'y']);
});

test('줄 추가는 최대 줄 수까지, 지우기는 마지막 한 줄을 비운다', () => {
  assert.deepEqual(addPointLine(['a']), { lines: ['a', ''], focus: 1 });
  const full = Array.from({ length: POINT_MAX_LINES }, () => 'x');
  assert.equal(addPointLine(full).lines, full);
  assert.deepEqual(removePointLine(['a', 'b', 'c'], 1), { lines: ['a', 'c'], focus: 1 });
  assert.deepEqual(removePointLine(['a', 'b', 'c'], 2), { lines: ['a', 'b'], focus: 1 });
  assert.deepEqual(removePointLine(['a'], 0), { lines: [''], focus: 0 });
});

test('보낼 값은 서버처럼: 줄바꿈으로 나누고 앞뒤 공백을 떼고 빈 줄을 뺀다', () => {
  assert.deepEqual(cleanPoints([' a ', '', 'b\nc', '   ']), ['a', 'b', 'c']);
  assert.equal(samePoints(['a', ''], ['a']), true);
  assert.equal(samePoints(['a'], ['b']), false);
});

test('검사: 1~15줄, 줄당 200자(코드 포인트로 센다)', () => {
  assert.deepEqual(pointErrors(['a']), {});
  assert.ok(pointErrors(['', ' ']).points);
  assert.ok(pointErrors(Array.from({ length: 16 }, () => 'x')).points);
  assert.ok(pointErrors(['ok', 'a'.repeat(201)])['points.1']);
  assert.equal(pointLength('😀'.repeat(200)), 200);
  assert.deepEqual(pointErrors(['😀'.repeat(200)]), {});
});
