/**
 * @작성자 : zemnnni
 * @파일명 : settingsLeave
 * @작성일 : 2026-12-28
 * @설명 : 화면을 떠나도(새로 고침, 탭 닫기, 다른 앱으로 이동) 끝까지 가는 설정 저장. 처음 보낼 때와 떠날 때 모두 keepalive로 보낸다.
 *        공용 API 클라이언트는 keepalive를 넘기지 않아 여기서 직접 보내고, 토큰은 똑같이 Authorization 헤더에 싣는다.
 */
/* 답이 없는 요청을 끊는 시간. 같은 칸의 다음 저장과 Pink 기록 창이 끝없이 기다리지 않게 한다 */
export const REQUEST_LIMIT_MS = 20000;
const SLOW_MESSAGE = '연결이 느려 끝내지 못했어요. 잠시 뒤 다시 시도해 주세요.';

/* call(signal)을 시간 안에 끝낸다. 끊은 요청은 브라우저가 어떤 오류를 주든 끊은 까닭으로 실패한다 */
export async function limited(call) {
  const controller = new AbortController();
  const limit = setTimeout(() => controller.abort(new Error(SLOW_MESSAGE)), REQUEST_LIMIT_MS);
  try {
    return await call(controller.signal);
  } catch (error) {
    controller.signal.throwIfAborted();
    throw error;
  } finally {
    clearTimeout(limit);
  }
}

export async function patchSettings({ url, token, body, signal }) {
  const res = await fetch(url, {
    method: 'PATCH', headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' }, body, signal, keepalive: true,
  });
  if (res.ok) return (await res.json()).data;
  const problem = await res.json().catch(() => null);
  throw Object.assign(new Error(problem?.detail || `설정을 저장하지 못했습니다. (${res.status})`), { status: res.status });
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
