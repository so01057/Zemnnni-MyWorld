/**
 * @파일명 : CopyToBlog
 * @설명 : 초안 화면의 "네이버 블로그로 옮기기"(T-40an). "글 복사"는 초안 본문을 서식째(text/html + text/plain) 클립보드에 넣고,
 *        "제목 복사"는 제목만, "사진 모두 받기"는 이 초안 순서로 번호를 매긴 원본 사진 zip을 받는다(번호가 글의 [사진 n]과 같다).
 *        협찬 코드 블록(T-40bb)이 있으면 코드가 "글 복사" HTML 맨 위에 들어간다는 안내와, 받기가 끝난 뒤 zip의 00_협찬코드.html 한 줄을 보인다.
 *        예전 초안의 협찬처 배너(코드 없는 sponsorBanner)는 안내하지 않는다(T-40bo).
 *        태그(T-40db)가 있으면 "글 복사" 끝에 해시태그 한 줄이 붙고, "태그 복사"로 그 줄만 복사한다. 손으로 옮길 때 대표사진은 네이버에서
 *        직접 골라야 한다고 한 줄 안내한다. 대표를 정했으면 그 사진을 말하되, zip 안 파일 이름은 서버가 준 draft.coverZipFile만 쓴다
 *        (draft.coverFile은 내보내기 이름이라 zip 번호와 다를 수 있다).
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
import { COPY_FAILED_TEXT, TAGS_COPIED_TEXT, TITLE_COPIED_TEXT, copiedText, draftClipboard, escapeHtml, tagsClipboard } from '../lib/copyDraft.js';
import { COVER_MANUAL_TEXT } from '../lib/draftCover.js';
import { ZIP_CODE_TEXT, downloadPhotosZip, photosZipFileName, photosZipPath, zipErrorText, zipProgressText, zipSavedText } from '../lib/photosZip.js';
import { saveBlob } from '../lib/saveBlob.js';
import { hasSponsorCode } from '../lib/sponsors.js';
import { Notice } from './Notice.jsx';

export function CopyToBlog({ reviewId, version, draft, photos, accessToken, vlog = false }) {
  const [copy, setCopy] = useState({ tone: 'info', text: '' });
  /* zip: { phase: 'idle'|'downloading'|'done'|'failed', received, total, error, fileName } */
  const [zip, setZip] = useState({ phase: 'idle' });
  const [status, setStatus] = useState('');
  const controller = useRef(null);
  const announceTimer = useRef(null);
  const downloadButton = useRef(null);
  const stopHasFocus = useRef(false);
  const busy = zip.phase === 'downloading';
  const hasCode = (draft.blocks ?? []).some(hasSponsorCode);
  const codeLine = hasCode ? ZIP_CODE_TEXT : '';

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
    showCopy(await copyRich(content), copiedText(content.hasCode));
  };

  const copyTitle = async () => {
    setCopy({ tone: 'info', text: '' });
    const title = String(draft.title ?? '');
    showCopy(await copyRich({ html: escapeHtml(title), plain: title }), TITLE_COPIED_TEXT);
  };

  const tags = tagsClipboard(draft);
  const copyTags = async () => {
    setCopy({ tone: 'info', text: '' });
    showCopy(await copyRich(tags), TAGS_COPIED_TEXT);
  };
  const coverZip = typeof draft.coverZipFile === 'string' && draft.coverZipFile ? draft.coverZipFile : null;
  const coverLine = draft.coverPhotoId
    ? `${COVER_MANUAL_TEXT} 이 초안의 대표는 ${coverZip ? `"사진 모두 받기"의 ${coverZip}` : '미리보기에 "대표" 표시가 있는 사진'}이에요.`
    : COVER_MANUAL_TEXT;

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
      announce(codeLine ? `${zipSavedText(fileName)} ${codeLine}` : zipSavedText(fileName));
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
        <li>[지도: …] 자리는 네이버 에디터의 장소 버튼으로 {vlog ? '간 곳을' : '가게를'} 넣어요.</li>
        {tags && <li>"글 복사" 끝에 해시태그 한 줄이 함께 들어가요. 태그만 따로 넣으려면 "태그 복사"를 써요.</li>}
        <li>{coverLine}</li>
        {hasCode && <li>맨 위 협찬 코드는 "글 복사"에 HTML로 그대로 들어가요. 고치지 말고 그대로 붙여 넣어요.</li>}
      </ol>
      <div className="copy-actions">
        <button type="button" className="btn btn-primary" onClick={copyBody}>글 복사</button>
        <button type="button" className="btn btn-secondary" onClick={copyTitle}>제목 복사</button>
        {tags && <button type="button" className="btn btn-secondary" onClick={copyTags}>태그 복사</button>}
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
          {codeLine && <p>{codeLine}</p>}
        </Notice>
      )}
      {zip.phase === 'failed' && <Notice tone={zip.error.kind === 'canceled' ? 'info' : 'warning'} quiet>{zipErrorText(zip.error)}</Notice>}
    </section>
  );
}
