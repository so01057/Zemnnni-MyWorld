/**
 * @파일명 : autopost
 * @설명 : 오토 포스팅(데스크톱 앱) 내려받기 페이지의 React 없는 부분. 최신본 응답 판단, 크기·날짜 글,
 *        Authorization을 붙여 zip을 받으며 진행률을 알리고, 받은 바이트의 SHA-256을 latest의 sha256과 맞춰 본다.
 *        서버 쪽은 yuunnmy.md "데스크톱 앱 배포"(T-40ad). 서버는 내려줄 때 해시를 다시 재지 않으므로 맞추는 일은 여기서 한다.
 */

export const AUTOPOST_PATH = '/autopost';

const MB = 1024 * 1024;

/* 바이트를 MB 글로. 10MB 아래는 소수 한 자리, 그 위는 정수 */
export function formatMb(bytes) {
  const n = Number(bytes);
  if (!Number.isFinite(n) || n < 0) return '';
  const mb = n / MB;
  return `${mb < 10 ? mb.toFixed(1) : Math.round(mb)}MB`;
}

/* 등록 날짜. 서버 시각은 KST 벽시계에 +09:00이 붙은 ISO다. 브라우저 시간대와 상관없이 'YYYY년 M월 D일' */
export function formatReleaseDate(iso) {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(String(iso ?? ''));
  return m ? `${m[1]}년 ${Number(m[2])}월 ${Number(m[3])}일` : '';
}

/* 진행 글: "12.3MB / 150MB 받는 중 (8%)". 전체를 모르면 받은 양만 */
export function progressText(received, total) {
  if (!total) return `${formatMb(received)} 받는 중`;
  return `${formatMb(received)} / ${formatMb(total)} 받는 중 (${progressPercent(received, total)}%)`;
}

export function progressPercent(received, total) {
  if (!total) return 0;
  return Math.min(100, Math.floor((Number(received) / Number(total)) * 100));
}

/*
 * 스크린 리더에 읽힐 글. 조각마다 바뀌면 계속 읽히므로 단계가 바뀔 때만 다른 글이 된다:
 * 시작, 10% 단위, 확인하는 중. 전체를 모르면 받는 동안 한 글로 둔다.
 */
export function progressAnnouncement(phase, received, total) {
  if (phase === 'checking') return '받은 파일을 확인하는 중이에요.';
  if (phase !== 'downloading') return '';
  const step = Math.floor(progressPercent(received, total) / 10) * 10;
  return step > 0 ? `${step}% 받았어요.` : '내려받기를 시작했어요.';
}

/*
 * 받을 주소. Authorization(access token)을 붙여 보내므로 게이트웨이 밖으로 나가면 안 된다.
 * 서버가 준 url이 '/'로 시작하는 상대경로('//'·'/\\' 아님)일 때만 게이트웨이에 붙여 쓰고,
 * 절대 주소나 이상한 값이면 기본 경로(fallbackPath)를 쓴다.
 */
export function releaseFileUrl(url, gatewayUrl, fallbackPath) {
  const path = typeof url === 'string' && /^\/(?![\/\\])/.test(url) ? url : fallbackPath;
  return `${gatewayUrl}${path}`;
}

/*
 * latest 읽기 결과를 화면 상태로.
 *   { view: 'release', release } 올라온 버전이 있다
 *   { view: 'none' }            404(활성 배포본 없음 REVIEW035)
 *   { view: 'error', error }    그 밖의 실패
 */
export function latestView(release, error) {
  if (error) return error?.status === 404 ? { view: 'none' } : { view: 'error', error };
  return release ? { view: 'release', release } : { view: 'none' };
}

/* 내려받기 실패 종류. 화면 글은 downloadErrorText */
export class DownloadError extends Error {
  constructor(kind, detail) {
    super(kind);
    this.name = 'DownloadError';
    this.kind = kind;
    this.detail = detail ?? null;
  }
}

