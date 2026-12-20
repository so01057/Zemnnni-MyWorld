/**
 * @파일명 : photosZip
 * @설명 : 초안 화면 "사진 모두 받기"(T-40an)의 React 없는 부분. 이 초안 순서로 번호를 매긴 원본 사진 zip
 *        (GET .../reviews/{id}/photos.zip?draftVersion=, yuunnmy.md T-40am)을 Authorization을 붙여 받으며 진행을 알린다.
 *        zip은 서버가 흘려 보내 전체 크기를 모를 수 있다(받은 양만 보인다). 저장(a download)은 부르는 쪽이 한다.
 *        실패 종류와 글은 데스크톱 앱 내려받기(autopost.js)의 DownloadError를 같이 쓴다.
 */
import { DownloadError, formatMb, joinChunks } from './autopost.js';

export const photosZipPath = (reviewId, version) =>
  `/api/v1/yuunnmy/review/reviews/${encodeURIComponent(reviewId)}/photos.zip?draftVersion=${encodeURIComponent(version)}`;

/* 저장할 파일 이름. 가게 이름은 넣지 않는다(서버 Content-Disposition과 같은 규칙) */
export const photosZipFileName = (reviewId, version) => `review-${reviewId}-v${version}-photos.zip`;

/* 진행 글: 전체를 알면 "1.2MB / 8.0MB 받는 중", 모르면 받은 양만 */
export function zipProgressText(received, total) {
  return total ? `사진 ${formatMb(received)} / ${formatMb(total)} 받는 중` : `사진 ${formatMb(received)} 받는 중`;
}

/* 저장 뒤 안내 */
export const zipSavedText = (fileName) => `사진을 저장했어요(${fileName}). 압축을 풀면 01번부터 글의 [사진 n] 순서예요.`;

/* 협찬처를 고른 리뷰(초안 맨 위 sponsorBanner 블록이 있을 때)만 더하는 한 줄. 서버 zip은 배너를 00_협찬배너.<확장자>로 맨 앞에 넣는다 */
export const zipBannerText = (bannerFile) =>
  `맨 앞 ${String(bannerFile ?? '').trim() || '00_협찬배너'} 파일은 협찬 배너예요. 글 맨 위 [협찬 배너] 자리에 넣고 그 사진에 협찬처 링크를 걸어요.`;

/* 협찬 코드가 있는 리뷰(초안 맨 위 sponsorBanner에 code가 있을 때, T-40bb). 서버 zip은 배너 대신 00_협찬코드.html을 맨 앞에 넣는다 */
export const ZIP_CODE_TEXT = '맨 앞 00_협찬코드.html 파일은 협찬 코드예요. "글 복사"에 이미 들어 있어 따로 넣지 않아도 돼요.';

/* 실패 → 화면 글 */
export function zipErrorText(err) {
  switch (err?.kind) {
    case 'canceled': return '사진 받기를 멈췄어요.';
    case 'auth': return '로그인이 끝났어요. 화면을 새로 고친 뒤 다시 받아 주세요.';
    case 'gone': return '리뷰나 초안을 찾을 수 없어요. 화면을 새로 고쳐 주세요.';
    case 'empty': return '받은 파일이 비어 있어요. 다시 받아 주세요.';
    case 'http': return `사진을 받지 못했어요. (${err.detail})`;
    case 'network': return '사진을 받다가 연결이 끊겼어요. 다시 받아 주세요.';
    default: return '사진을 받지 못했어요. 다시 받아 주세요.';
  }
}

const isAbort = (e) => e?.name === 'AbortError';

/*
 * zip을 받아 Blob으로 돌려준다. url은 게이트웨이 절대 주소. onProgress(received, total)는 조각마다.
 * 실패는 DownloadError(kind: canceled | network | auth | gone | http | empty)로 던진다. fetchImpl은 테스트에서 바꾼다.
 */
export async function downloadPhotosZip({ url, accessToken, signal, onProgress = () => {}, fetchImpl = fetch }) {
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
  const total = Number.isFinite(header) && header > 0 ? header : 0;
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
        onProgress(received, total);
      }
    } else {
      const whole = new Uint8Array(await res.arrayBuffer());
      chunks.push(whole);
      received = whole.byteLength;
      onProgress(received, total);
    }
  } catch (e) {
    throw new DownloadError(isAbort(e) || signal?.aborted ? 'canceled' : 'network');
  }
  if (signal?.aborted) throw new DownloadError('canceled');
  if (received === 0) throw new DownloadError('empty');
  if (total && received !== total) throw new DownloadError('network');
  return new Blob([joinChunks(chunks, total)], { type: 'application/zip' });
}
