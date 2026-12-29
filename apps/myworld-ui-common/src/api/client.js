/**
 * @작성자 : zemnnni
 * @파일명 : client
 * @작성일 : 2026-10-28
 * @설명 : 4개 앱 공용 서버 호출 클라이언트. Bearer 헤더를 붙이고, 성공이면 ApiResponse의 data만 돌려주고,
 *        실패면 ProblemDetail(problem+json)의 code·detail·traceId·필드별 오류(fields)와 Retry-After(초, retryAfter)를 담은 ApiError를 던진다.
 *        401이면 refreshAccessToken(SSO silent 재발급)으로 토큰을 다시 받아 한 번만 재시도하고,
 *        그래도 안 되면 onAuthFailed를 부른다(토큰 정리·로그인 화면 이동은 앱 쪽 세션이 맡는다).
 *        재발급이 오류를 던지면 로그인이 끝났는지 모르는 것이라 onAuthFailed 없이 그 오류를 그대로 던진다.
 *        재시도는 요청을 보낸 토큰과 새 토큰의 사용자가 같을 때만 한다. 다르면 받은 401을 그대로 던진다.
 *        keepalive를 넘기면 화면을 떠나도 요청이 끝까지 간다. 토큰을 다시 받은 뒤의 재시도에도 똑같이 붙는다.
 *        signal(AbortSignal)을 넘기면 끊긴 때 그 까닭(AbortError 등)을 그대로 던지고 onAuthFailed를 부르지 않는다. 토큰 재발급은 끊지 않는다.
 */
import { getUserId, isDifferentUser } from '../auth/jwt.js';

/**
 * @설명 : ProblemDetail의 필드별 오류를 { 필드: 메시지 }로 맞춘다. 서버는 errors(또는 fields)로 내려준다.
 *         Go 서비스는 { field: message } 맵, Spring은 [{ field, message }] 배열이다. 없거나 깨졌으면 빈 객체.
 */
export function toFieldErrors(raw) {
  const fields = {};
  if (Array.isArray(raw)) {
    raw.forEach((item) => {
      if (item && typeof item.field === 'string' && item.field && !(item.field in fields)) {
        fields[item.field] = typeof item.message === 'string' ? item.message : '';
      }
    });
  } else if (raw && typeof raw === 'object') {
    Object.entries(raw).forEach(([key, value]) => {
      if (typeof value === 'string') fields[key] = value;
    });
  }
  return fields;
}

export class ApiError extends Error {
  constructor({ status, code, detail, traceId, fields, retryAfter }) {
    super(detail || `요청이 실패했습니다. (${status})`);
    this.name = 'ApiError';
    this.status = status;
    this.code = code || null;
    this.detail = detail || null;
    this.traceId = traceId || null;
    this.fields = toFieldErrors(fields);
    this.retryAfter = retryAfter ?? null;
  }
}

/* 사용자에게 보여줄 문구 — ApiError면 서버 detail, 네트워크 오류면 고정 문구 */
export function errorMessage(err, fallback = '요청 처리 중 오류가 발생했습니다.') {
  if (err instanceof ApiError) return err.detail || fallback;
  if (err instanceof TypeError) return '서버에 연결할 수 없습니다.';
  return err?.message || fallback;
}

/* Retry-After 헤더의 초. 없거나 숫자가 아니면 null */
function retryAfterSeconds(res) {
  const text = (res.headers.get('Retry-After') ?? '').trim();
  return /^\d+$/.test(text) ? Number(text) : null;
}

async function toApiError(res, signal) {
  const retryAfter = retryAfterSeconds(res);
  const contentType = res.headers.get('Content-Type') || '';
  if (contentType.includes('json')) {
    try {
      const body = await res.json();
      return new ApiError({
        status: res.status, code: body.code, detail: body.detail, traceId: body.traceId, fields: body.fields ?? body.errors, retryAfter,
      });
    } catch {
      signal?.throwIfAborted();
      /* 본문이 깨졌으면 상태 코드만으로 만든다 */
    }
  }
  return new ApiError({ status: res.status, retryAfter });
}

async function toData(res) {
  if (res.status === 204) return null;
  const contentType = res.headers.get('Content-Type') || '';
  if (!contentType.includes('json')) return null;
  const body = await res.json();
  return body && typeof body === 'object' && 'data' in body ? body.data : body;
}

