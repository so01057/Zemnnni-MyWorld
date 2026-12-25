import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createThrottle } from './throttle.js';

function fakeClock() {
  let time = 0;
  let seq = 0;
  const timers = new Map();
  return {
    now: () => time,
    setTimer: (fn, ms) => { seq += 1; timers.set(seq, { fn, at: time + ms }); return seq; },
    clearTimer: (id) => { timers.delete(id); },
    pending: () => timers.size,
    advance(ms) {
      const until = time + ms;
      for (;;) {
        const due = [...timers].filter(([, t]) => t.at <= until).sort((a, b) => a[1].at - b[1].at)[0];
        if (!due) break;
        timers.delete(due[0]);
        time = due[1].at;
        due[1].fn();
      }
      time = until;
    },
  };
}

test('createThrottle: 첫 부름은 바로, 그 뒤 연달아 온 부름은 시간이 찼을 때 한 번으로', () => {
  const clock = fakeClock();
  let runs = 0;
  const throttle = createThrottle(() => { runs += 1; }, 1000, clock);
  throttle.call();
  assert.equal(runs, 1);
  for (let i = 0; i < 20; i += 1) {
    clock.advance(40);
    throttle.call();
  }
  assert.equal(runs, 1);
  clock.advance(200);
  assert.equal(runs, 2);
  assert.equal(clock.pending(), 0);
});

test('createThrottle: 쉬지 않고 불러도 1초에 한 번을 넘지 않고, 마지막 부름을 잃지 않는다', () => {
  const clock = fakeClock();
  const at = [];
  const throttle = createThrottle(() => { at.push(clock.now()); }, 1000, clock);
  for (let i = 0; i < 30; i += 1) {
    throttle.call();
    clock.advance(100);
  }
  /* 마지막 부름(2900)은 3000에 한 번으로 묶여 나간다 */
  assert.deepEqual(at, [0, 1000, 2000, 3000]);
});

test('createThrottle: 시간이 지난 뒤의 부름은 다시 바로 실행한다', () => {
  const clock = fakeClock();
  let runs = 0;
  const throttle = createThrottle(() => { runs += 1; }, 1000, clock);
  throttle.call();
  clock.advance(1000);
  throttle.call();
  assert.equal(runs, 2);
  assert.equal(clock.pending(), 0);
});

test('createThrottle: 한 일이 없는 실행(false)은 세지 않아 다음 부름이 바로 실행된다', () => {
  const clock = fakeClock();
  const results = [false, true, true];
  let runs = 0;
  const throttle = createThrottle(() => { runs += 1; return results[runs - 1]; }, 1000, clock);
  throttle.call();
  clock.advance(10);
  throttle.call();
  assert.equal(runs, 2);
  clock.advance(10);
  throttle.call();
  assert.equal(runs, 2);
  clock.advance(990);
  assert.equal(runs, 3);
});

test('createThrottle: cancel은 기다리는 실행을 버린다', () => {
  const clock = fakeClock();
  let runs = 0;
  const throttle = createThrottle(() => { runs += 1; }, 1000, clock);
  throttle.call();
  throttle.call();
  assert.equal(clock.pending(), 1);
  throttle.cancel();
  assert.equal(clock.pending(), 0);
  clock.advance(5000);
  assert.equal(runs, 1);
});
