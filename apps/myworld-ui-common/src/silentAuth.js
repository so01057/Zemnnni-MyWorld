/* SSO 자동 로그인 - auth-ui로 화면을 이동시키지 않고, 현재 페이지에서 직접 SSO 쿠키 유효성을 확인한다.
   모든 프론트엔드가 같은 루트 도메인(zemnnni.com)의 서브도메인이라 same-site로 취급되어,
   다른 서비스 origin에서도 credentials:'include' fetch로 auth의 HttpOnly 쿠키를 그대로 사용할 수 있다.

   결과는 셋이다. 로그아웃으로 볼 수 있는 것은 "끝남"뿐이다.
   - 토큰: 2xx와 accessToken
   - 끝남: 서버가 분명히 거절함(408과 429를 뺀 4xx)
   - 확인 못 함: 그 밖의 모든 것(408, 429, 5xx, 네트워크 오류, 시간 초과, 깨진 본문, 토큰 없는 2xx) */
import { ApiError } from './api/client.js';

export const SILENT_RESULT = Object.freeze({ TOKEN: 'token', ENDED: 'ended', UNVERIFIED: 'unverified' });

export const LOGIN_UNVERIFIED_CODE = 'LOGIN_UNVERIFIED';
export const LOGIN_UNVERIFIED_MESSAGE = '로그인을 확인하지 못했어요. 잠시 뒤 다시 시도해 주세요.';

export const SILENT_TIMEOUT_MS = 10000;
const RETRY_DELAYS_MS = [1000, 3000, 8000];

/* 답을 잃은 첫 요청을 보낸 때부터 이 시간 안에만 스스로 다시 보낸다.
   auth의 refresh 토큰 유예보다 짧아야 한다(docs/reference/services/auth-gateway.md "refresh 토큰 갱신과 끊긴 토큰") */
export const RETRY_WINDOW_MS = 25000;

const LIMITED_DEFAULT_MS = 10000;
const LIMITED_MAX_MS = 60000;

/* 429의 Retry-After(초)를 기다릴 시간으로 바꾼다. 없거나 읽을 수 없으면 10초, 길어도 60초다 */
export function limitedDelayMs(retryAfter) {
  const text = String(retryAfter ?? '').trim();
  const seconds = text === '' ? NaN : Number(text);
  if (!Number.isFinite(seconds) || seconds < 0) return LIMITED_DEFAULT_MS;
  return Math.min(seconds * 1000, LIMITED_MAX_MS);
}

/* 요청 한 번. 예외를 던지지 않는다. limitedMs는 429일 때만 있다 */
export async function requestSilentLogin(gatewayUrl, fetchImpl = fetch) {
  const unverified = { kind: SILENT_RESULT.UNVERIFIED };
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), SILENT_TIMEOUT_MS);
  try {
    const res = await fetchImpl(`${gatewayUrl}/api/v1/auth/silent`, {
      method: 'POST',
      credentials: 'include',
      signal: controller.signal,
    });
    if (res.status === 429) return { ...unverified, limitedMs: limitedDelayMs(res.headers.get('Retry-After')) };
    if (res.status >= 400 && res.status < 500 && res.status !== 408) return { kind: SILENT_RESULT.ENDED };
    if (!res.ok) return unverified;
    const token = (await res.json())?.data?.accessToken;
    return typeof token === 'string' && token ? { kind: SILENT_RESULT.TOKEN, token } : unverified;
  } catch {
    return unverified;
  } finally {
    clearTimeout(timer);
  }
}

/**
 * silent 로그인을 부르는 함수를 만든다. 토큰(문자열)이나 끝남(null)으로 풀리고,
 * 확인하지 못하면 ApiError(code LOGIN_UNVERIFIED)로 거절된다.
 * 도는 동안 다시 부르면 새 요청을 보내지 않고 같은 결과를 기다린다.
 * 확인하지 못하면 1초, 3초, 8초 뒤 스스로 다시 보내고, 429면 그 대신 Retry-After만큼 기다린다.
 * 여러 앱이 한꺼번에 몰리지 않게 기다리는 시간을 최대 30% 늘려 흩는다.
 * RETRY_WINDOW_MS가 지났으면, 분명한 답을 받을 때까지는 부를 때마다 한 번씩만 보낸다.
 * 429를 받고 Retry-After가 지나기 전에 다시 부르면 요청 없이 바로 확인 못 함이다.
 */
export function createSilentLogin(gatewayUrl, { fetchImpl, random = Math.random } = {}) {
  let running = null;
  /* 서버가 처리했을 수 있는데 답을 모르는 첫 요청을 보낸 시각. 429는 auth까지 가지 않아 넣지 않는다 */
  let lostSince = null;
  /* 429의 Retry-After가 끝나는 시각. 그 전에는 누가 불러도 보내지 않는다 */
  let limitedUntil = 0;

  /* 시계는 PC가 잠든 시간도 센다. 시계가 거꾸로 갔으면 얼마나 지났는지 모르므로 보내지 않는다 */
  const mayRetryAt = (at) => lostSince === null || (at >= lostSince && at - lostSince <= RETRY_WINDOW_MS);
  const spread = (ms) => ms * (1 + random() * 0.3);

  const unverifiedError = () => new ApiError({ status: 503, code: LOGIN_UNVERIFIED_CODE, detail: LOGIN_UNVERIFIED_MESSAGE });

  const run = async () => {
    const wait = limitedUntil - Date.now();
    /* 남은 시간이 상한보다 길면 시계가 거꾸로 간 것이라 막지 않는다 */
    if (wait > 0 && wait <= LIMITED_MAX_MS) throw unverifiedError();
    for (let retries = 0; ; retries += 1) {
      const sentAt = Date.now();
      const result = await requestSilentLogin(gatewayUrl, fetchImpl);
      if (result.kind !== SILENT_RESULT.UNVERIFIED) {
        lostSince = null;
        return result.token ?? null;
      }
      const limited = result.limitedMs !== undefined;
      if (limited) limitedUntil = Date.now() + result.limitedMs;
      else lostSince ??= sentAt;

      if (retries < RETRY_DELAYS_MS.length) {
        const delay = limited ? Math.min(spread(result.limitedMs), LIMITED_MAX_MS) : spread(RETRY_DELAYS_MS[retries]);
        if (mayRetryAt(Date.now() + delay)) {
          await new Promise((resolve) => { setTimeout(resolve, delay); });
          /* 잠든 PC는 타이머가 늦게 울린다. 보내기 직전에 다시 본다 */
          if (mayRetryAt(Date.now())) continue;
        }
      }
      throw unverifiedError();
    }
  };

  return function silentLogin() {
    running ??= run().finally(() => { running = null; });
    return running;
  };
}
