/**
 * @파일명 : CopyToBlog
 * @설명 : 초안 화면의 "네이버 블로그로 옮기기"(T-40an). "글 복사"는 초안 본문을 서식째(text/html + text/plain) 클립보드에 넣고,
 *        "제목 복사"는 제목만, "사진 모두 받기"는 이 초안 순서로 번호를 매긴 원본 사진 zip을 받는다(번호가 글의 [사진 n]과 같다).
 *        글을 만드는 규칙은 lib/copyDraft.js, 복사는 lib/clipboard.js, 받기는 lib/photosZip.js.
 */
import { useEffect, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { GATEWAY_URL } from '../api.js';
import { DownloadError } from '../lib/autopost.js';
import { copyRich } from '../lib/clipboard.js';
import { COPIED_TEXT, COPY_FAILED_TEXT, TITLE_COPIED_TEXT, draftClipboard, escapeHtml } from '../lib/copyDraft.js';
import { downloadPhotosZip, photosZipFileName, photosZipPath, zipErrorText, zipProgressText } from '../lib/photosZip.js';
import { saveBlob } from '../lib/saveBlob.js';
import { Notice } from './Notice.jsx';

export function CopyToBlog({ reviewId, version, draft, photos, accessToken }) {
  const [copy, setCopy] = useState({ tone: 'info', text: '' });
  /* zip: { phase: 'idle'|'downloading'|'done'|'failed', received, total, error, fileName } */
  const [zip, setZip] = useState({ phase: 'idle' });
  const controller = useRef(null);
  const busy = zip.phase === 'downloading';

  useEffect(() => () => controller.current?.abort(), []);

  const copyBody = async () => {
    setCopy({ tone: 'info', text: '' });
    const done = await copyRich(draftClipboard(draft, photos));
    setCopy(done ? { tone: 'info', text: COPIED_TEXT } : { tone: 'warning', text: COPY_FAILED_TEXT });
  };

  const copyTitle = async () => {
    setCopy({ tone: 'info', text: '' });
    const title = String(draft.title ?? '');
    const done = await copyRich({ html: escapeHtml(title), plain: title });
    setCopy(done ? { tone: 'info', text: TITLE_COPIED_TEXT } : { tone: 'warning', text: COPY_FAILED_TEXT });
  };

  const download = async () => {
    if (busy) return;
    const abort = new AbortController();
    controller.current = abort;
    const fileName = photosZipFileName(reviewId, version);
    setZip({ phase: 'downloading', received: 0, total: 0 });
    try {
      const blob = await downloadPhotosZip({
        url: `${GATEWAY_URL}${photosZipPath(reviewId, version)}`, accessToken, signal: abort.signal,
        onProgress: (received, total) => { if (!abort.signal.aborted) setZip({ phase: 'downloading', received, total }); },
      });
      if (abort.signal.aborted) return;
      saveBlob(blob, fileName);
      setZip({ phase: 'done', fileName });
    } catch (e) {
      if (controller.current !== abort) return;
      setZip({ phase: 'failed', error: e instanceof DownloadError ? e : new DownloadError('network') });
    } finally {
      if (controller.current === abort) controller.current = null;
    }
  };

  return (
    <section className="card copy-card" aria-labelledby="copy-title" aria-busy={busy}>
      <h2 className="section-title" id="copy-title">네이버 블로그로 옮기기</h2>
      <ol className="copy-steps small">
        <li>"사진 모두 받기"로 사진을 받아 압축을 풀어요. 파일 번호가 글의 [사진 n]과 같아요.</li>
        <li>"글 복사" 뒤 네이버 글쓰기 본문에 붙여 넣고, [사진 n] 자리에 그 번호 사진을 넣어요.</li>
        <li>[지도: …] 자리는 네이버 에디터의 장소 버튼으로 가게를 넣어요.</li>
      </ol>
      <div className="copy-actions">
        <button type="button" className="btn btn-primary" onClick={copyBody}>글 복사</button>
        <button type="button" className="btn btn-secondary" onClick={copyTitle}>제목 복사</button>
        <button type="button" className="btn btn-secondary" onClick={download} aria-disabled={busy || undefined}>
          {busy ? '사진 받는 중…' : '사진 모두 받기'}
        </button>
        {busy && <button type="button" className="btn btn-secondary" onClick={() => controller.current?.abort()}>멈추기</button>}
      </div>
      {busy && (
        <div className="autopost-progress">
          <ProgressBar label="사진 받는 중" />
          <p className="upload-progress" aria-hidden="true">{zipProgressText(zip.received, zip.total)}</p>
        </div>
      )}
      <p className="visually-hidden" role="status" aria-live="polite">{busy ? '사진을 받기 시작했어요.' : ''}</p>
      {copy.text && <Notice tone={copy.tone}>{copy.text}</Notice>}
      {zip.phase === 'done' && <Notice tone="info">사진을 저장했어요({zip.fileName}). 압축을 풀면 01번부터 글의 [사진 n] 순서예요.</Notice>}
      {zip.phase === 'failed' && <Notice tone={zip.error.kind === 'canceled' ? 'info' : 'warning'}>{zipErrorText(zip.error)}</Notice>}
    </section>
  );
}
