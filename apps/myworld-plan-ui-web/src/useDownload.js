/**
 * @작성자 : zemnnni
 * @파일명 : useDownload
 * @작성일 : 2026-12-26
 * @설명 : 크게 보기의 "원본 내려받기". 원본도 로그인한 요청으로만 받는다. 받은 파일을 이 기기에 저장할 뿐 주소를 밖에 내놓지 않는다.
 *        받는 중에 다시 부르면 넘긴다. 돌려주는 download(url, nameOf(type))는 내려받지 못했을 때만 false로 끝난다.
 */
import { useCallback, useRef, useState } from 'react';

async function saveOriginal(url, accessToken, nameOf) {
  const res = await fetch(url, { headers: { Authorization: `Bearer ${accessToken}` } });
  if (!res.ok) throw new Error(`original ${res.status}`);
  const blob = await res.blob();
  const href = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = href;
  link.download = nameOf(blob.type);
  link.click();
  /* 바로 놓으면 저장을 시작하지 못하는 브라우저가 있다 */
  setTimeout(() => URL.revokeObjectURL(href), 10000);
}

export function useDownload(accessToken) {
  const busy = useRef(false);
  const [downloading, setDownloading] = useState(false);
  const download = useCallback(async (url, nameOf) => {
    if (busy.current) return true;
    busy.current = true;
    setDownloading(true);
    try {
      await saveOriginal(url, accessToken, nameOf);
      return true;
    } catch (e) {
      console.warn('[useDownload] 원본을 내려받지 못했다', e?.message);
      return false;
    } finally {
      busy.current = false;
      setDownloading(false);
    }
  }, [accessToken]);
  return [downloading, download];
}
