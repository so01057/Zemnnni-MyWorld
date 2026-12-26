/**
 * @작성자 : zemnnni
 * @파일명 : GifticonViewer
 * @작성일 : 2026-12-26
 * @설명 : 기프티콘 크게 보기. 바코드를 찍을 수 있게 테마와 상관없이 밝은 바탕에 원본을 화면 폭에 맞춰 보인다. 긴 그림은 세로로 내려 본다.
 *        쓴 것은 썸네일을 흐리게 보이고 원본은 "그림 보기"를 눌러야 받는다. 원본은 닫을 때 놓는다. 닫은 뒤의 포커스는 연 쪽(GifticonView)이 돌려준다.
 *        앱의 포인트 색을 물려받도록 .app-layout 안에 그린다.
 *
 * Props:
 *   gifticon                지금 상태의 한 줄
 *   notice                  안내({ warn, text } 또는 null)
 *   store, imageUrl(gifticon, kind), imageKey(gifticon, kind)
 *   onUse(), onRestore(), onRemove()  끝나면 풀리는 Promise. 결과 안내와 닫기는 부모가 한다
 *   onSave(edits)           손댄 칸만 받는다. 실패했으면 까닭(글)을 돌려준다
 *   onDownloadFailed(), onClose()
 */
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Dialog, closeUnlessBusy, trapTabIn, useModalEscape, useModalLayer } from '@myworld/ui-common';
import AlbumWarning from './AlbumWarning.jsx';
import { focusLost } from './eventFocus.js';
import { expiryOf, gifticonFileName, titleOf, usedText } from './gifticon.js';
import GifticonEdit from './GifticonEdit.jsx';
import { useBackClose } from './useBackClose.js';
import { useDownload } from './useDownload.js';
import { useStoredImage } from './useImageStore.js';
import ViewerMenu from './ViewerMenu.jsx';
import { dayKeyOf } from './weekLayout.js';

const CONFIRMS = {
  use: { title: '사용 완료로 표시할까요?', body: '캘린더 멤버 모두에게 흐리게 보여요. 잘못 눌렀으면 취소할 수 있어요.', button: 'btn-primary', text: '사용 완료', busyText: '표시하는 중…' },
  remove: { title: '기프티콘을 지울까요?', body: '캘린더 멤버 모두에게서 사라지고 되돌릴 수 없어요.', button: 'btn-danger', text: '지우기', busyText: '지우는 중…' },
};

function Confirm({ kind, busy, onConfirm, onClose }) {
  const { title, body, button, text, busyText } = CONFIRMS[kind];
  const close = closeUnlessBusy(onClose, busy);
  /* 크게 보기 위에 떠 있으므로 뒤로 가기는 이 창만 닫는다 */
  useBackClose(() => {
    if (busy) return false;
    onClose();
    return true;
  });
  return (
    <Dialog
      title={title} describedBy="gifticon-confirm-body" busy={busy} onClose={onClose}
      actions={(
        <>
          <button type="button" className="btn-secondary" aria-disabled={busy} onClick={() => close?.()}>취소</button>
          <button type="button" className={button} aria-disabled={busy} aria-busy={busy} onClick={onConfirm}>{busy ? busyText : text}</button>
        </>
      )}
    >
      <p id="gifticon-confirm-body" className="album-delete-body">{body}</p>
    </Dialog>
  );
}

function Picture({ gifticon, sharp, store, imageUrl, imageKey }) {
  const originalKey = imageKey(gifticon, 'original');
  const thumbnail = useStoredImage(store, imageKey(gifticon, 'thumbnail'), imageUrl(gifticon, 'thumbnail'), true);
  const original = useStoredImage(store, originalKey, imageUrl(gifticon, 'original'), sharp);
  const [broken, setBroken] = useState(false);
  useEffect(() => () => store.release(originalKey), [store, originalKey]);
  /* 누른 "다시 시도"는 받는 중이 되면 사라지므로 그림 자리로 옮긴다 */
  const retry = (e) => {
    e.currentTarget.closest('.gifticon-viewer-stage').focus();
    store.retryFailed();
  };
  const failed = sharp && (broken || original.status === 'failed');
  const showOriginal = sharp && original.src && !broken;
  return (
    <div className={`gifticon-viewer-picture${sharp ? '' : ' blurred'}`} style={{ aspectRatio: `${gifticon.width} / ${gifticon.height}` }}>
      {thumbnail.src && !showOriginal && !failed && <img className="gifticon-viewer-thumb" src={thumbnail.src} alt="" draggable={false} />}
      {showOriginal && <img className="gifticon-viewer-original" src={original.src} alt={`${titleOf(gifticon)} 그림`} onError={() => setBroken(true)} />}
      {sharp && original.status === 'loading' && <span className="photo-viewer-loading" role="status">그림 받는 중…</span>}
      {failed && (
        <div className="gifticon-viewer-failed">
          <AlbumWarning className="photo-viewer-warning">그림을 불러오지 못했어요.</AlbumWarning>
          {!broken && <button type="button" className="btn-secondary" onClick={retry}>다시 시도</button>}
        </div>
      )}
      {!sharp && <span className="gifticon-used-mark" aria-hidden="true">사용 완료</span>}
    </div>
  );
}

