/**
 * @작성자 : zemnnni
 * @파일명 : imageStore
 * @작성일 : 2026-12-26
 * @설명 : 기프티콘 그림을 이 화면이 떠 있는 동안만 메모리에 들고 있는 곳. 서버가 no-store로 주어 브라우저가 간직하지 않으므로,
 *        같은 key(id와 imageVersion)는 목록을 새로 읽거나 토큰이 바뀌어도 다시 받지 않는다. localStorage나 서비스 워커에 담지 않는다.
 *        탭을 떠나거나 로그아웃하면 clear()로 모두 놓는다.
 *
 * 받는 것: fetchBlob(url) → Promise<Blob>(실패하면 던진다), createUrl(blob), revokeUrl(url)
 */
const LOADING = { status: 'loading', src: null };
const FAILED = { status: 'failed', src: null };

export function createImageStore({ fetchBlob, createUrl, revokeUrl }) {
  const entries = new Map(); /* key → { url, state } */
  const listeners = new Set();
  const changed = () => { for (const listener of listeners) listener(); };

  const receive = async (key, entry) => {
    let state = FAILED;
    try {
      const blob = await fetchBlob(entry.url);
      /* 받는 사이 놓았으면 주소를 만들지 않는다 */
      if (entries.get(key) !== entry) return;
      state = { status: 'ready', src: createUrl(blob) };
    } catch (e) {
      console.warn('[imageStore] 그림을 받지 못했다', e?.message);
    }
    if (entries.get(key) !== entry) return;
    entry.state = state;
    changed();
  };
  const start = (key, url) => {
    const entry = { url, state: LOADING };
    entries.set(key, entry);
    changed();
    receive(key, entry);
  };
  const drop = (key) => {
    const { src } = entries.get(key).state;
    if (src) revokeUrl(src);
    entries.delete(key);
  };

  return {
    subscribe(listener) { listeners.add(listener); return () => listeners.delete(listener); },
    get: (key) => entries.get(key)?.state ?? LOADING,
    load(key, url) { if (!entries.has(key)) start(key, url); },
    /* 토큰이 바뀌었거나 목록을 새로 읽었을 때, 받지 못한 것만 다시 받는다 */
    retryFailed() { for (const [key, entry] of [...entries]) if (entry.state === FAILED) start(key, entry.url); },
    release(key) { if (entries.has(key)) { drop(key); changed(); } },
    clear() { for (const key of [...entries.keys()]) drop(key); changed(); },
  };
}
