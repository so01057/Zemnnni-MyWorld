/**
 * @파일명 : keepLogin
 * @설명 : 쓰던 중 로그인이 끊긴 동안(T-40ee) 화면의 요청을 붙잡는 규칙. 이 화면을 연 사람(owner)을 기억하고, 요청을 보낼 때마다 지금 토큰의 사용자와 견준다.
 *        같은 사람이면 그대로 보낸다. 토큰이 비었으면 읽기와 사진 올리기는 다시 로그인할 때까지 기다리고, 저장 같은 쓰기는 보내지 않고 401로 끝낸다
 *        (다시 로그인해도 저절로 보내지 않는다). 다른 사람이면 아무것도 보내지 않는다. 그 요청은 끝나지 않고 화면과 함께 사라진다.
 *        토큰은 React가 다시 그리기 전에 바뀌므로 화면의 상태가 아니라 보내는 순간의 api.userId()를 본다.
 */
export const LOGIN = Object.freeze({ SAME: 'same', ENDED: 'ended', OTHER: 'other' });

export const LOGIN_ENDED_TEXT = '로그인이 끝나 보내지 않았어요. 다시 로그인한 뒤 눌러 주세요.';

const endedError = () => Object.assign(new Error(LOGIN_ENDED_TEXT), { name: 'ApiError', status: 401, code: null, detail: LOGIN_ENDED_TEXT, fields: {} });

/* source는 useAuthSession의 api. 돌려주는 api는 같은 모양이고 위 규칙을 지킨다 */
export function createLoginKeeper(source) {
  let owner = '';
  const waiting = new Set();

  const standing = () => {
    const now = source.userId();
    owner ||= now;
    if (now === owner) return LOGIN.SAME;
    return now ? LOGIN.OTHER : LOGIN.ENDED;
  };

  const untilBack = (signal) => new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(signal.reason);
      return;
    }
    const go = () => {
      signal?.removeEventListener('abort', stop);
      resolve();
    };
    function stop() {
      waiting.delete(go);
      reject(signal.reason);
    }
    signal?.addEventListener('abort', stop, { once: true });
    waiting.add(go);
  });

  /* 로그인이 끊겨 보내지 못했거나 401을 받았으면 돌아올 때까지 기다렸다가 다시 보낸다. 401은 서버가 하지 않은 요청이라 두 번 하게 되지 않는다 */
  const sendWhenBack = async (call, signal) => {
    for (;;) {
      const now = standing();
      if (now === LOGIN.OTHER) return new Promise(() => {});
      if (now === LOGIN.ENDED) {
        await untilBack(signal);
        continue;
      }
      try {
        return await call();
      } catch (e) {
        if (e?.status !== 401 || standing() === LOGIN.SAME) throw e;
      }
    }
  };

  const sendNow = async (call) => {
    const now = standing();
    if (now === LOGIN.OTHER) return new Promise(() => {});
    if (now === LOGIN.ENDED) throw endedError();
    return call();
  };

  const request = (path, options = {}) => {
    const call = () => source.request(path, options);
    return (options.method ?? 'GET') === 'GET' ? sendWhenBack(call, options.signal) : sendNow(call);
  };

  return {
    standing,
    sendWhenBack,
    /* 같은 사람이 다시 로그인했다. 기다리던 것을 보낸다 */
    back() {
      const ready = [...waiting];
      waiting.clear();
      ready.forEach((go) => go());
    },
    api: {
      request,
      userId: source.userId,
      get: (path, options) => request(path, { ...options, method: 'GET' }),
      post: (path, body, options) => request(path, { ...options, method: 'POST', body }),
      put: (path, body, options) => request(path, { ...options, method: 'PUT', body }),
      patch: (path, body, options) => request(path, { ...options, method: 'PATCH', body }),
      delete: (path, options) => request(path, { ...options, method: 'DELETE' }),
    },
  };
}
