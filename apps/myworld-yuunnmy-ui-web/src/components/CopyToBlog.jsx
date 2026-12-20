/**
 * @파일명 : CopyToBlog
 * @설명 : 초안 화면의 "네이버 블로그로 옮기기"(T-40an). "글 복사"는 초안 본문을 서식째(text/html + text/plain) 클립보드에 넣고,
 *        "제목 복사"는 제목만, "사진 모두 받기"는 이 초안 순서로 번호를 매긴 원본 사진 zip을 받는다(번호가 글의 [사진 n]과 같다).
 *        협찬 배너 블록이 있으면 배너 사진을 넣고 링크를 거는 안내를 한 줄 더 보인다(T-40aq).
 *        받기가 끝난 뒤 안내에도 그때만 "zip 맨 앞 00_협찬배너 파일을 글 맨 위에 넣고 링크를 건다"는 한 줄을 더한다(T-40ar).
 *        협찬 코드 블록(T-40bb)이면 배너 대신 코드가 "글 복사" HTML 맨 위에 들어간다는 안내와 zip의 00_협찬코드.html 한 줄을 보인다.
 *        글을 만드는 규칙은 lib/copyDraft.js, 복사는 lib/clipboard.js, 받기는 lib/photosZip.js.
 *        결과 안내(복사·저장·멈춤)는 늘 붙어 있는 숨은 알림 칸이 읽고, 보이는 info 안내는 role 없이 둔다(경고는 role="alert").
 *        받기가 끝날 때 포커스가 "멈추기"에 있었으면 "사진 모두 받기"로 옮긴다(버튼이 사라져도 포커스를 잃지 않게).
 *        "멈추기"가 DOM에서 빠질 때 Chromium은 blur를 보내므로, 다른 요소로 옮겨 간 blur(relatedTarget)만 표시를 지운다.
 */
