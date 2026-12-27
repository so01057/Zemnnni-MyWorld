/**
 * @작성자 : zemnnni
 * @파일명 : keyCheck
 * @작성일 : 2026-12-28
 * @설명 : 저장한 토스 키를 계좌 목록 조회로 확인한다. 15초에 끊고, 부른 쪽이 그만두면(창 닫기, 다른 키로 옮기기) 요청도 끊는다.
 */

export const KEY_CHECK_TIMEOUT_MS = 15_000;
/* 토스가 키 자체를 받지 않았다는 서버 코드(422). 나머지 실패는 키 탓인지 알 수 없다 */
export const KEY_REJECTED_CODE = 'INV025';

/*
 * fetchAccounts(signal)를 부르고 결과를 나눈다.
 *   { ok: true, list }                          — 토스가 받는 키다
 *   { ok: false, list: [], rejected, timedOut, error } — 확인하지 못했다. rejected면 토스가 키를 거절했다
 *   { stale: true }                             — 부른 쪽이 그만뒀다. 늦게 온 결과이니 화면을 바꾸지 않는다
 */
export async function checkKey(fetchAccounts, { signal, timeoutMs = KEY_CHECK_TIMEOUT_MS } = {}) {
  const controller = new AbortController();
  const stop = () => controller.abort();
  if (signal?.aborted) return { stale: true };
  signal?.addEventListener('abort', stop, { once: true });
  const timer = setTimeout(stop, timeoutMs);
  /* 요청이 끊는 신호를 못 들어도 기다리기는 끝낸다 */
  const stopped = new Promise((_, reject) => {
    controller.signal.addEventListener('abort', () => reject(controller.signal.reason), { once: true });
  });
  try {
    const list = (await Promise.race([fetchAccounts(controller.signal), stopped])) ?? [];
    return signal?.aborted ? { stale: true } : { ok: true, list };
  } catch (error) {
    if (signal?.aborted) return { stale: true };
    return { ok: false, list: [], rejected: error?.code === KEY_REJECTED_CODE, timedOut: controller.signal.aborted, error };
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener('abort', stop);
  }
}
