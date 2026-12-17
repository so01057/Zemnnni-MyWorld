/**
 * @작성자 : zemnnni
 * @파일명 : useAuthorizedImage
 * @작성일 : 2026-12-17
 * @설명 : Authorization 헤더가 필요한 이미지를 fetch → blob URL로 보인다. url·토큰이 바뀌거나 화면에서 사라지면
 *        요청을 중단(AbortController)하고 blob URL을 revoke한다. 401이어도 재발급하지 않는다(fetchAuthorizedBlob).
 *        ?v=가 붙은 URL은 서버가 immutable로 주므로 다시 받아도 브라우저 HTTP 캐시가 답한다.
 *        돌려주는 값: { src, type, failed }. type은 받은 blob의 형식(HEIC 자리 표시용),
 *        실패하면 { src: null, failed: true }이고 예외는 던지지 않는다.
 */
import { useEffect, useState } from 'react';
import { fetchAuthorizedBlob } from './authorizedImage.js';

const EMPTY = { src: null, type: '', failed: false };
const FAILED = { src: null, type: '', failed: true };

export function useAuthorizedImage(url, accessToken) {
  const [state, setState] = useState(EMPTY);

  useEffect(() => {
    setState(EMPTY);
    if (!url || !accessToken) return undefined;
    const controller = new AbortController();
    let objectUrl = null;
    let active = true;
    fetchAuthorizedBlob(url, accessToken, { signal: controller.signal })
      .then((blob) => {
        if (!active) return;
        if (!blob) { setState(FAILED); return; }
        objectUrl = URL.createObjectURL(blob);
        setState({ src: objectUrl, type: blob.type, failed: false });
      })
      .catch(() => { if (active) setState(FAILED); });
    return () => {
      active = false;
      controller.abort();
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [url, accessToken]);

  return state;
}