import { useEffect, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { GATEWAY_URL } from '../api.js';
import { DownloadError } from '../lib/autopost.js';
import { copyRich } from '../lib/clipboard.js';
import { COPY_FAILED_TEXT, TITLE_COPIED_TEXT, copiedText, draftClipboard, escapeHtml } from '../lib/copyDraft.js';
import { ZIP_CODE_TEXT, downloadPhotosZip, photosZipFileName, photosZipPath, zipBannerText, zipErrorText, zipProgressText, zipSavedText } from '../lib/photosZip.js';
import { saveBlob } from '../lib/saveBlob.js';
import { bannerView, hasSponsorCode } from '../lib/sponsors.js';
import { Notice } from './Notice.jsx';

export function CopyToBlog({ reviewId, version, draft, photos, accessToken }) {
  const [copy, setCopy] = useState({ tone: 'info', text: '' });
  /* zip: { phase: 'idle'|'downloading'|'done'|'failed', received, total, error, fileName } */
  const [zip, setZip] = useState({ phase: 'idle' });
  const [status, setStatus] = useState('');
  const controller = useRef(null);
  const announceTimer = useRef(null);
  const downloadButton = useRef(null);
  const stopHasFocus = useRef(false);
  const busy = zip.phase === 'downloading';
  const bannerBlock = (draft.blocks ?? []).find((b) => b?.type === 'sponsorBanner');
  const hasCode = hasSponsorCode(bannerBlock);
  const hasBanner = Boolean(bannerBlock) && !hasCode;
  const bannerLine = hasCode ? ZIP_CODE_TEXT : hasBanner ? zipBannerText(bannerView(bannerBlock).file) : '';

  useEffect(() => () => {
    controller.current?.abort();
    clearTimeout(announceTimer.current);
  }, []);

  useEffect(() => {
    if (busy || !stopHasFocus.current) return;
    stopHasFocus.current = false;
    const active = document.activeElement;
    if (!active || active === document.body) downloadButton.current?.focus();
  }, [busy]);

  /* 같은 글이 잇달아 와도 읽히도록 알림 칸을 비운 뒤 넣는다 */
  const announce = (text) => {
    clearTimeout(announceTimer.current);
    setStatus('');
    if (text) announceTimer.current = setTimeout(() => setStatus(text), 60);
  };

  const showCopy = (done, okText) => {
    setCopy(done ? { tone: 'info', text: okText } : { tone: 'warning', text: COPY_FAILED_TEXT });
    announce(done ? okText : '');
  };

  const copyBody = async () => {
    setCopy({ tone: 'info', text: '' });
    const content = draftClipboard(draft, photos);
    showCopy(await copyRich(content), copiedText(content.hasBanner, content.hasCode));
  };

  const copyTitle = async () => {
    setCopy({ tone: 'info', text: '' });
    const title = String(draft.title ?? '');
    showCopy(await copyRich({ html: escapeHtml(title), plain: title }), TITLE_COPIED_TEXT);
  };

  const download = async () => {
    if (busy) return;
    const abort = new AbortController();
    controller.current = abort;
    const fileName = photosZipFileName(reviewId, version);
    setZip({ phase: 'downloading', received: 0, total: 0 });
    announce('사진을 받기 시작했어요.');
    try {
      const blob = await downloadPhotosZip({
        url: `${GATEWAY_URL}${photosZipPath(reviewId, version)}`, accessToken, signal: abort.signal,
        onProgress: (received, total) => { if (!abort.signal.aborted) setZip({ phase: 'downloading', received, total }); },
      });
      if (abort.signal.aborted) return;
      saveBlob(blob, fileName);
      setZip({ phase: 'done', fileName });
      announce(bannerLine ? `${zipSavedText(fileName)} ${bannerLine}` : zipSavedText(fileName));
    } catch (e) {
      if (controller.current !== abort) return;
      const error = e instanceof DownloadError ? e : new DownloadError('network');
      setZip({ phase: 'failed', error });
      announce(error.kind === 'canceled' ? zipErrorText(error) : '');
    } finally {
      if (controller.current === abort) controller.current = null;
    }
  };

  return (
    <section className="card copy-card" aria-labelledby="copy-title" aria-busy={busy}>
      <h2 className="section-title" id="copy-title">네이버 블로그로 옮기기</h2>
      <ol className="copy-steps small">
        <li>"글 복사" 뒤 네이버 글쓰기 본문에 붙여 넣어요. 제목은 "제목 복사"로 따로 넣어요.</li>
        <li>"사진 모두 받기"로 사진을 받아 압축을 풀고, [사진 n] 자리에 같은 번호 사진을 넣어요.</li>
        <li>[지도: …] 자리는 네이버 에디터의 장소 버튼으로 가게를 넣어요.</li>
        {hasCode && <li>맨 위 협찬 코드는 "글 복사"에 HTML로 그대로 들어가요. 고치지 말고 그대로 붙여 넣어요.</li>}
        {hasBanner && <li>맨 위 [협찬 배너] 자리에는 zip의 00_협찬배너 사진을 넣고, 그 사진에 협찬처 링크를 걸어요.</li>}
      </ol>
      <div className="copy-actions">
        <button type="button" className="btn btn-primary" onClick={copyBody}>글 복사</button>
        <button type="button" className="btn btn-secondary" onClick={copyTitle}>제목 복사</button>
        <button type="button" className="btn btn-secondary" ref={downloadButton} onClick={download} aria-disabled={busy || undefined}>
          {busy ? '사진 받는 중…' : '사진 모두 받기'}
        </button>
        {busy && (
          <button
            type="button"
            className="btn btn-secondary"
            onFocus={() => { stopHasFocus.current = true; }}
            onBlur={(e) => { if (e.relatedTarget) stopHasFocus.current = false; }}
            onClick={() => { stopHasFocus.current = true; controller.current?.abort(); }}
          >
            멈추기
          </button>
        )}
      </div>
      {busy && (
        <div className="autopost-progress">
          <ProgressBar label="사진 받는 중" />
          <p className="upload-progress" aria-hidden="true">{zipProgressText(zip.received, zip.total)}</p>
        </div>
      )}
      <p className="visually-hidden" role="status" aria-live="polite">{status}</p>
      {copy.text && <Notice tone={copy.tone} quiet>{copy.text}</Notice>}
      {zip.phase === 'done' && (
        <Notice tone="info" quiet>
          <p>{zipSavedText(zip.fileName)}</p>
          {bannerLine && <p>{bannerLine}</p>}
        </Notice>
      )}
      {zip.phase === 'failed' && <Notice tone={zip.error.kind === 'canceled' ? 'info' : 'warning'} quiet>{zipErrorText(zip.error)}</Notice>}
    </section>
  );
}
