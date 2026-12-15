import { useState, useEffect, useCallback } from 'react';
import './iconUploader.css';

const MAX_FILE_SIZE = 5 * 1024 * 1024; /* 5MB - 백엔드 UserAppIconService 검증값과 동일 */
const ALLOWED_TYPES = ['image/png', 'image/jpeg', 'image/webp'];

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
 */
export default function IconUploader({ gatewayUrl, accessToken, appKey, apiUrl, title = '앱 아이콘 설정', onClose, onUploaded }) {
  const [current, setCurrent] = useState(null);
  const [loading, setLoading] = useState(true);
  const [file, setFile] = useState(null);
  const [preview, setPreview] = useState(null);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState('');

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
    if (!file) return;
    setUploading(true);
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
    setUploading(true);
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

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal icon-uploader" onClick={(e) => e.stopPropagation()}>
        <div className="modal-header">
          <h3>{title}</h3>
          <button type="button" className="btn-icon" onClick={onClose}>✕</button>
        </div>
        <div className="modal-body">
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
                  <label className="btn-secondary icon-uploader-file-label">
                    이미지 선택
                    <input type="file" accept="image/png,image/jpeg,image/webp" onChange={handleFileChange} hidden />
                  </label>
                  {file && (
                    <button type="button" className="btn-primary" onClick={handleUpload} disabled={uploading}>
                      {uploading ? '업로드 중...' : '적용하기'}
                    </button>
                  )}
                  {current?.uploaded && !file && (
                    <button type="button" className="btn-secondary" onClick={handleDelete} disabled={uploading}>
                      기본 아이콘으로 되돌리기
                    </button>
                  )}
                </div>
              </div>

              {error && <p className="icon-uploader-error">{error}</p>}

              <p className="icon-uploader-hint">
                정사각형에 가까운 이미지를 권장합니다(자동으로 가운데 기준 정사각형 크롭). 홈 화면에 새로 설치하면 바로 반영되고,
                이미 설치된 경우 안드로이드는 며칠 내 자동 반영되며 iOS는 홈 화면에서 삭제 후 다시 추가해야 반영됩니다.
              </p>
            </>
          )}
        </div>
      </div>
    </div>
  );
}
