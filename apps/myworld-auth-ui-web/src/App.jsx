/**
 * @작성자 : jaemin.shin
 * @파일명 : App
 * @작성일 : 2026-06-26
 * @설명 : myworld ID 인증 포털 — 로그인 / 회원가입 / OAuth 확인 / OAuth 가입
 */
import { useState, useEffect } from 'react';
import { allowedRedirect, parsePatterns } from './redirect.js';

const AUTH_URL  = import.meta.env.VITE_AUTH_URL  ?? 'http://localhost:8080';
const ADMIN_URL = import.meta.env.VITE_ADMIN_URL ?? 'http://localhost:5176';
/* 토큰을 붙여 돌려보내도 되는 주소. 목록 밖이면 관리자 포털로 보낸다(redirect.js) */
const REDIRECT_ALLOWED = parsePatterns(import.meta.env.VITE_REDIRECT_ALLOWED ?? 'http://localhost:*,http://127.0.0.1:*');
const safeRedirect = (uri) => allowedRedirect(uri, REDIRECT_ALLOWED);

const PROVIDER_LABEL = { KAKAO: '카카오', GOOGLE: '구글' };

/* fetch 자체가 실패하면(서버 다운, 네트워크 끊김) 브라우저의 영어 문구 "Failed to fetch"가 그대로 보였다 */
const NETWORK_ERROR = '서버에 연결할 수 없습니다. 네트워크를 확인하고 잠시 후 다시 시도해 주세요.';
const messageOf = (err, fallback) => (err instanceof TypeError ? NETWORK_ERROR : err.message || fallback);

