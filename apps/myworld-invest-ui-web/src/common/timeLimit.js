/**
 * @작성자 : zemnnni
 * @파일명 : timeLimit
 * @작성일 : 2026-12-29
 * @설명 : 답이 없는 요청을 정한 시간 뒤에 끊는다. 끊지 않으면 "불러오는 중"이 끝나지 않는다.
 */

export const READ_LIMIT_MS = 15000;
export const NO_ANSWER_TEXT = '답이 늦어지고 있어요. 잠시 뒤 다시 시도해 주세요.';

/* run에 넘기는 신호는 signal이 끊기거나 READ_LIMIT_MS가 지나면 끊긴다. 시간이 지나 끊겼으면 NO_ANSWER_TEXT의 오류를 던진다 */
export async function withTimeLimit(run, signal) {
  const limited = new AbortController();
  const stop = () => limited.abort(signal.reason);
  signal.addEventListener('abort', stop, { once: true });
  const timer = setTimeout(() => limited.abort(new Error(NO_ANSWER_TEXT)), READ_LIMIT_MS);
  try {
    return await run(limited.signal);
  } finally {
    clearTimeout(timer);
    signal.removeEventListener('abort', stop);
  }
}
