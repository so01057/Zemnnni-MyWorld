/**
 * @파일명 : AutopostPage
 * @설명 : 데스크톱 앱 "오토 포스팅" 내려받기(/autopost, 정회원). 최신 버전·크기·등록 날짜·바뀐 점과 "내려받기",
 *        설치·첫 실행 안내. 내려받기는 Authorization을 붙여 zip을 받으며 진행률을 보이고, SHA-256이 latest와 같을 때만
 *        fileName으로 저장한다(lib/autopost.js). 해시가 다르거나 파일이 사라졌으면 latest를 다시 읽는다.
 *        앱은 Windows PC 전용이라 폰 폭에서는 "PC에서 받아 주세요"를 더 보이고 버튼은 그대로 둔다.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { DESKTOP_FILE_PATH, GATEWAY_URL } from '../api.js';
import {
  DownloadError, downloadErrorText, downloadRelease, formatMb, formatReleaseDate, latestView, progressAnnouncement, progressPercent,
  progressText, releaseFileUrl,
} from '../lib/autopost.js';
import { errorText } from '../lib/messages.js';
import { Notice } from './Notice.jsx';

/* 받은 Blob을 fileName으로 저장한다. a download를 누르고 blob URL은 잠시 뒤 푼다 */
function saveBlob(blob, fileName) {
  const href = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = href;
  a.download = fileName;
  a.rel = 'noopener';
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(href), 60_000);
}

function useLatest(desktop) {
  const [state, setState] = useState({ view: 'loading' });
  const load = useCallback(async () => {
    setState((s) => (s.view === 'release' ? { ...s, reloading: true } : { view: 'loading' }));
    try {
      setState(latestView(await desktop.latest(), null));
    } catch (e) {
      setState(latestView(null, e));
    }
  }, [desktop]);
  useEffect(() => { load(); }, [load]);
  return [state, load];
}

function InstallGuide() {
  return (
    <section className="card" aria-labelledby="autopost-guide-title">
      <h2 className="section-title" id="autopost-guide-title">설치와 첫 실행</h2>
      <ol className="autopost-steps">
        <li>Windows PC에서만 쓸 수 있어요. 컴퓨터에 Chrome이 깔려 있어야 해요.</li>
        <li>받은 zip 파일을 마우스 오른쪽 버튼 → "압축 풀기"로 풀고, 풀린 폴더의 <b>AutoPosting.exe</b>를 실행해요.</li>
        <li>서명 없는 앱이라 처음에 "Windows의 PC 보호" 창이 떠요. <b>추가 정보</b>를 누른 뒤 <b>실행</b>을 눌러 주세요.</li>
        <li>처음 한 번은 MyWorld와 네이버에 각각 로그인해요. 다음부터는 기억해요.</li>
        <li>앱은 확정한 리뷰를 블로그 글쓰기 창에 넣고 <b>임시저장까지만</b> 해요. 발행은 블로그에서 직접 확인하고 눌러 주세요.</li>
      </ol>
    </section>
  );
}

