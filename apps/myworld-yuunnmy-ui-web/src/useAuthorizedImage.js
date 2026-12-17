/**
 * @파일명 : useAuthorizedImage
 * @설명 : Authorization 헤더가 필요한 리뷰 사진을 fetch → blob URL로 보인다. 화면에서 사라지면 revoke.
 *        plan 앱의 같은 이름 훅과 같은 규칙이다. 실패하면 { src: null, failed: true }로 빈 자리를 보이고 예외는 던지지 않는다.
 *        type은 받은 blob의 형식이다. HEIC는 Chromium이 그리지 못하므로 AuthorizedImage가 자리 표시로 바꾼다.
 */
import { useEffect, useState } from 'react';

export function useAuthorizedImage(url, accessToken) {
  const [state, setState] = useState({ src: null, type: '', failed: false });

  useEffect(() => {
    setState({ src: null, type: '', failed: false });
    if (!url || !accessToken) return undefined;
    const controller = new AbortController();
    let objectUrl = null;
    let active = true;
    fetch(url, { headers: { Authorization: `Bearer ${accessToken}` }, signal: controller.signal })
      .then((res) => (res.ok ? res.blob() : null))
      .then((blob) => {
        if (!active) return;
        if (!blob) { setState({ src: null, type: '', failed: true }); return; }
        objectUrl = URL.createObjectURL(blob);
        setState({ src: objectUrl, type: blob.type, failed: false });
      })
      .catch(() => { if (active) setState({ src: null, type: '', failed: true }); });
    return () => {
      active = false;
      controller.abort();
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [url, accessToken]);

  return state;
}