export default function GifticonViewer({ gifticon, notice, accessToken, store, imageUrl, imageKey, onUse, onRestore, onRemove, onSave, onDownloadFailed, onClose }) {
  const overlayRef = useRef(null);
  const closeRef = useRef(null);
  const [asking, setAsking] = useState(null); /* 'use' | 'remove' | 'edit' */
  const [busy, setBusy] = useState(null); /* 'use' | 'remove' | 'restore' */
  const [revealed, setRevealed] = useState(false);
  const [downloading, download] = useDownload(accessToken);
  const used = gifticon.usedYn === 'Y';
  const expiry = expiryOf(gifticon, dayKeyOf(new Date()));

  useModalLayer(overlayRef);
  useModalEscape(overlayRef, () => onClose, { capture: false, skipIf: (e) => e.defaultPrevented });
  useBackClose(onClose);
  useEffect(() => { closeRef.current?.focus(); }, []);
  /* 상태가 바뀌면 다시 가린다 */
  useEffect(() => { setRevealed(false); }, [used]);
  /* 누른 단추는 상태가 바뀌면 사라진다. 바로 "사용 완료 취소"로 옮기면 Enter를 한 번 더 눌러 되돌리기 쉬워 닫기로 보낸다 */
  useLayoutEffect(() => {
    if (!asking && focusLost(document.activeElement, document.body)) closeRef.current?.focus();
  }, [asking, used]);

  const run = async (kind, action) => {
    if (busy) return;
    setBusy(kind);
    await action();
    setBusy(null);
    setAsking(null);
  };
  const save = async (edits) => {
    const message = await onSave(edits);
    if (!message) setAsking(null);
    return message;
  };
  const downloadOriginal = async () => {
    if (!await download(imageUrl(gifticon, 'original'), (type) => gifticonFileName(gifticon, type))) onDownloadFailed();
  };

  return (
    <>
      {createPortal(
        <div className="photo-viewer gifticon-viewer" ref={overlayRef} role="dialog" aria-modal="true" aria-label="기프티콘 크게 보기" onKeyDown={(e) => trapTabIn(overlayRef.current, e)}>
          <div className="photo-viewer-header">
            <button type="button" className="photo-viewer-btn" ref={closeRef} aria-label="닫기" onClick={onClose}>✕</button>
            <div className="photo-viewer-caption">
              <p className="gifticon-viewer-title">{titleOf(gifticon)}</p>
              <p>
                {expiry && <span className={`gifticon-expiry ${expiry.state}`}>{expiry.state === 'past' ? `${expiry.text} (${expiry.until})` : expiry.text}</span>}
                {expiry && ' · '}{gifticon.uploaderName}님이 올림
              </p>
            </div>
            <ViewerMenu
              label="기프티콘 메뉴"
              items={[
                { label: '이름·만료일 고치기', onPick: () => setAsking('edit') },
                { label: downloading ? '내려받는 중…' : '원본 내려받기', disabled: downloading, onPick: downloadOriginal },
                { label: '지우기', danger: true, onPick: () => setAsking('remove') },
              ]}
            />
          </div>
          {/* 긴 그림을 키보드로도 내려 볼 수 있게 포커스를 받는다 */}
          <div className="gifticon-viewer-stage" tabIndex={0} role="group" aria-label="기프티콘 그림">
            <Picture key={gifticon.id} gifticon={gifticon} sharp={!used || revealed} store={store} imageUrl={imageUrl} imageKey={imageKey} />
          </div>
          <div className="gifticon-viewer-footer">
            <p className="gifticon-viewer-message" role="status">{notice?.warn ? '' : notice?.text ?? ''}</p>
            {notice?.warn && <AlbumWarning className="photo-viewer-warning">{notice.text}</AlbumWarning>}
            {used ? (
              <>
                <p className="gifticon-viewer-used"><strong>사용 완료</strong> · {usedText(gifticon)}</p>
                <div className="gifticon-viewer-actions">
                  <button key="reveal" type="button" className="btn-secondary" onClick={() => setRevealed(!revealed)}>{revealed ? '그림 가리기' : '그림 보기'}</button>
                  <button key="restore" type="button" className="btn-secondary" aria-disabled={busy !== null} aria-busy={busy === 'restore'} onClick={() => run('restore', onRestore)}>{busy === 'restore' ? '취소하는 중…' : '사용 완료 취소'}</button>
                </div>
              </>
            ) : (
              <button key="use" type="button" className="btn-primary gifticon-viewer-use" onClick={() => setAsking('use')}>사용 완료</button>
            )}
          </div>
        </div>,
        document.querySelector('.app-layout'),
      )}
      {asking === 'edit' && <GifticonEdit gifticon={gifticon} onSave={save} onClose={() => setAsking(null)} />}
      {(asking === 'use' || asking === 'remove') && (
        <Confirm kind={asking} busy={busy !== null} onConfirm={() => run(asking, asking === 'use' ? onUse : onRemove)} onClose={() => setAsking(null)} />
      )}
    </>
  );
}