/* 실패 종류 → 화면 글. 해시가 다르면 저장하지 않았다는 것을 꼭 말한다 */
export function downloadErrorText(err) {
  switch (err?.kind) {
    case 'canceled': return '내려받기를 멈췄어요.';
    case 'hash': return '받은 파일이 등록된 파일과 달라 저장하지 않았어요. 잠시 뒤 다시 받아 주세요.';
    case 'size': return '받은 파일 크기가 등록된 크기와 달라 저장하지 않았어요. 다시 받아 주세요.';
    case 'gone': return '올라온 버전이 바뀌었거나 사라졌어요. 새로 고친 정보로 다시 받아 주세요.';
    case 'auth': return '로그인이 끝났어요. 화면을 새로 고친 뒤 다시 받아 주세요.';
    case 'http': return `내려받지 못했어요. (${err.detail})`;
    case 'crypto': return '이 브라우저에서는 받은 파일을 확인할 수 없어 저장하지 않았어요. 최신 Chrome에서 받아 주세요.';
    case 'network': return '내려받다가 연결이 끊겼어요. 다시 받아 주세요.';
    default: return '내려받지 못했어요. 다시 받아 주세요.';
  }
}

/* SHA-256 결과를 소문자 hex로 */
export function toHex(buffer) {
  return [...new Uint8Array(buffer)].map((b) => b.toString(16).padStart(2, '0')).join('');
}

export const sameSha256 = (a, b) => !!a && !!b && String(a).toLowerCase() === String(b).toLowerCase();

/* 받은 조각을 한 덩어리로. 전체 크기를 알면 그만큼만 잡아 큰 파일도 복사를 한 번으로 줄인다 */
export function joinChunks(chunks, total) {
  const length = chunks.reduce((n, c) => n + c.byteLength, 0);
  const out = new Uint8Array(total && total === length ? total : length);
  let offset = 0;
  for (const c of chunks) {
    out.set(c, offset);
    offset += c.byteLength;
  }
  return out;
}

const isAbort = (e) => e?.name === 'AbortError';

/*
 * zip을 받아 SHA-256을 맞춰 본 뒤 Blob으로 돌려준다. 저장(a download)은 부르는 쪽이 한다.
 * release는 latest 응답({ byteSize, sha256, fileName }), url은 releaseFileUrl로 만든 게이트웨이 주소.
 * onProgress(received, total)는 조각마다, onChecking()은 다 받고 해시를 재기 직전에 한 번. 실패는 DownloadError(kind)로 던진다. 해시가 다르면 Blob을 만들지 않는다.
 * fetchImpl·subtle은 테스트에서 바꾼다.
 */
export async function downloadRelease({
  url, accessToken, release, signal, onProgress = () => {}, onChecking = () => {}, fetchImpl = fetch, subtle = globalThis.crypto?.subtle,
}) {
  if (!subtle?.digest) throw new DownloadError('crypto');
  let res;
  try {
    res = await fetchImpl(url, { headers: { Authorization: `Bearer ${accessToken}` }, signal, cache: 'no-store' });
  } catch (e) {
    throw new DownloadError(isAbort(e) ? 'canceled' : 'network');
  }
  if (res.status === 401) throw new DownloadError('auth');
  if (res.status === 404) throw new DownloadError('gone');
  if (!res.ok) throw new DownloadError('http', res.status);

  const header = Number(res.headers.get('Content-Length'));
  const total = Number(release?.byteSize) || (Number.isFinite(header) && header > 0 ? header : 0);
  const chunks = [];
  let received = 0;
  onProgress(0, total);
  try {
    if (res.body?.getReader) {
      const reader = res.body.getReader();
      for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        chunks.push(value);
        received += value.byteLength;
        if (total && received > total) {
          await reader.cancel().catch(() => {});
          throw new DownloadError('size');
        }
        onProgress(received, total);
      }
    } else {
      const whole = new Uint8Array(await res.arrayBuffer());
      chunks.push(whole);
      received = whole.byteLength;
      onProgress(received, total);
    }
  } catch (e) {
    if (e instanceof DownloadError) throw e;
    throw new DownloadError(isAbort(e) || signal?.aborted ? 'canceled' : 'network');
  }
  if (signal?.aborted) throw new DownloadError('canceled');
  if (total && received !== total) throw new DownloadError('size');

  onChecking();
  const bytes = joinChunks(chunks, total);
  let actual;
  try {
    actual = toHex(await subtle.digest('SHA-256', bytes));
  } catch {
    throw new DownloadError('crypto');
  }
  if (!sameSha256(actual, release?.sha256)) throw new DownloadError('hash');
  return new Blob([bytes], { type: 'application/zip' });
}
