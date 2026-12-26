import { useState, useEffect, useLayoutEffect, useCallback, useId, useRef } from 'react';
import { createPortal } from 'react-dom';
import { focusableIn, createBackdropPress, handleModalEscape, holdFocusOnDialog, inertSiblings, needsFocusAfterBusy, returnFocusTarget, trapTabIndex } from './modalFocus.js';
import { hostToastIn } from './toastElement.js';
import './themeTokens.css';
import './iconUploader.css';

const MAX_FILE_SIZE = 5 * 1024 * 1024; /* 5MB - 백엔드 UserAppIconService 검증값과 동일 */
const ALLOWED_TYPES = ['image/png', 'image/jpeg', 'image/webp'];
const BTN = 'myworld-icon-uploader-btn';

/**
 * @파일명 : IconUploader
 * @설명 : 앱별 커스텀 PWA 아이콘 업로드 모달 - 기본은 로그인한 본인 아이콘(사용자별),
 *         apiUrl을 넘기면 그 엔드포인트를 그대로 쓴다(예: admin의 앱 전역 기본 아이콘 설정)
 *
 * Props:
 *   gatewayUrl   — API 게이트웨이 base URL
 *   accessToken  — Bearer 토큰
 *   appKey       — 'invest' | 'portfolio' 등 앱 식별 키
 *   apiUrl       — (선택) 기본 "/api/v1/users/me/icon?app=" 대신 사용할 전체 API 경로
 *   title        — (선택) 모달 제목 - 기본 "앱 아이콘 설정"
 *   onClose      — 닫기 핸들러
 *   onUploaded   — (선택) 업로드/삭제 성공 시 최신 아이콘 정보로 호출 - 헤더 로고처럼
 *                  이 모달 바깥의 다른 곳에도 즉시 반영하고 싶을 때 사용
 *
 * 바탕·카드·버튼 스타일은 iconUploader.css가 갖는다(앱 CSS 불필요). 대화상자 동작은 WithdrawalDialog와 같다:
 * document.body에 포털로 그리고 열린 동안 뒤 화면을 inert·aria-hidden으로 막는다. Tab은 안에서 돌고,
 * Escape·바탕 누름·✕로 닫으며, 닫으면 연 자리로 포커스가 돌아간다. 업로드·삭제 중에는 닫히지 않고(✕도 disabled),
 * 시작 직전 포커스를 대화상자 자체로 옮겨 두었다가 끝나면 이미지 선택 버튼으로 보낸다.
 */
