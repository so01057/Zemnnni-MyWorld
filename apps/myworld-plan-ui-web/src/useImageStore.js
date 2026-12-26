/**
 * @작성자 : zemnnni
 * @파일명 : useImageStore
 * @작성일 : 2026-12-26
 * @설명 : imageStore를 화면에 잇는 훅. 저장소는 쓰는 화면이 사라지면 비운다. 규칙은 imageStore.js에 있다.
 */
import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { createImageStore } from './imageStore.js';

export function useImageStore(accessToken) {
  const token = useRef(accessToken);
  token.current = accessToken;
  const [store] = useState(() => createImageStore({
    fetchBlob: async (url) => {
      const res = await fetch(url, { headers: { Authorization: `Bearer ${token.current}` }, cache: 'no-store' });
      if (!res.ok) throw new Error(`image ${res.status}`);
      return res.blob();
    },
    createUrl: (blob) => URL.createObjectURL(blob),
    revokeUrl: (url) => URL.revokeObjectURL(url),
  }));
  useEffect(() => () => store.clear(), [store]);
  useEffect(() => { store.retryFailed(); }, [store, accessToken]);
  return store;
}

/* wanted가 참이 되면 받는다. 결과: { status: 'loading' | 'ready' | 'failed', src } */
export function useStoredImage(store, key, url, wanted) {
  const state = useSyncExternalStore(store.subscribe, () => store.get(key));
  useEffect(() => { if (wanted) store.load(key, url); }, [store, key, url, wanted]);
  return state;
}
