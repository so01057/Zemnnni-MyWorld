/**
 * @작성자 : zemnnni
 * @파일명 : recorder
 * @작성일 : 2026-12-30
 * @설명 : 마이크 녹음의 규칙. 화면은 useRecorder로 쓰고, 여기는 브라우저 도구를 넘겨받아 node:test로 확인한다.
 *        녹음한 것은 이 화면의 메모리에만 있고, 사람이 보내기 전에는 어디에도 올리지 않는다.
 *
 * 상태: { status, left, file, reason, denied, checking }
 *   status  'idle' | 'asking'(마이크 허락을 기다림) | 'recording' | 'done' | 'blocked'(녹음할 수 없음)
 *   left    남은 시간(초)
 *   file    done일 때 녹음한 파일
 *   reason  blocked일 때 까닭
 *   denied  마이크를 허락받지 못해 막혔는지. 허용하면 다시 녹음할 수 있다
 *   checking  허용됐는지 다시 보는 중인지(check)
 */
/* 서버 한도는 3분이고 조금만 넘어도 거절한다. 멈추는 데 걸리는 시간이 붙어도 넘지 않게 1초 먼저 멈춘다 */
export const RECORD_LIMIT_MS = 179000;
const TYPES = ['audio/webm;codecs=opus', 'audio/mp4', 'audio/ogg;codecs=opus'];

const UNSUPPORTED = '이 브라우저에서는 녹음할 수 없어요. 음성 파일을 골라 주세요.';
const REASONS = {
  NotAllowedError: '마이크를 쓸 수 없게 되어 있어요. 브라우저 설정에서 허용하거나 음성 파일을 골라 주세요.',
  NotFoundError: '마이크를 찾지 못했어요. 음성 파일을 골라 주세요.',
};
const DENIED = 'NotAllowedError';
const STILL_DENIED = '아직 마이크를 쓸 수 없어요. 브라우저 설정에서 허용하거나 음성 파일을 골라 주세요.';
const FAILED = '녹음하지 못했어요. 음성 파일을 골라 주세요.';

const IDLE = { status: 'idle', left: Math.ceil(RECORD_LIMIT_MS / 1000), file: null, reason: '', denied: false, checking: false };
const stopTracks = (stream) => stream?.getTracks().forEach((track) => track.stop());

export const timeText = (seconds) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;

/* env: { mediaDevices, MediaRecorder, now() }. show(상태)로 바뀐 상태를 알린다 */
export function createRecorder(env, show) {
  let run = 0; /* 다시 시작하거나 그만두면 앞 녹음에서 늦게 오는 일을 버린다 */
  let recorder = null;
  let stream = null;
  let timer = null;

  const release = () => {
    clearTimeout(timer);
    stopTracks(stream);
    stream = null;
    recorder = null;
  };
  const block = (reason, denied = false) => {
    release();
    show({ ...IDLE, status: 'blocked', reason, denied });
  };
  const stop = () => { if (recorder && recorder.state !== 'inactive') recorder.stop(); };

  const record = (mine) => {
    const chunks = [];
    const mimeType = TYPES.find((type) => env.MediaRecorder.isTypeSupported?.(type));
    const made = new env.MediaRecorder(stream, mimeType ? { mimeType } : undefined);
    made.ondataavailable = (e) => { if (e.data.size > 0) chunks.push(e.data); };
    made.onstop = () => {
      if (mine !== run) return;
      if (chunks.length === 0) { block(FAILED); return; }
      release();
      const type = (made.mimeType || 'audio/webm').split(';')[0];
      show({ ...IDLE, status: 'done', file: new File(chunks, 'recording', { type }) });
    };
    made.start();
    recorder = made;
    const began = env.now();
    const tick = () => {
      const left = RECORD_LIMIT_MS - (env.now() - began);
      if (left <= 0) { stop(); return; }
      show({ ...IDLE, status: 'recording', left: Math.ceil(left / 1000) });
      timer = setTimeout(tick, Math.min(1000, left));
    };
    tick();
  };

  const start = async () => {
    run += 1;
    const mine = run;
    release();
    if (!env.mediaDevices?.getUserMedia || !env.MediaRecorder) { block(UNSUPPORTED); return; }
    show({ ...IDLE, status: 'asking' });
    try {
      const got = await env.mediaDevices.getUserMedia({ audio: true });
      if (mine !== run) { stopTracks(got); return; }
      stream = got;
      record(mine);
    } catch (e) {
      if (mine === run) block(REASONS[e?.name] ?? FAILED, e?.name === DENIED);
    }
  };

  /* 막힌 뒤 이제 허용됐는지 마이크를 잠깐 켜서 본다. 되면 처음 상태로 돌아가고, 녹음은 사람이 시작한다 */
  const check = async () => {
    run += 1;
    const mine = run;
    show({ ...IDLE, status: 'blocked', reason: REASONS[DENIED], denied: true, checking: true });
    try {
      stopTracks(await env.mediaDevices.getUserMedia({ audio: true }));
      if (mine === run) show(IDLE);
    } catch (e) {
      if (mine === run) block(e?.name === DENIED ? STILL_DENIED : REASONS[e?.name] ?? FAILED, e?.name === DENIED);
    }
  };

  const reset = () => {
    run += 1;
    stop();
    release();
    show(IDLE);
  };
  return { idle: IDLE, start, stop, reset, check };
}

/*
 * 마이크 권한이 바뀌기를 기다린다. 거절이 풀리면 onAllowed를 부른다. 브라우저가 권한을 알려 주지 않거나, 막혔는데도 거절이 아니라고 하면
 * (묻는 창을 그냥 닫음, 운영체제가 막음) 바뀐 것을 알 수 없을 수 있어 onBlind를 부른다. 그만 기다리는 함수를 돌려준다
 */
export function watchMic(permissions, { onAllowed, onBlind }) {
  let status = null;
  let ended = false;
  const changed = () => { if (status.state !== 'denied') onAllowed(); };
  const begin = async () => {
    status = await permissions.query({ name: 'microphone' });
    if (ended) return;
    status.addEventListener('change', changed);
    if (status.state !== 'denied') onBlind();
  };
  begin().catch(() => { if (!ended) onBlind(); });
  return () => {
    ended = true;
    status?.removeEventListener('change', changed);
  };
}
