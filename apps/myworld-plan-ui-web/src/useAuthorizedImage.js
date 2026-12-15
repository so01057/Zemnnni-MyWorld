/**
 * @작성자 : zemnnni
 * @파일명 : useAuthorizedImage
 * @작성일 : 2026-12-15
 * @설명 : Authorization 헤더가 필요한 사진을 fetch → blob URL로 보인다. 화면에서 사라지면 revoke
 */
import { useEffect, useState } from 'react';

/*
 * <img src>는 헤더를 못 붙이고, 공용 createApiClient는 JSON이 아닌 응답을 null로 돌려주므로 직접 fetch한다.
 * 401이어도 여기서 재발급하지 않는다: 같은 화면의 JSON 호출이 토큰을 갱신하면 accessToken이 바뀌어 다시 받는다.
 * ?v=가 붙은 URL은 서버가 immutable로 주므로 다시 받아도 브라우저 HTTP 캐시가 답한다.
 * 실패하면 { src: null, failed: true }로 빈 자리를 보이게 하고 예외는 던지지 않는다.
 */
export function useAuthorizedImage(url, accessToken) {
  const [state, setState] = useState({ src: null, failed: false });

  useEffect(() => {
    setState({ src: null, failed: false });
    if (!url || !accessToken) return undefined;
    const controller = new AbortController();
    let objectUrl = null;
    let active = true;
    fetch(url, { headers: { Authorization: `Bearer ${accessToken}` }, signal: controller.signal })
      .then((res) => (res.ok ? res.blob() : null))
      .then((blob) => {
        if (!active) return;
        if (!blob) { setState({ src: null, failed: true }); return; }
        objectUrl = URL.createObjectURL(blob);
        setState({ src: objectUrl, failed: false });
      })
      .catch(() => { if (active) setState({ src: null, failed: true }); });
    return () => {
      active = false;
      controller.abort();
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [url, accessToken]);

  return state;
}
