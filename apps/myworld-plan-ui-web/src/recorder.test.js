import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRecorder, RECORD_LIMIT_MS, timeText, watchMic } from './recorder.js';

/* 지어낸 마이크와 녹음기. clock은 지금 시각, tracks는 켠 마이크, made는 만든 녹음기다 */
function fakeMic({ refuse, ask } = {}) {
  const env = { clock: 0, tracks: [], made: [], now: () => env.clock };
  env.mediaDevices = {
    async getUserMedia() {
      if (refuse) throw Object.assign(new Error('지어낸 거절'), { name: refuse });
      await ask;
      const track = { live: true, stop() { this.live = false; } };
      env.tracks.push(track);
      return { getTracks: () => [track] };
    },
  };
  env.MediaRecorder = class {
    static isTypeSupported(type) { return type === 'audio/mp4'; }

    constructor(stream, options) {
      this.mimeType = options.mimeType;
      this.state = 'inactive';
      env.made.push(this);
    }

    start() { this.state = 'recording'; }

    stop() {
      this.state = 'inactive';
      this.ondataavailable({ data: new Blob(['지어낸 소리']) });
      this.onstop();
    }
  };
  return env;
}
function open(env) {
  const shown = [];
  const recorder = createRecorder(env, (state) => shown.push(state));
  return { recorder, last: () => shown.at(-1) };
}
function pass(t, env, seconds) {
  for (let i = 0; i < seconds; i += 1) {
    env.clock += 1000;
    t.mock.timers.tick(1000);
  }
}

test('멈추면 파일이 되고 마이크를 놓는다', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const env = fakeMic();
  const { recorder, last } = open(env);
  await recorder.start();
  assert.deepEqual([last().status, last().left], ['recording', 179]);
  pass(t, env, 5);
  assert.equal(last().left, 174);
  recorder.stop();
  assert.equal(last().status, 'done');
  assert.equal(last().file.type, 'audio/mp4');
  assert.equal(env.tracks[0].live, false);
});

test('3분을 넘기 전에 스스로 멈추고 녹음한 것은 남는다', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  assert.ok(RECORD_LIMIT_MS < 180000);
  const env = fakeMic();
  const { recorder, last } = open(env);
  await recorder.start();
  pass(t, env, 178);
  assert.deepEqual([last().status, last().left], ['recording', 1]);
  pass(t, env, 1);
  assert.equal(last().status, 'done');
  assert.ok(last().file.size > 0);
  assert.equal(env.tracks[0].live, false);
});

test('마이크를 거절했거나 없거나 녹음을 못 하는 브라우저면 까닭을 보인다', async () => {
  for (const [env, reason] of [
    [fakeMic({ refuse: 'NotAllowedError' }), /브라우저 설정에서 허용하거나 음성 파일을 골라/],
    [fakeMic({ refuse: 'NotFoundError' }), /마이크를 찾지 못했어요/],
    [{ ...fakeMic(), MediaRecorder: undefined }, /이 브라우저에서는 녹음할 수 없어요/],
    [{ ...fakeMic(), mediaDevices: undefined }, /이 브라우저에서는 녹음할 수 없어요/],
  ]) {
    const { recorder, last } = open(env);
    await recorder.start();
    assert.equal(last().status, 'blocked');
    assert.match(last().reason, reason);
  }
});

test('허락을 기다리는 사이 그만두면 뒤늦게 켜진 마이크도 놓고 녹음하지 않는다', async () => {
  let allow;
  const env = fakeMic({ ask: new Promise((resolve) => { allow = resolve; }) });
  const { recorder, last } = open(env);
  const started = recorder.start();
  recorder.reset();
  allow();
  await started;
  assert.equal(last().status, 'idle');
  assert.equal(env.made.length, 0);
  assert.equal(env.tracks[0].live, false);
});

test('녹음 중에 버리면 파일을 남기지 않는다', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const env = fakeMic();
  const { recorder, last } = open(env);
  await recorder.start();
  recorder.reset();
  assert.deepEqual([last().status, last().file], ['idle', null]);
  assert.equal(env.tracks[0].live, false);
});

test('다시 확인하는 사이 창을 떠나면 뒤늦게 켜진 마이크를 놓고 상태를 바꾸지 않는다', async () => {
  let allow;
  const env = fakeMic({ ask: new Promise((resolve) => { allow = resolve; }) });
  const { recorder, last } = open(env);
  const checked = recorder.check();
  assert.deepEqual([last().status, last().checking], ['blocked', true]);
  recorder.reset();
  const before = last();
  allow();
  await checked;
  assert.equal(last(), before);
  assert.equal(env.tracks[0].live, false);
});

test('권한 기다리기: 거절이 풀릴 때만 알리고, 알 수 없으면 사람에게 맡기고, 그만두면 듣지 않는다', async () => {
  const watch = async (permissions) => {
    const heard = [];
    const end = watchMic(permissions, { onAllowed: () => heard.push('허용'), onBlind: () => heard.push('모름') });
    await new Promise((resolve) => { setImmediate(resolve); });
    return { heard, end };
  };
  const status = Object.assign(new EventTarget(), { state: 'denied' });
  const turn = (state) => { status.state = state; status.dispatchEvent(new Event('change')); };
  const { heard, end } = await watch({ query: async () => status });
  turn('denied');
  assert.deepEqual(heard, []);
  turn('granted');
  assert.deepEqual(heard, ['허용']);
  end();
  turn('prompt');
  assert.deepEqual(heard, ['허용']);
  /* 막혔는데 거절이 아니라고 한다: 묻는 창을 그냥 닫았거나 운영체제가 막았다 */
  assert.deepEqual((await watch({ query: async () => status })).heard, ['모름']);
  assert.deepEqual((await watch(undefined)).heard, ['모름']);
  assert.deepEqual((await watch({ query: async () => { throw new TypeError('지어낸 모르는 이름'); } })).heard, ['모름']);
});

test('남은 시간의 글', () => {
  assert.deepEqual([179, 60, 9].map(timeText), ['2:59', '1:00', '0:09']);
});
