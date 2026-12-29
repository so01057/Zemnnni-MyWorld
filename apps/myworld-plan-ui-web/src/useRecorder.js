/**
 * @작성자 : zemnnni
 * @파일명 : useRecorder
 * @작성일 : 2026-12-30
 * @설명 : 녹음 하나를 다루는 훅. 규칙은 recorder.js에 있다. 창이 사라지면 녹음을 버리고 마이크를 놓는다.
 *
 * 결과: 녹음의 상태(status, left, file, reason, checking)와 start(), stop(), reset(), check().
 *       canCheck는 마이크를 거절당했는데 권한이 바뀐 것을 브라우저가 알려 주지 않아 사람이 다시 확인해야 하는지다
 */
import { useEffect, useState } from 'react';
import { createRecorder, watchMic } from './recorder.js';

const browser = () => ({ mediaDevices: globalThis.navigator?.mediaDevices, MediaRecorder: globalThis.MediaRecorder, now: () => performance.now() });

export function useRecorder() {
  const [recorder] = useState(() => {
    const listener = { show: () => {} };
    return { listener, ...createRecorder(browser(), (next) => listener.show(next)) };
  });
  const [state, setState] = useState(recorder.idle);
  useEffect(() => {
    recorder.listener.show = setState;
    return () => {
      recorder.listener.show = () => {};
      recorder.reset();
    };
  }, [recorder]);
  const { denied } = state;
  const [canCheck, setCanCheck] = useState(false);
  useEffect(() => {
    if (!denied) return undefined;
    const end = watchMic(globalThis.navigator?.permissions, { onAllowed: recorder.reset, onBlind: () => setCanCheck(true) });
    return () => { end(); setCanCheck(false); };
  }, [denied, recorder]);
  return { ...state, canCheck, check: recorder.check, start: recorder.start, stop: recorder.stop, reset: recorder.reset };
}