export function AutopostPage({ desktop, accessToken }) {
  const [latest, reloadLatest] = useLatest(desktop);
  /* download: { phase: 'idle'|'downloading'|'checking'|'done'|'failed', received, total, error } */
  const [download, setDownload] = useState({ phase: 'idle' });
  const controller = useRef(null);
  const busy = download.phase === 'downloading' || download.phase === 'checking';

  /* 화면을 떠나면 받던 것을 멈춘다 */
  useEffect(() => () => controller.current?.abort(), []);

  const start = async () => {
    if (latest.view !== 'release' || busy) return;
    const { release } = latest;
    const abort = new AbortController();
    controller.current = abort;
    setDownload({ phase: 'downloading', received: 0, total: release.byteSize });
    try {
      const blob = await downloadRelease({
        url: releaseFileUrl(release.url, GATEWAY_URL, DESKTOP_FILE_PATH), accessToken, release, signal: abort.signal,
        onProgress: (received, total) => {
          if (abort.signal.aborted) return;
          /* 조각마다 다시 그리지 않도록 1%가 바뀔 때만(전체를 모르면 0.1MB마다) 상태를 바꾼다 */
          setDownload((d) => {
            if (d.phase !== 'downloading') return d;
            const same = total
              ? progressPercent(d.received, d.total) === progressPercent(received, total)
              : Math.floor(d.received / 104_857.6) === Math.floor(received / 104_857.6);
            return same && d.total === total ? d : { phase: 'downloading', received, total };
          });
        },
        onChecking: () => {
          if (!abort.signal.aborted) setDownload((d) => ({ ...d, phase: 'checking' }));
        },
      });
      if (abort.signal.aborted) return;
      saveBlob(blob, release.fileName);
      setDownload({ phase: 'done', fileName: release.fileName });
    } catch (e) {
      if (controller.current !== abort) return;
      const error = e instanceof DownloadError ? e : new DownloadError('unknown');
      setDownload({ phase: 'failed', error });
      /* 받는 사이 활성 버전이 바뀌었을 수 있다(서버 문서): 최신본을 다시 읽어 보인다 */
      if (error.kind === 'hash' || error.kind === 'gone') reloadLatest();
    } finally {
      if (controller.current === abort) controller.current = null;
    }
  };

  const cancel = () => controller.current?.abort();

  let body;
  if (latest.view === 'loading') {
    body = <section className="card card-loading" aria-busy="true"><ProgressBar label="최신 버전 불러오는 중" /></section>;
  } else if (latest.view === 'error') {
    body = (
      <Notice action={<button type="button" className="btn btn-secondary" onClick={reloadLatest}>다시 시도</button>}>
        최신 버전을 불러오지 못했어요. {errorText(latest.error)}
      </Notice>
    );
  } else if (latest.view === 'none') {
    body = (
      <section className="card">
        <div className="empty">
          <p>아직 올라온 버전이 없어요.</p>
          <p className="muted">올라오면 여기에서 받을 수 있어요.</p>
        </div>
      </section>
    );
  } else {
    const { release } = latest;
    const percent = progressPercent(download.received, download.total);
    const progressLabel = download.phase === 'checking'
      ? '받은 파일을 확인하는 중이에요…'
      : progressText(download.received, download.total);
    body = (
      <section className="card autopost-release" aria-labelledby="autopost-version" aria-busy={busy}>
        <h2 className="section-title" id="autopost-version">최신 버전 {release.version}</h2>
        <dl className="autopost-meta">
          <div><dt>크기</dt><dd>{formatMb(release.byteSize)}</dd></div>
          <div><dt>올라온 날</dt><dd>{formatReleaseDate(release.createdAt)}</dd></div>
          <div><dt>파일</dt><dd className="autopost-file">{release.fileName}</dd></div>
        </dl>
        {release.note && (
          <div className="autopost-note">
            <h3 className="sub-title">바뀐 점</h3>
            <p className="autopost-note-text">{release.note}</p>
          </div>
        )}
        <p className="autopost-pc-only muted small">이 앱은 Windows PC에서만 돌아가요. PC에서 받아 주세요.</p>
        <div className="form-actions">
          <button type="button" className="btn btn-primary" onClick={start} aria-disabled={busy || undefined}>
            {busy ? '내려받는 중…' : '내려받기'}
          </button>
          {download.phase === 'downloading' && (
            <button type="button" className="btn btn-secondary" onClick={cancel}>멈추기</button>
          )}
        </div>
        {busy && (
          <div className="autopost-progress">
            <div className="autopost-bar" role="progressbar" aria-label="오토 포스팅 내려받기"
                 aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent} aria-valuetext={progressLabel}>
              <span className="autopost-bar-fill" style={{ width: `${percent}%` }} />
            </div>
            <p className="upload-progress" aria-hidden="true">{progressLabel}</p>
          </div>
        )}
        {/* 읽히는 칸은 단계가 바뀔 때만 글이 바뀐다(시작, 10% 단위, 확인하는 중). 보이는 진행 글은 위에서 1%마다 */}
        <p className="visually-hidden" role="status" aria-live="polite" aria-atomic="true">
          {progressAnnouncement(download.phase, download.received, download.total)}
        </p>
        {download.phase === 'done' && (
          <Notice tone="info">
            저장했어요({download.fileName}). 브라우저의 내려받기 폴더에서 찾아 압축을 풀어 주세요.
          </Notice>
        )}
        {download.phase === 'failed' && (
          <Notice tone={download.error.kind === 'canceled' ? 'info' : 'warning'}>{downloadErrorText(download.error)}</Notice>
        )}
      </section>
    );
  }

  return (
    <div className="stack">
      <div className="page-head">
        <h1 className="page-title">오토 포스팅</h1>
      </div>
      <p className="page-lead muted">확정한 리뷰를 네이버 블로그 글쓰기 창에 넣고 임시저장해 주는 PC 앱이에요.</p>
      {body}
      <InstallGuide />
    </div>
  );
}