export default function App() {
  const urlParams   = new URLSearchParams(window.location.search);
  const redirectUri = urlParams.get('redirect_uri');
  const oauthPending = urlParams.get('oauth_pending');

  const [view, setView]               = useState('checking'); /* checking | login | register | oauth-confirm | oauth-register */
  const [pendingInfo, setPendingInfo] = useState(null);       /* { status, provider, email, nickname } */
  const [pendingToken, setPendingToken] = useState('');
  const [inputLoginId, setInputLoginId]   = useState('');
  const [inputPassword, setInputPassword] = useState('');
  const [inputNickname, setInputNickname] = useState('');
  const [error, setError]             = useState('');
  const [submitting, setSubmitting]   = useState(false);

  const storedRedirect = () => safeRedirect(sessionStorage.getItem('oauth_redirect_uri')) || safeRedirect(redirectUri) || ADMIN_URL;

  const goToService = (token) => {
    const target = storedRedirect();
    sessionStorage.removeItem('oauth_redirect_uri');
    const glue = target.includes('?') ? '&' : '?';
    window.location.href = `${target}${glue}accessToken=${token}`;
  };

  /* ── 초기화: oauth_pending 있으면 pending 조회, 없으면 silent 체크 ── */
  useEffect(() => {
    if (oauthPending) {
      setPendingToken(oauthPending);
      fetch(`${AUTH_URL}/api/v1/auth/oauth/pending/${oauthPending}`)
        .then(r => r.ok ? r.json() : null)
        .then(json => {
          if (json) {
            setPendingInfo(json.data);
            setInputNickname(json.data.nickname || '');
            setView(json.data.status === 'existing' ? 'oauth-confirm' : 'oauth-register');
          } else {
            setError('인증 세션이 만료되었습니다. 다시 시도해 주세요.');
            setView('login');
          }
        })
        .catch(() => { setError('서버 연결에 실패했습니다.'); setView('login'); });
      window.history.replaceState({}, '', window.location.pathname + (redirectUri ? `?redirect_uri=${encodeURIComponent(redirectUri)}` : ''));
      return;
    }

    /* 기존 세션 확인 */
    fetch(`${AUTH_URL}/api/v1/auth/silent`, { method: 'POST', credentials: 'include' })
      .then(r => r.ok ? r.json() : null)
      .then(json => {
        if (json?.data?.accessToken) {
          goToService(json.data.accessToken);
          return;
        }
        setView('login');
      })
      .catch(() => setView('login'));
    // 첫 진입 때 한 번만(URL 파라미터·SSO 쿠키 확인)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  /* ── OAuth 버튼 클릭 ── */
  const handleOAuthLogin = (provider) => {
    if (safeRedirect(redirectUri)) sessionStorage.setItem('oauth_redirect_uri', redirectUri);
    window.location.href = `${AUTH_URL}/oauth2/authorization/${provider}`;
  };

  /* ── 일반 로그인 ── */
  const handleLogin = async (e) => {
    e.preventDefault();
    setError('');
    if (!inputLoginId.trim() || !inputPassword) { setError('아이디와 비밀번호를 입력해 주세요.'); return; }
    setSubmitting(true);
    try {
      const res  = await fetch(`${AUTH_URL}/api/v1/auth/login`, {
        method: 'POST', credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ loginId: inputLoginId.trim(), password: inputPassword })
      });
      if (res.status === 401) throw new Error('아이디 또는 비밀번호가 올바르지 않습니다.');
      if (!res.ok) throw new Error('로그인 서버에 접속할 수 없습니다.');
      const json = await res.json();
      if (res.ok) goToService(json.data.accessToken);
      else throw new Error(json.detail || '로그인에 실패했습니다.');
    } catch (err) { setError(messageOf(err, '요청에 실패했습니다.')); }
    setSubmitting(false);
  };

  /* ── 일반 회원가입 ── */
  const handleRegister = async (e) => {
    e.preventDefault();
    setError('');
    if (!inputLoginId.trim() || !inputPassword || !inputNickname.trim()) {
      setError('모든 항목을 입력해 주세요.'); return;
    }
    setSubmitting(true);
    try {
      const regRes = await fetch(`${AUTH_URL}/api/v1/users`, {
        method: 'POST', credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ loginId: inputLoginId.trim(), password: inputPassword, nickname: inputNickname.trim() })
      });
      if (!regRes.ok) throw new Error('가입 도중 서버 오류가 발생했습니다.');
      const regJson = await regRes.json();
      if (!regRes.ok) throw new Error(regJson.detail || '가입에 실패했습니다.');

      const loginRes = await fetch(`${AUTH_URL}/api/v1/auth/login`, {
        method: 'POST', credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ loginId: inputLoginId.trim(), password: inputPassword })
      });
      const loginJson = await loginRes.json();
      if (loginRes.ok) goToService(loginJson.data.accessToken);
    } catch (err) { setError(messageOf(err, '요청에 실패했습니다.')); }
    setSubmitting(false);
  };

  /* ── OAuth 기존 계정 로그인 확인 ── */
  const handleOAuthConfirm = async () => {
    setError('');
    setSubmitting(true);
    try {
      const res  = await fetch(`${AUTH_URL}/api/v1/auth/oauth/confirm/${pendingToken}`, { method: 'POST' });
      const json = await res.json();
      if (res.ok) goToService(json.data.accessToken);
      else throw new Error(json.detail || '로그인에 실패했습니다.');
    } catch (err) { setError(messageOf(err, '요청에 실패했습니다.')); }
    setSubmitting(false);
  };

  /* ── OAuth 신규 계정 가입 ── */
  const handleOAuthRegister = async (e) => {
    e.preventDefault();
    setError('');
    if (!inputNickname.trim()) { setError('닉네임을 입력해 주세요.'); return; }
    setSubmitting(true);
    try {
      const res  = await fetch(`${AUTH_URL}/api/v1/auth/oauth/register`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token: pendingToken, nickname: inputNickname.trim() })
      });
      const json = await res.json();
      if (res.ok) goToService(json.data.accessToken);
      else throw new Error(json.detail || '가입에 실패했습니다.');
    } catch (err) { setError(messageOf(err, '요청에 실패했습니다.')); }
    setSubmitting(false);
  };

  /* ── 공통 스타일 ── */
  const card  = { width: '100%', maxWidth: '420px', backgroundColor: '#fff', borderRadius: '24px', padding: '40px', boxShadow: '0 4px 24px rgba(0,0,0,0.06)', border: '1px solid #E5E8EB' };
  const inp   = { width: '100%', padding: '13px 16px', borderRadius: '12px', border: '1.5px solid #E5E8EB', fontSize: '0.95rem', outline: 'none', boxSizing: 'border-box' };
  const lbl   = { display: 'block', fontSize: '0.8rem', fontWeight: 600, color: '#4E5968', marginBottom: '7px' };
  const btn   = { width: '100%', padding: '13px', borderRadius: '12px', fontSize: '0.95rem', fontWeight: 600, cursor: 'pointer', border: 'none', background: 'linear-gradient(135deg, #3182F6, #7C3AED)', color: '#fff' };
  const ghost = { background: 'none', border: 'none', color: '#3182F6', fontWeight: 600, fontSize: '0.87rem', cursor: 'pointer', padding: '6px 4px', minHeight: 32 };
  const divider = (
    <div style={{ display: 'flex', alignItems: 'center', gap: '12px', margin: '22px 0', color: '#8B95A1', fontSize: '0.8rem' }}>
      <div style={{ flex: 1, height: '1px', backgroundColor: '#E5E8EB' }} /> 또는 <div style={{ flex: 1, height: '1px', backgroundColor: '#E5E8EB' }} />
    </div>
  );

  const Brand = () => (
    <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '32px' }}>
      <span style={{ width: 32, height: 32, borderRadius: 8, background: 'linear-gradient(135deg,#3182F6,#7C3AED)', display: 'inline-flex', alignItems: 'center', justifyContent: 'center', color: '#fff', fontWeight: 800, fontSize: '0.9rem' }}>W</span>
      <span style={{ fontSize: '1.15rem', fontWeight: 700, letterSpacing: '-0.03em', color: '#191F28' }}>myworld ID</span>
    </div>
  );

  const ErrorMsg = () => error ? <p style={{ color: '#F04438', fontSize: '0.82rem', margin: '10px 0', fontWeight: 500 }}>⚠️ {error}</p> : null;

  if (view === 'checking') return null;

  return (
    <div style={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center', backgroundColor: '#F9FAFB', fontFamily: 'var(--font-sans)', padding: '24px' }}>
      <div style={card}>
        <Brand />

        {/* ── 로그인 ── */}
        {view === 'login' && (
          <form onSubmit={handleLogin}>
            <h1 style={{ fontSize: '1.5rem', fontWeight: 700, marginBottom: '6px', color: '#191F28' }}>로그인</h1>
            <p style={{ color: '#4E5968', fontSize: '0.88rem', marginBottom: '24px' }}>myworld 통합 계정으로 로그인하세요.</p>

            <div style={{ marginBottom: 14 }}><label style={lbl}>아이디</label><input style={inp} autoFocus value={inputLoginId} onChange={e => setInputLoginId(e.target.value)} placeholder="아이디" /></div>
            <div style={{ marginBottom: 8 }}><label style={lbl}>비밀번호</label><input style={inp} type="password" value={inputPassword} onChange={e => setInputPassword(e.target.value)} placeholder="비밀번호" /></div>
            <ErrorMsg />
            <button style={{ ...btn, marginTop: 18, opacity: submitting ? 0.7 : 1 }} disabled={submitting}>{submitting ? '로그인 중...' : '로그인'}</button>

            {divider}

            <button type="button" onClick={() => handleOAuthLogin('google')} style={{ width: '100%', padding: '12px 16px', borderRadius: 12, border: '1.5px solid #E5E8EB', background: '#fff', display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 10, fontSize: '0.9rem', fontWeight: 600, color: '#191F28', cursor: 'pointer', marginBottom: 10 }}>
              <svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M17.64 9.2c0-.637-.057-1.251-.164-1.84H9v3.481h4.844c-.209 1.125-.843 2.078-1.796 2.717v2.258h2.908C16.658 14.015 17.64 11.707 17.64 9.2z" fill="#4285F4"/><path d="M9 18c2.43 0 4.467-.806 5.956-2.184l-2.908-2.258c-.806.54-1.837.86-3.048.86-2.344 0-4.328-1.584-5.036-3.711H.957v2.332A8.997 8.997 0 009 18z" fill="#34A853"/><path d="M3.964 10.707A5.41 5.41 0 013.682 9c0-.593.102-1.17.282-1.707V4.961H.957A8.996 8.996 0 000 9c0 1.452.348 2.827.957 4.039l3.007-2.332z" fill="#FBBC05"/><path d="M9 3.58c1.321 0 2.508.454 3.44 1.345l2.582-2.58C13.463.891 11.426 0 9 0A8.997 8.997 0 00.957 4.961L3.964 7.293C4.672 5.163 6.656 3.58 9 3.58z" fill="#EA4335"/></svg>
              Google로 계속
            </button>

            <button type="button" onClick={() => handleOAuthLogin('kakao')} style={{ width: '100%', padding: '12px 16px', borderRadius: 12, border: 'none', background: '#FEE500', display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 10, fontSize: '0.9rem', fontWeight: 600, color: '#191919', cursor: 'pointer' }}>
              <svg width="18" height="17" viewBox="0 0 18 17" fill="none"><path fillRule="evenodd" clipRule="evenodd" d="M9 0C4.029 0 0 3.073 0 6.864c0 2.427 1.607 4.557 4.032 5.777L3.01 16.47a.265.265 0 00.386.288L8.13 13.7c.287.02.578.03.87.03 4.971 0 9-3.073 9-6.866C18 3.073 13.971 0 9 0z" fill="#191919"/></svg>
              카카오로 계속
            </button>

            <p style={{ textAlign: 'center', marginTop: 22, fontSize: '0.87rem', color: '#4E5968' }}>
              계정이 없으신가요?{' '}<button type="button" style={ghost} onClick={() => { setView('register'); setError(''); }}>회원가입</button>
            </p>
            {redirectUri && <p style={{ textAlign: 'center', marginTop: 8 }}><button type="button" style={{ ...ghost, color: '#8B95A1', fontSize: '0.82rem' }} onClick={() => window.location.href = redirectUri}>돌아가기</button></p>}
          </form>
        )}

        {/* ── 회원가입 ── */}
        {view === 'register' && (
          <form onSubmit={handleRegister}>
            <h1 style={{ fontSize: '1.5rem', fontWeight: 700, marginBottom: '6px', color: '#191F28' }}>회원가입</h1>
            <p style={{ color: '#4E5968', fontSize: '0.88rem', marginBottom: '24px' }}>myworld 통합 계정을 만드세요.</p>

            <div style={{ marginBottom: 14 }}><label style={lbl}>아이디</label><input style={inp} autoFocus value={inputLoginId} onChange={e => setInputLoginId(e.target.value)} placeholder="아이디" /></div>
            <div style={{ marginBottom: 14 }}><label style={lbl}>비밀번호</label><input style={inp} type="password" value={inputPassword} onChange={e => setInputPassword(e.target.value)} placeholder="비밀번호" /></div>
            <div style={{ marginBottom: 8 }}><label style={lbl}>닉네임</label><input style={inp} value={inputNickname} onChange={e => setInputNickname(e.target.value)} placeholder="표시 이름" /></div>
            <ErrorMsg />
            <button style={{ ...btn, marginTop: 18, opacity: submitting ? 0.7 : 1 }} disabled={submitting}>{submitting ? '가입 중...' : '가입 완료'}</button>

            <p style={{ textAlign: 'center', marginTop: 20, fontSize: '0.87rem', color: '#4E5968' }}>
              이미 계정이 있으신가요?{' '}<button type="button" style={ghost} onClick={() => { setView('login'); setError(''); setInputPassword(''); setInputNickname(''); }}>로그인</button>
            </p>
          </form>
        )}

        {/* ── OAuth 기존 계정 확인 ── */}
        {view === 'oauth-confirm' && pendingInfo && (
          <div>
            <div style={{ width: 56, height: 56, borderRadius: '50%', background: 'linear-gradient(135deg,#3182F6,#7C3AED)', display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: '1.5rem', marginBottom: 20 }}>
              {pendingInfo.provider === 'KAKAO' ? '💬' : '🔵'}
            </div>
            <h1 style={{ fontSize: '1.35rem', fontWeight: 700, marginBottom: '8px', color: '#191F28' }}>연동된 계정이 있어요</h1>
            <p style={{ color: '#4E5968', fontSize: '0.9rem', lineHeight: 1.6, marginBottom: '24px' }}>
              <strong>{PROVIDER_LABEL[pendingInfo.provider] ?? pendingInfo.provider}</strong> 계정이 아래 myworld 통합 계정과 연결되어 있습니다.
            </p>

            <div style={{ background: '#F9FAFB', border: '1.5px solid #E5E8EB', borderRadius: 12, padding: '16px 18px', marginBottom: 24 }}>
              <div style={{ fontSize: '0.78rem', color: '#8B95A1', marginBottom: 4 }}>연결된 계정</div>
              <div style={{ fontWeight: 700, fontSize: '1rem', color: '#191F28' }}>{pendingInfo.email || '(이메일 없음)'}</div>
            </div>

            <ErrorMsg />

            <button style={{ ...btn, opacity: submitting ? 0.7 : 1 }} disabled={submitting} onClick={handleOAuthConfirm}>
              {submitting ? '로그인 중...' : '이 계정으로 로그인'}
            </button>

            <p style={{ textAlign: 'center', marginTop: 16, fontSize: '0.85rem', color: '#4E5968' }}>
              본인 계정이 아닌가요?{' '}
              <button type="button" style={ghost} onClick={() => { setView('login'); setError(''); setPendingToken(''); }}>다른 방법으로 로그인</button>
            </p>
          </div>
        )}

        {/* ── OAuth 신규 가입 ── */}
        {view === 'oauth-register' && pendingInfo && (
          <form onSubmit={handleOAuthRegister}>
            <div style={{ width: 56, height: 56, borderRadius: '50%', background: '#FEE500', display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: '1.5rem', marginBottom: 20 }}>
              {pendingInfo.provider === 'KAKAO' ? '💬' : '🔵'}
            </div>
            <h1 style={{ fontSize: '1.35rem', fontWeight: 700, marginBottom: '8px', color: '#191F28' }}>
              {PROVIDER_LABEL[pendingInfo.provider] ?? pendingInfo.provider}으로 가입
            </h1>
            <p style={{ color: '#4E5968', fontSize: '0.88rem', marginBottom: '24px', lineHeight: 1.6 }}>
              처음 오셨군요! myworld 통합 계정을 만들어 드릴게요.
              {pendingInfo.email && <><br /><span style={{ fontSize: '0.82rem', color: '#8B95A1' }}>{pendingInfo.email}</span></>}
            </p>

            <div style={{ marginBottom: 8 }}>
              <label style={lbl}>닉네임</label>
              <input style={inp} autoFocus value={inputNickname} onChange={e => setInputNickname(e.target.value)} placeholder="표시 이름을 입력해 주세요" />
            </div>
            <ErrorMsg />
            <button style={{ ...btn, marginTop: 18, opacity: submitting ? 0.7 : 1 }} disabled={submitting} type="submit">
              {submitting ? '가입 중...' : '가입 완료'}
            </button>

            <p style={{ textAlign: 'center', marginTop: 16, fontSize: '0.85rem', color: '#4E5968' }}>
              <button type="button" style={{ ...ghost, color: '#8B95A1' }} onClick={() => { setView('login'); setError(''); }}>취소</button>
            </p>
          </form>
        )}
      </div>
    </div>
  );
}