export default function IconUploader({ gatewayUrl, accessToken, appKey, apiUrl, title = '앱 아이콘 설정', onClose, onUploaded }) {
  const [current, setCurrent] = useState(null);
  const [loading, setLoading] = useState(true);
  const [file, setFile] = useState(null);
  const [preview, setPreview] = useState(null);
  const [uploading, setUploading] = useState(false);
  const [backdropPress] = useState(createBackdropPress);
  const [error, setError] = useState('');
  const titleId = useId();
  const backdropRef = useRef(null);
  const dialogRef = useRef(null);
  const pickRef = useRef(null);
  const fileRef = useRef(null);
  /* 처리 중 포커스를 대화상자 자체에 맡겨 두었는지. 끝나면 이미지 선택 버튼으로 보낸다 */
  const heldRef = useRef(false);
  /* 첫 렌더 때 포커스를 가진 요소가 이 창을 연 자리다. 더보기 메뉴와 함께 사라질 수 있어 조상까지 잡아 둔다 */
  const [openerChain] = useState(() => {
    const chain = [];
    for (let el = document.activeElement; el && el !== document.body; el = el.parentElement) chain.push(el);
    return chain;
  });

  const authHeader = { Authorization: `Bearer ${accessToken}` };
  const iconApi = apiUrl ?? `${gatewayUrl}/api/v1/users/me/icon?app=${encodeURIComponent(appKey)}`;

  const fetchIcon = useCallback(async () => {
    setLoading(true);
    try {
      const res = await fetch(iconApi, { headers: authHeader });
      if (res.ok) {
        const json = await res.json();
        if (res.ok) setCurrent(json.data);
      }
    } catch {
      /* 통신 오류 시 조회 실패 - 업로드는 계속 시도 가능 */
    } finally {
      setLoading(false);
    }
  }, [iconApi, accessToken]);

  useEffect(() => { fetchIcon(); }, [fetchIcon]);

  useEffect(() => {
    return () => { if (preview) URL.revokeObjectURL(preview); };
  }, [preview]);

  useLayoutEffect(() => {
    const backdrop = backdropRef.current;
    if (!backdrop) return undefined;
    const releaseToast = hostToastIn(dialogRef.current);
    const releaseInert = inertSiblings([...document.body.children], backdrop);
    return () => {
      releaseToast();
      releaseInert();
    };
  }, []);

  useEffect(() => {
    dialogRef.current?.focus();
    return () => {
      const target = returnFocusTarget(openerChain);
      if (target instanceof HTMLElement) target.focus();
    };
  }, [openerChain]);

  useEffect(() => {
    /* capture 단계에서 먼저 받아 전파를 멈춘다: 뒤 더보기 메뉴의 Escape가 같이 돌면 연 자리가 사라져 포커스가 body로 빠진다.
       처리 중에는 닫지 않지만 뒤 화면으로도 넘기지 않는다 */
    const onKey = (e) => { handleModalEscape(e, uploading ? null : onClose); };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [onClose, uploading]);

  /* 처리 중 대화상자 자체에 맡겨 둔 포커스나, 누른 버튼이 사라져 body로 빠진 포커스를 끝난 뒤 이미지 선택 버튼으로 되돌린다 */
  useEffect(() => {
    const dialog = dialogRef.current;
    if (uploading || !dialog) return;
    const held = heldRef.current;
    heldRef.current = false;
    if (!needsFocusAfterBusy(dialog, document.activeElement, held)) return;
    (pickRef.current ?? dialog).focus();
  }, [uploading, loading]);

  /* 처리 시작 직전: 곧 disabled가 될 버튼(이미지 선택·적용하기·되돌리기·✕)에서 포커스가 body로 빠지지 않게 대화상자로 옮긴다 */
  const startBusy = () => {
    if (holdFocusOnDialog(dialogRef.current, document.activeElement)) heldRef.current = true;
    setUploading(true);
  };

  const trapTab = (e) => {
    const dialog = dialogRef.current;
    if (e.key !== 'Tab' || !dialog) return;
    const items = focusableIn(dialog);
    if (items.length === 0) { e.preventDefault(); dialog.focus(); return; }
    const next = trapTabIndex(items.length, items.indexOf(document.activeElement), e.shiftKey);
    if (next < 0) return;
    e.preventDefault();
    items[next].focus();
  };

  const handleFileChange = (e) => {
    const picked = e.target.files?.[0];
    if (!picked) return;
    setError('');

    if (!ALLOWED_TYPES.includes(picked.type)) {
      setError('PNG, JPEG, WEBP 형식의 이미지만 업로드할 수 있습니다.');
      return;
    }
    if (picked.size > MAX_FILE_SIZE) {
      setError('이미지 파일은 5MB를 초과할 수 없습니다.');
      return;
    }

    if (preview) URL.revokeObjectURL(preview);
    setFile(picked);
    setPreview(URL.createObjectURL(picked));
  };

  const handleUpload = async () => {
    if (!file || uploading) return;
    startBusy();
    setError('');
    try {
      const formData = new FormData();
      formData.append('file', file);
      /* multipart 요청은 Content-Type을 직접 지정하지 않아야 브라우저가 boundary를 자동으로 채워준다 */
      const res = await fetch(iconApi, { method: 'POST', headers: authHeader, body: formData });
      const json = await res.json();
      if (res.ok) {
        setCurrent(json.data);
        onUploaded?.(json.data);
        setFile(null);
        if (preview) URL.revokeObjectURL(preview);
        setPreview(null);
      } else {
        setError(json.detail || '업로드에 실패했습니다.');
      }
    } catch {
      setError('업로드 중 통신 오류가 발생했습니다.');
    } finally {
      setUploading(false);
    }
  };

  const handleDelete = async () => {
    if (uploading) return;
    startBusy();
    setError('');
    try {
      const res = await fetch(iconApi, { method: 'DELETE', headers: authHeader });
      if (res.ok) {
        const cleared = { appKey, uploaded: false };
        setCurrent(cleared);
        onUploaded?.(cleared);
      } else {
        setError('삭제에 실패했습니다.');
      }
    } catch {
      setError('삭제 중 통신 오류가 발생했습니다.');
    } finally {
      setUploading(false);
    }
  };

  return createPortal(
    <div className="myworld-icon-uploader-backdrop" data-modal-layer ref={backdropRef} onMouseDown={backdropPress.onMouseDown} onMouseUp={backdropPress.onMouseUp} onClick={(e) => backdropPress.onClick(e, uploading ? null : onClose)}>
      <div className="myworld-icon-uploader-dialog" role="dialog" aria-modal="true" aria-labelledby={titleId}
           tabIndex={-1} ref={dialogRef} onKeyDown={trapTab}>
        <div className="myworld-icon-uploader-header">
          <h2 id={titleId} className="myworld-icon-uploader-title">{title}</h2>
          <button type="button" className="myworld-icon-uploader-close" aria-label="닫기" onClick={onClose} disabled={uploading}>✕</button>
        </div>
        <div className="myworld-icon-uploader-body">
          {loading ? (
            <p className="icon-uploader-hint">불러오는 중...</p>
          ) : (
            <>
              <div className="icon-uploader-preview-row">
                <div className="icon-uploader-preview">
                  {preview ? (
                    <img src={preview} alt="선택한 아이콘 미리보기" />
                  ) : current?.uploaded ? (
                    <img src={current.iconUrl192} alt="현재 아이콘" />
                  ) : (
                    <span className="icon-uploader-placeholder">?</span>
                  )}
                </div>
                <div className="icon-uploader-actions">
                  <button type="button" className={`${BTN} ${BTN}-secondary`} ref={pickRef}
                          onClick={() => fileRef.current?.click()} disabled={uploading}>
                    이미지 선택
                  </button>
                  <input type="file" ref={fileRef} accept="image/png,image/jpeg,image/webp" onChange={handleFileChange} hidden />
                  {file && (
                    <button type="button" className={`${BTN} ${BTN}-primary`} onClick={handleUpload} disabled={uploading}>
                      {uploading ? '업로드 중...' : '적용하기'}
                    </button>
                  )}
                  {current?.uploaded && !file && (
                    <button type="button" className={`${BTN} ${BTN}-secondary`} onClick={handleDelete} disabled={uploading}>
                      기본 아이콘으로 되돌리기
                    </button>
                  )}
                </div>
              </div>

              {error && <p className="icon-uploader-error" role="alert"><span className="icon-uploader-error-icon" aria-hidden="true">!</span>{error}</p>}

              <p className="icon-uploader-hint">
                정사각형에 가까운 이미지를 권장합니다(자동으로 가운데 기준 정사각형 크롭). 홈 화면에 새로 설치하면 바로 반영되고,
                이미 설치된 경우 안드로이드는 며칠 내 자동 반영되며 iOS는 홈 화면에서 삭제 후 다시 추가해야 반영됩니다.
              </p>
            </>
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
}
