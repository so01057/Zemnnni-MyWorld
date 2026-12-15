import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createSelectedAnnouncer, REANNOUNCE_DELAY_MS } from './selectedAnnouncer.js';

function fakeTimers() {
  const tasks = new Map();
  let nextId = 1;
  return {
    schedule(fn, delay) {
      const id = nextId++;
      tasks.set(id, { fn, delay });
      return id;
    },
    cancel(id) {
      tasks.delete(id);
    },
    runAll() {
      const due = [...tasks.values()];
      tasks.clear();
      due.forEach(({ fn }) => fn());
    },
    get pending() {
      return [...tasks.values()];
    },
  };
}

function setup() {
  const timers = fakeTimers();
  const rendered = [];
  const announcer = createSelectedAnnouncer((text) => rendered.push(text), timers);
  return { timers, rendered, announcer };
}

const PICK_A = '선택한 날짜: 2026년 11월 15일 15:00';
const PICK_B = '선택한 날짜: 2026년 11월 16일 09:30';

test('처음에는 아무것도 그리지 않는다', () => {
  const { rendered, timers } = setup();
  assert.deepEqual(rendered, []);
  assert.equal(timers.pending.length, 0);
});

test('다른 날짜를 고르면 바로 채운다', () => {
  const { rendered, announcer, timers } = setup();
  announcer.announce(PICK_A);
  announcer.announce(PICK_B);
  assert.deepEqual(rendered, [PICK_A, PICK_B]);
  assert.equal(timers.pending.length, 0);
});

test('같은 날짜를 다시 고르면 비웠다가 다시 채운다', () => {
  const { rendered, announcer, timers } = setup();
  announcer.announce(PICK_A);
  announcer.announce(PICK_A);
  assert.deepEqual(rendered, [PICK_A, '']);
  assert.equal(timers.pending.length, 1);
  assert.equal(timers.pending[0].delay, REANNOUNCE_DELAY_MS);
  timers.runAll();
  assert.deepEqual(rendered, [PICK_A, '', PICK_A]);
});

test('다시 채우기 전에 다른 날짜를 고르면 기다리던 채움은 버린다', () => {
  const { rendered, announcer, timers } = setup();
  announcer.announce(PICK_A);
  announcer.announce(PICK_A);
  announcer.announce(PICK_B);
  timers.runAll();
  assert.deepEqual(rendered, [PICK_A, '', PICK_B]);
});

test('조각 입력으로 고치면 알림을 비운다', () => {
  const { rendered, announcer } = setup();
  announcer.announce(PICK_A);
  announcer.clear();
  assert.deepEqual(rendered, [PICK_A, '']);
});

test('이미 비어 있으면 조각 입력에도 다시 그리지 않는다', () => {
  const { rendered, announcer } = setup();
  announcer.clear();
  announcer.announce(PICK_A);
  announcer.clear();
  announcer.clear();
  assert.deepEqual(rendered, [PICK_A, '']);
});

test('조각 입력은 기다리던 다시 채움도 취소한다', () => {
  const { rendered, announcer, timers } = setup();
  announcer.announce(PICK_A);
  announcer.announce(PICK_A);
  announcer.clear();
  timers.runAll();
  assert.deepEqual(rendered, [PICK_A, '']);
});

test('조각 입력 뒤 같은 날짜를 달력에서 고르면 바로 채운다', () => {
  const { rendered, announcer, timers } = setup();
  announcer.announce(PICK_A);
  announcer.clear();
  announcer.announce(PICK_A);
  assert.deepEqual(rendered, [PICK_A, '', PICK_A]);
  assert.equal(timers.pending.length, 0);
});

test('dispose는 기다리던 채움을 취소한다', () => {
  const { rendered, announcer, timers } = setup();
  announcer.announce(PICK_A);
  announcer.announce(PICK_A);
  announcer.dispose();
  timers.runAll();
  assert.deepEqual(rendered, [PICK_A, '']);
});
