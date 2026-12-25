/**
 * @작성자 : zemnnni
 * @파일명 : trackPending
 * @작성일 : 2026-12-26
 * @설명 : 서버를 기다리는 동작이 도는 동안 pending을 켠다. 끝나면(실패 포함) 끈다.
 */
export async function trackPending(action, setPending) {
  setPending(true);
  try {
    return await action();
  } finally {
    setPending(false);
  }
}
