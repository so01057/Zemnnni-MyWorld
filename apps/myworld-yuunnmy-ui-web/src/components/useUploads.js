/**
 * @파일명 : useUploads
 * @설명 : 사진 올리기 줄(lib/uploadStore.js의 uploads)을 React 화면에서 읽는다. 줄이 바뀔 때만 다시 그린다.
 */
import { useCallback, useSyncExternalStore } from 'react';
import { uploads } from '../lib/uploadStore.js';

export function useUploads(id) {
  const read = useCallback(() => uploads.get(id), [id]);
  return useSyncExternalStore(uploads.subscribe, read, read);
}
