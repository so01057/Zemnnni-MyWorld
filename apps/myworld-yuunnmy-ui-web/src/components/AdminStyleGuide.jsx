/**
 * @파일명 : AdminStyleGuide
 * @설명 : /admin/style-guide 말투 가이드 관리(ADMIN만). 버전 목록과 상태(검토 전·쓰는 중·지난 승인), 버전 내용 보기(마크다운 원문을 글로),
 *        승인(확인 창), 다시 만들기(생성 실행 시작 → 묶음 진행 표시, 끝나면 목록 다시 읽기), 수집 실행과 마지막 결과.
 *        도는 실행이 있으면 몇 초마다 다시 읽는다. 관리자가 아니면 안내만 보이고 관리자 API를 부르지 않는다.
 *        가이드 내용은 React 글로만 넣는다(HTML로 넣지 않는다).
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { adminApi } from '../api.js';
import { canApprove, collectRunText, guideRunProgress, guideStatusLabel, isRunning, runStatusLabel } from '../lib/admin.js';
import { formatTime } from '../lib/access.js';
import { errorText } from '../lib/messages.js';
import { Link } from '../router.jsx';
import { AdminOnly } from './AdminOnly.jsx';
import { Modal } from './Modal.jsx';
import { Notice } from './Notice.jsx';

const POLL_MS = 3000;

function GuideContent({ admin, version, onClose }) {
  const [guide, setGuide] = useState(null);
  const [error, setError] = useState(null);
  const headRef = useRef(null);
  const load = useCallback(async () => {
    setError(null);
    try {
      setGuide(await admin.guide(version));
    } catch (e) {
      setError(e);
    }
  }, [admin, version]);
  useEffect(() => { load(); }, [load]);
  useEffect(() => { if (guide) headRef.current?.focus(); }, [guide]);

  return (
    <section className="card guide-view" aria-labelledby="guide-view-title" aria-busy={!guide && !error}>
      {!guide && !error && <ProgressBar label="가이드 불러오는 중" />}
      <div className="section-head">
        <h2 className="section-title" id="guide-view-title" tabIndex={-1} ref={headRef}>{version}번째 버전 내용</h2>
        <button type="button" className="btn btn-secondary btn-small" onClick={onClose}>닫기</button>
      </div>
      {error && <Notice action={<button type="button" className="btn btn-secondary" onClick={load}>다시 시도</button>}>{errorText(error, 'admin')}</Notice>}
      {guide && (
        <>
          <p className="muted small">
            {guideStatusLabel(guide.status)} · 글 {guide.basedOnPostCount ?? 0}개로 만듦 · {formatTime(guide.createdAt)}
            {guide.approvedAt ? ` · 승인 ${formatTime(guide.approvedAt)}` : ''}
          </p>
          <pre className="guide-content">{guide.content}</pre>
        </>
      )}
    </section>
  );
}

function StyleGuidePanel({ api }) {
  const admin = useMemo(() => adminApi(api), [api]);
  const [guides, setGuides] = useState(null);
  const [run, setRun] = useState(null);
  const [collectRun, setCollectRun] = useState(null);
  const [error, setError] = useState(null);
  const [loading, setLoading] = useState(true);
  const [viewing, setViewing] = useState(null);
  const [approving, setApproving] = useState(null);
  const [confirmCollect, setConfirmCollect] = useState(false);
  const [busy, setBusy] = useState(null); /* null | 'approve' | 'generate' | 'collect' */
  const [actionError, setActionError] = useState(null);
  const [notice, setNotice] = useState('');
  const headingRef = useRef(null);

  const load = useCallback(async () => {
    setError(null);
    try {
      const [g, runs, collects] = await Promise.all([admin.guides(), admin.guideRuns(), admin.collectRuns()]);
      setGuides(g ?? []);
      setRun(runs?.[0] ?? null);
      setCollectRun(collects?.[0] ?? null);
    } catch (e) {
      setError(e);
    } finally {
      setLoading(false);
    }
  }, [admin]);

  useEffect(() => { load(); }, [load]);

  /* 도는 생성·수집이 있으면 몇 초마다 다시 읽는다. 화면을 떠나면 멈춘다 */
  const polling = isRunning(run) || isRunning(collectRun);
  useEffect(() => {
    if (!polling) return undefined;
    const timer = setTimeout(load, POLL_MS);
    return () => clearTimeout(timer);
  }, [polling, run, collectRun, load]);

  const act = async (kind, call, done) => {
    setBusy(kind);
    setActionError(null);
    try {
      await call();
      setNotice(done);
      await load();
      return true;
    } catch (e) {
      setActionError({ kind, error: e });
      return false;
    } finally {
      setBusy(null);
    }
  };

  const approve = async () => {
    const ok = await act('approve', () => admin.approveGuide(approving.version), `${approving.version}번째 버전을 승인했어요. 다음 초안부터 이 가이드로 써요.`);
    if (ok) {
      setApproving(null);
      requestAnimationFrame(() => headingRef.current?.focus());
    }
  };
  const generate = () => act('generate', () => admin.generateGuide(), '가이드 다시 만들기를 시작했어요. 몇 분 걸릴 수 있어요.');
  const collect = async () => {
    const ok = await act('collect', () => admin.collect(), '수집을 시작했어요.');
    if (ok) setConfirmCollect(false);
  };

  const approved = guides?.find((g) => g.status === 'APPROVED');
  const progress = guideRunProgress(run);
  const errorOf = (kind) => (actionError?.kind === kind ? actionError.error : null);

  return (
    <div className="stack">
      <section className="card admin-panel" aria-busy={loading}>
        {loading && <ProgressBar label="말투 가이드 불러오는 중" />}
        <div className="page-head">
          <h1 className="page-title" tabIndex={-1} ref={headingRef}>말투 가이드</h1>
        </div>
        <p className="muted small">작가가 초안을 쓸 때 따르는 블로그 말투예요. 승인한 버전 하나만 쓰고, 승인한 가이드가 없으면 초안을 만들 수 없어요.</p>
        {notice && <Notice tone="info">{notice}</Notice>}
        {error && (
          <Notice action={<button type="button" className="btn btn-secondary" onClick={load}>다시 시도</button>}>
            불러오지 못했어요. {errorText(error, 'admin')}
          </Notice>
        )}
        {guides && (
          <>
            <h2 className="section-title">버전 {guides.length}개</h2>
            {guides.length === 0 ? <p className="muted">아직 가이드가 없어요. 아래 "다시 만들기"로 만들어 주세요.</p> : (
              <ul className="guide-list">
                {guides.map((g) => (
                  <li key={g.version} className="guide-item">
                    <div className="guide-item-main">
                      <span className="guide-version">{g.version}번째 버전 <span className={`chip${g.status === 'APPROVED' ? ' chip-confirmed' : ''}`}>{guideStatusLabel(g.status)}</span></span>
                      <span className="access-meta">글 {g.basedOnPostCount ?? 0}개 · 만든 때 {formatTime(g.createdAt)}{g.approvedAt ? ` · 승인 ${formatTime(g.approvedAt)}` : ''}</span>
                    </div>
                    <div className="guide-item-actions">
                      <button type="button" className="btn btn-secondary btn-small" aria-pressed={viewing === g.version}
                              onClick={() => setViewing(viewing === g.version ? null : g.version)}>{viewing === g.version ? '내용 닫기' : '내용 보기'}</button>
                      {canApprove(g) && (
                        <button type="button" className="btn btn-secondary btn-small" disabled={!!busy}
                                onClick={() => { setActionError(null); setApproving(g); }}>승인</button>
                      )}
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </>
        )}
      </section>
      {viewing !== null && <GuideContent key={viewing} admin={admin} version={viewing} onClose={() => setViewing(null)} />}
      <section className="card" aria-labelledby="generate-title" aria-busy={isRunning(run)}>
        {isRunning(run) && <ProgressBar label="가이드 만드는 중" />}
        <div className="section-head">
          <h2 className="section-title" id="generate-title">다시 만들기</h2>
          <button type="button" className="btn btn-primary" disabled={!!busy || isRunning(run)} onClick={generate}>
            {busy === 'generate' ? '시작하는 중…' : isRunning(run) ? '만드는 중…' : '다시 만들기'}
          </button>
        </div>
        <p className="muted small">수집한 글로 새 버전을 검토 전 상태로 만들어요. 승인하기 전에는 초안에 쓰지 않아요.</p>
        {errorOf('generate') && <Notice>{errorText(errorOf('generate'), 'admin')}</Notice>}
        {progress ? (
          <div className="run-status" role="status">
            <p><b>{runStatusLabel(run.status)}</b> · {progress.text}</p>
            {isRunning(run) && progress.total > 0 && (
              <progress className="run-meter" value={progress.done} max={progress.total + 1} aria-label={`가이드 만들기 ${progress.percent}%`} />
            )}
            <p className="access-meta">시작 {formatTime(run.startedAt)}{run.finishedAt ? ` · 끝 ${formatTime(run.finishedAt)}` : ''}</p>
          </div>
        ) : <p className="muted small">아직 만든 적이 없어요.</p>}
      </section>
      <section className="card" aria-labelledby="collect-title" aria-busy={isRunning(collectRun)}>
        {isRunning(collectRun) && <ProgressBar label="수집하는 중" />}
        <div className="section-head">
          <h2 className="section-title" id="collect-title">글 수집</h2>
          <button type="button" className="btn btn-secondary" disabled={!!busy || isRunning(collectRun)}
                  onClick={() => { setActionError(null); setConfirmCollect(true); }}>
            {isRunning(collectRun) ? '수집하는 중…' : '수집 실행'}
          </button>
        </div>
        <p className="muted small">블로그 공개 글 중 새 글만 가져와요. 글 사이를 천천히 읽어 오래 걸릴 수 있어요.</p>
        <p role="status">마지막 결과: {collectRunText(collectRun)}{collectRun ? ` (${formatTime(collectRun.startedAt)})` : ''}</p>
      </section>
      <Link to="/" className="back-link">← 리뷰 목록</Link>
      {approving && (
        <Modal
          title="가이드 승인"
          busy={busy === 'approve'}
          onClose={() => setApproving(null)}
          actions={(
            <>
              <button type="button" className="btn btn-secondary" disabled={busy === 'approve'} onClick={() => setApproving(null)}>닫기</button>
              <button type="button" className="btn btn-primary" disabled={busy === 'approve'} onClick={approve}>{busy === 'approve' ? '승인하는 중…' : '승인'}</button>
            </>
          )}
        >
          <p>{approving.version}번째 버전을 승인할까요? 다음 초안부터 이 가이드로 써요.</p>
          {approved && <p>지금 쓰는 {approved.version}번째 버전은 지난 승인이 되고, 나중에 다시 승인할 수 있어요.</p>}
          {errorOf('approve') && <Notice>{errorText(errorOf('approve'), 'admin')}</Notice>}
        </Modal>
      )}
      {confirmCollect && (
        <Modal
          title="글 수집"
          busy={busy === 'collect'}
          onClose={() => setConfirmCollect(false)}
          actions={(
            <>
              <button type="button" className="btn btn-secondary" disabled={busy === 'collect'} onClick={() => setConfirmCollect(false)}>닫기</button>
              <button type="button" className="btn btn-primary" disabled={busy === 'collect'} onClick={collect}>{busy === 'collect' ? '시작하는 중…' : '수집 실행'}</button>
            </>
          )}
        >
          <p>블로그 공개 글을 수집할까요? 이미 받은 글은 건너뛰고 새 글만 받아요.</p>
          {errorOf('collect') && <Notice>{errorText(errorOf('collect'), 'admin')}</Notice>}
        </Modal>
      )}
    </div>
  );
}

export function AdminStyleGuide({ api, isAdmin }) {
  if (!isAdmin) return <AdminOnly title="말투 가이드" />;
  return <StyleGuidePanel api={api} />;
}
