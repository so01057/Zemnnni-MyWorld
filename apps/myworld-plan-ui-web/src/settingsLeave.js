/**
 * @작성자 : zemnnni
 * @파일명 : settingsLeave
 * @작성일 : 2026-12-28
 * @설명 : 화면을 떠날 때(새로 고침, 탭 닫기, 다른 앱으로 이동) 아직 저장되지 않은 설정을 보내는 길.
 *        떠난 뒤에도 끝까지 가도록 keepalive로 보낸다. 공용 API 클라이언트는 keepalive를 넘기지 않아 여기서 직접 보내고, 토큰은 똑같이 Authorization 헤더에 싣는다.
 */
export async function putOnLeave({ url, token, body, signal }) {
  const res = await fetch(url, {
    method: 'PUT', headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' }, body, signal, keepalive: true,
  });
  if (!res.ok) throw Object.assign(new Error(`설정 저장 실패 (${res.status})`), { status: res.status });
}

/* 떠날 때 남은 바꿈을 보내고, 뒤로 가기로 화면이 그대로 돌아오면(persisted) 저장된 값을 다시 읽어 맞춘다. 돌려준 함수를 부르면 그만둔다 */
export function watchLeave(store, send, win = window) {
  const leave = () => store.leave(send);
  const back = (e) => { if (e.persisted) store.load(); };
  win.addEventListener('pagehide', leave);
  win.addEventListener('pageshow', back);
  return () => {
    win.removeEventListener('pagehide', leave);
    win.removeEventListener('pageshow', back);
  };
}