/* 여러 요청이 함께 쓰는 promise를 기다린다. signal이 끊기면 promise는 그대로 두고 기다리기만 끝낸다 */
function waitUnlessAborted(promise, signal) {
  if (!signal) return promise;
  return new Promise((resolve, reject) => {
    const onAbort = () => reject(signal.reason);
    if (signal.aborted) onAbort();
    signal.addEventListener('abort', onAbort, { once: true });
    promise.then(resolve, reject).finally(() => signal.removeEventListener('abort', onAbort));
  });
}

function buildUrl(baseUrl, path, query) {
  const url = /^https?:\/\//.test(path) ? path : `${baseUrl}${path}`;
  if (!query) return url;
  const params = new URLSearchParams();
  Object.entries(query).forEach(([key, value]) => {
    if (value !== undefined && value !== null) params.append(key, String(value));
  });
  const qs = params.toString();
  return qs ? `${url}${url.includes('?') ? '&' : '?'}${qs}` : url;
}

/**
 * getAccessToken      — 지금 토큰을 돌려주는 함수(React state를 ref로 들고 있다가 넘긴다)
 * refreshAccessToken  — 새 토큰(문자열) 또는 null(로그인이 끝남)을 돌려주는 비동기 함수. 확인하지 못했으면 오류를 던진다.
 *                       없으면 401 재시도를 하지 않는다
 * onAuthFailed        — 재발급까지 실패했을 때 호출
 *
 * body는 객체(JSON으로 직렬화), 이미 직렬화한 JSON 문자열, FormData 중 하나. signal은 요청을 끊을 AbortSignal(선택),
 * keepalive는 fetch에 그대로 넘길 값(선택)
 */
export function createApiClient({ baseUrl = '', getAccessToken, refreshAccessToken, onAuthFailed } = {}) {
  let refreshing = null;

  /* 동시에 여러 요청이 401을 받아도 재발급은 한 번만 */
  const refreshOnce = () => {
    if (!refreshing) {
      refreshing = Promise.resolve(refreshAccessToken())
        .finally(() => { refreshing = null; });
    }
    return refreshing;
  };

  const send = (url, { method, body, headers, credentials, signal, keepalive }, token) => {
    const finalHeaders = { ...headers };
    if (token) finalHeaders.Authorization = `Bearer ${token}`;
    let finalBody = body;
    if (typeof body === 'string') {
      finalHeaders['Content-Type'] = 'application/json';
    } else if (body !== undefined && !(body instanceof FormData)) {
      finalHeaders['Content-Type'] = 'application/json';
      finalBody = JSON.stringify(body);
    }
    return fetch(url, { method, headers: finalHeaders, body: finalBody, credentials, ...(signal && { signal }), ...(keepalive !== undefined && { keepalive }) });
  };

  const request = async (path, { method = 'GET', body, query, headers, credentials, signal, keepalive } = {}) => {
    const url = buildUrl(baseUrl, path, query);
    const options = { method, body, headers, credentials, signal, keepalive };
    const authFailed = () => { signal?.throwIfAborted(); onAuthFailed?.(); };
    const token = getAccessToken?.();
    let res = await send(url, options, token);

    if (res.status === 401 && refreshAccessToken) {
      const newToken = await waitUnlessAborted(refreshOnce(), signal);
      signal?.throwIfAborted();
      if (isDifferentUser(token, newToken)) throw await toApiError(res, signal);
      if (newToken) {
        res = await send(url, options, newToken);
      }
      if (res.status === 401) {
        authFailed();
      }
    } else if (res.status === 401) {
      authFailed();
    }

    if (!res.ok) throw await toApiError(res, signal);
    return toData(res);
  };

  return {
    request,
    /* 지금 토큰의 사용자. 모르면 빈 문자열 */
    userId: () => getUserId(getAccessToken?.()),
    get: (path, options) => request(path, { ...options, method: 'GET' }),
    post: (path, body, options) => request(path, { ...options, method: 'POST', body }),
    put: (path, body, options) => request(path, { ...options, method: 'PUT', body }),
    patch: (path, body, options) => request(path, { ...options, method: 'PATCH', body }),
    delete: (path, options) => request(path, { ...options, method: 'DELETE' }),
  };
}
