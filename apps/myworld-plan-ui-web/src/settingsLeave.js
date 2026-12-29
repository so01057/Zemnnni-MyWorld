/**
 * @작성자 : zemnnni
 * @파일명 : settingsLeave
 * @작성일 : 2026-12-28
 * @설명 : 설정 요청을 끊는 시간과, 화면을 떠날 때(새로 고침, 탭 닫기, 다른 앱으로 이동) 남은 저장을 보내는 일.
 */
/* 답이 없는 요청을 끊는 시간. 같은 칸의 다음 저장과 Pink 기록 창이 끝없이 기다리지 않게 한다 */
export const REQUEST_LIMIT_MS = 20000;
/* 저장한 뒤의 다시 읽기를 기다리는 시간. 그동안 Pink 기록 창이 닫히지 않으므로 더 짧다 */
export const REREAD_LIMIT_MS = 5000;
const SLOW_MESSAGE = '연결이 느려 끝내지 못했어요. 잠시 뒤 다시 시도해 주세요.';

/* call(signal)을 limitMs 안에 끝낸다. 끊은 요청은 브라우저가 어떤 오류를 주든 끊은 까닭으로 실패한다 */
export async function limited(call, limitMs = REQUEST_LIMIT_MS) {
  const controller = new AbortController();
  const limit = setTimeout(() => controller.abort(new Error(SLOW_MESSAGE)), limitMs);
  try {
    return await call(controller.signal);
  } catch (error) {
    controller.signal.throwIfAborted();
    throw error;
  } finally {
    clearTimeout(limit);
  }
}

/* 다시 읽기들이 limitMs 안에 모두 끝났으면 true. 넘거나 하나라도 실패하면 바로 false다. 넘은 읽기는 끊지 않아 늦게라도 화면에 온다 */
export async function finishedWithin(reads, limitMs = REREAD_LIMIT_MS) {
  let limit;
  const late = new Promise((resolve) => { limit = setTimeout(resolve, limitMs, false); });
  try {
    return await Promise.race([Promise.all(reads).then(() => true, () => false), late]);
  } finally {
    clearTimeout(limit);
  }
}

/* 떠날 때 아직 확인되지 않은 바꿈을 보내고, 뒤로 가기로 화면이 그대로 돌아오면(persisted) 저장된 값을 다시 읽어 맞춘다. 돌려준 함수를 부르면 그만둔다 */
export function watchLeave(store, win = window) {
  const back = (e) => { if (e.persisted) store.load(); };
  win.addEventListener('pagehide', store.leave);
  win.addEventListener('pageshow', back);
  return () => {
    win.removeEventListener('pagehide', store.leave);
    win.removeEventListener('pageshow', back);
  };
}
