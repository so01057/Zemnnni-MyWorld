/**
 * @작성자 : jaemin.shin
 * @파일명 : App
 * @작성일 : 2026-06-26
 * @설명 : myworld ID 인증 포털 — 로그인 / 회원가입 / OAuth 확인 / OAuth 가입
 */
import { useState, useEffect } from 'react';
import { useThemePreference } from '@myworld/ui-common';
import { allowedRedirect, parsePatterns } from './redirect.js';
import { COOKIE_BLOCKED, LoginError, clearOauthRedirect, cookiesBlocked, messageOf, readOauthRedirect, saveOauthRedirect } from './cookieNotice.js';
import { GoogleLogo, KakaoLogo, ProviderAvatar } from './ProviderLogo.jsx';
import { SOCIAL_PROVIDERS, fetchEnabledProviders, oauthErrorMessage, searchWithoutError } from './social.js';

const AUTH_URL  = import.meta.env.VITE_AUTH_URL  ?? 'http://localhost:8080';
const ADMIN_URL = import.meta.env.VITE_ADMIN_URL ?? 'http://localhost:5178';
/* 로그인 뒤 돌려보내도 되는 주소. 목록 밖이면 관리자 포털로 보낸다(redirect.js) */
const REDIRECT_ALLOWED = parsePatterns(import.meta.env.VITE_REDIRECT_ALLOWED ?? 'http://localhost:*,http://127.0.0.1:*');
const safeRedirect = (uri) => allowedRedirect(uri, REDIRECT_ALLOWED);

const PROVIDER_LABEL = { KAKAO: '카카오', GOOGLE: '구글' };
/* 대기 정보의 상태별 화면. existing: 이어진 계정으로 로그인 확인, link: 같은 이메일의 계정에 잇기 확인, 그 밖(new): 가입 */
const PENDING_VIEW = { existing: 'oauth-confirm', link: 'oauth-link' };
/* 소셜 계정의 이메일로 이미 가입된 통합계정이 있을 때의 서버 코드. 문구는 서버 응답(detail)을 그대로 보인다 */
const EMAIL_IN_USE_CODE = 'AUTH044';
/* 소셜 로그인 버튼. 어느 것을 그릴지는 서버가 알려 준 켜진 제공자 목록이 정한다(social.js) */
const SOCIAL_BUTTON = {
  google: { Logo: GoogleLogo, label: 'Google로 계속', className: 'auth-social auth-social--google' },
  kakao:  { Logo: KakaoLogo,  label: '카카오로 계속', className: 'auth-social auth-social--kakao' },
};


export default function App() {
  /* 로그인 전 화면이라 토큰이 없다. 훅은 서버를 부르지 않고 이 기기의 마지막 값(없으면 시스템 설정)으로 칠한다 */
  useThemePreference();

  const urlParams   = new URLSearchParams(window.location.search);
  const redirectUri = urlParams.get('redirect_uri');
  const oauthPending = urlParams.get('oauth_pending');

  const [view, setView]               = useState('checking'); /* checking | login | register | oauth-confirm | oauth-link | oauth-register */
  const [pendingInfo, setPendingInfo] = useState(null);       /* { status, provider, email, nickname } */
  const [pendingToken, setPendingToken] = useState('');
  const [inputLoginId, setInputLoginId]   = useState('');
  const [inputPassword, setInputPassword] = useState('');
  const [inputNickname, setInputNickname] = useState('');
  /* 소셜 로그인이 돌려보내며 주소에 실은 안내 코드로 시작한다. 아는 코드만 문구가 된다(social.js).
     주소는 아래 초기화에서 지우므로 처음 그릴 때의 주소로 정한다(effect가 두 번 돌아도 문구가 남는다) */
  const [error, setError]             = useState(() => (oauthPending ? '' : oauthErrorMessage(window.location.search)));
  const [submitting, setSubmitting]   = useState(false);
  const [providers, setProviders]     = useState(null);       /* 켜진 소셜 제공자. null: 읽는 중, []: 없음 또는 읽기 실패 */

  /* "돌아가기"가 갈 곳. 주소로 받은 값을 그대로 location에 넣으면 바깥 사이트로 보내는 링크가 되고,
     javascript: 주소면 로그인 화면 출처에서 스크립트가 돈다. 허용 목록을 통과한 주소만 쓰고, 아니면 버튼을 그리지 않는다 */
  const backTarget = safeRedirect(redirectUri);

  /* 쿠키가 막혀 있으면 로그인해도 refresh 쿠키가 저장되지 않아 앱이 들어가지 못한다(앱과 끝없이 오가지는 않지만
     누를 때마다 헛걸음이다). 요청을 보내지 않고 처음부터 쿠키 안내를 보인다 */
  const cookieBlocked = cookiesBlocked();
  const stopIfCookieBlocked = () => {
    if (cookieBlocked) setError(COOKIE_BLOCKED);
    return cookieBlocked;
  };

  const storedRedirect = () => safeRedirect(readOauthRedirect()) || safeRedirect(redirectUri) || ADMIN_URL;

  /* 돌려보낼 주소에 토큰을 붙이지 않는다. 주소의 토큰은 화면 서버 접근 로그, 브라우저 기록, 첫 JS·CSS 요청의
     Referer에 남는다. 앱은 돌아온 뒤 refresh 쿠키로 /api/v1/auth/silent를 불러 스스로 토큰을 받는다.
     그래서 여기로 오기 전의 로그인 요청은 모두 credentials: 'include'여야 한다(쿠키가 저장되지 않으면 앱이 들어가지 못한다) */
  const goToService = () => {
    const target = storedRedirect();
    clearOauthRedirect();
    window.location.href = target;
  };

  /* ── 초기화: oauth_pending 있으면 pending 조회, 없으면 silent 체크 ── */
  useEffect(() => {
    /* 켜진 소셜 로그인 목록. 세션 확인과 함께 읽어, 로그인 화면이 뜰 때는 대개 이미 정해져 있다 */
    fetchEnabledProviders(AUTH_URL).then(setProviders);

    if (oauthPending) {
      setPendingToken(oauthPending);
      /* 소셜 로그인 콜백이 이 브라우저에 내린 쿠키가 함께 가야 조회된다(주소의 토큰만으로는 안 된다) */
      fetch(`${AUTH_URL}/api/v1/auth/oauth/pending/${encodeURIComponent(oauthPending)}`, { credentials: 'include' })
        .then(async r => ({ ok: r.ok, json: await r.json().catch(() => null) }))
        .then(({ ok, json }) => {
          if (ok && json?.data) {
            setPendingInfo(json.data);
            setInputNickname(json.data.nickname || '');
            setView(PENDING_VIEW[json.data.status] ?? 'oauth-register');
          } else {
            /* 같은 이메일의 계정이 이미 있으면 서버가 안내 문구를 준다. 그 밖은 만료로 본다 */
            setError(json?.code === EMAIL_IN_USE_CODE && json.detail ? json.detail : '인증 세션이 만료되었습니다. 다시 시도해 주세요.');
            setView('login');
          }
        })
        .catch(() => { setError('서버 연결에 실패했습니다.'); setView('login'); });
      window.history.replaceState({}, '', window.location.pathname + (redirectUri ? `?redirect_uri=${encodeURIComponent(redirectUri)}` : ''));
      return;
    }

    /* 안내 코드는 위에서 읽었다. 새로 고침 때 다시 뜨지 않게 주소에서 error만 지운다 */
    if (urlParams.has('error')) {
      window.history.replaceState({}, '', window.location.pathname + searchWithoutError(window.location.search));
    }

    /* 기존 세션 확인 */
    fetch(`${AUTH_URL}/api/v1/auth/silent`, { method: 'POST', credentials: 'include' })
      .then(r => r.ok ? r.json() : null)
      .then(json => {
        if (json?.data?.accessToken) {
          goToService();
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
    if (stopIfCookieBlocked()) return;
    if (safeRedirect(redirectUri)) saveOauthRedirect(redirectUri);
    window.location.href = `${AUTH_URL}/oauth2/authorization/${provider}`;
  };

  /* ── 일반 로그인 ── */
  const handleLogin = async (e) => {
    e.preventDefault();
    setError('');
    if (stopIfCookieBlocked()) return;
    if (!inputLoginId.trim() || !inputPassword) { setError('아이디와 비밀번호를 입력해 주세요.'); return; }
    setSubmitting(true);
    try {
      const res  = await fetch(`${AUTH_URL}/api/v1/auth/login`, {
        method: 'POST', credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ loginId: inputLoginId.trim(), password: inputPassword })
      });
      if (res.status === 401) throw new LoginError('아이디 또는 비밀번호가 올바르지 않습니다.');
      if (!res.ok) throw new LoginError('로그인 서버에 접속할 수 없습니다.');
      const json = await res.json();
      if (res.ok) goToService();
      else throw new LoginError(json.detail || '로그인에 실패했습니다.');
    } catch (err) { setError(messageOf(err, '요청에 실패했습니다.')); }
    setSubmitting(false);
  };

  /* ── 일반 회원가입 ── */
  const handleRegister = async (e) => {
    e.preventDefault();
    setError('');
    if (stopIfCookieBlocked()) return;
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
      if (!regRes.ok) throw new LoginError('가입 도중 서버 오류가 발생했습니다.');
      const regJson = await regRes.json();
      if (!regRes.ok) throw new LoginError(regJson.detail || '가입에 실패했습니다.');

      const loginRes = await fetch(`${AUTH_URL}/api/v1/auth/login`, {
        method: 'POST', credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ loginId: inputLoginId.trim(), password: inputPassword })
      });
      if (loginRes.ok) goToService();
    } catch (err) { setError(messageOf(err, '요청에 실패했습니다.')); }
    setSubmitting(false);
  };

  /* ── OAuth 기존 계정 로그인 확인, 같은 이메일의 계정에 잇기 확인 ──
     두 화면 모두 사용자가 버튼을 눌렀을 때만 이 요청을 보낸다. 잇기는 서버가 이 요청을 받은 뒤에만 한다 */
  const handleOAuthConfirm = async (fallback = '로그인에 실패했습니다.') => {
    setError('');
    if (stopIfCookieBlocked()) return;
    setSubmitting(true);
    try {
      const res  = await fetch(`${AUTH_URL}/api/v1/auth/oauth/confirm/${encodeURIComponent(pendingToken)}`, { method: 'POST', credentials: 'include' });
      const json = await res.json();
      if (res.ok) goToService();
      else throw new LoginError(json.detail || fallback);
    } catch (err) { setError(messageOf(err, '요청에 실패했습니다.')); }
    setSubmitting(false);
  };

  /* ── OAuth 신규 계정 가입 ── */
  const handleOAuthRegister = async (e) => {
    e.preventDefault();
    setError('');
    if (stopIfCookieBlocked()) return;
    if (!inputNickname.trim()) { setError('닉네임을 입력해 주세요.'); return; }
    setSubmitting(true);
    try {
      const res  = await fetch(`${AUTH_URL}/api/v1/auth/oauth/register`, {
        method: 'POST', credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token: pendingToken, nickname: inputNickname.trim() })
      });
      const json = await res.json();
      if (res.ok) goToService();
      else throw new LoginError(json.detail || '가입에 실패했습니다.');
    } catch (err) { setError(messageOf(err, '요청에 실패했습니다.')); }
    setSubmitting(false);
  };

  /* 구분선과 소셜 버튼은 한 덩어리다. 켜진 제공자가 없으면 구분선도 그리지 않는다.
     목록을 읽는 동안은 같은 크기의 자리를 보이지 않게 잡아 두어, 버튼이 나타날 때 아래 줄이 밀리지 않는다 */
  const socialNames = providers ?? SOCIAL_PROVIDERS;
  const social = socialNames.length > 0 && (
    <div className={providers ? 'auth-social-area' : 'auth-social-area auth-social-area--pending'} aria-hidden={providers ? undefined : true}>
      <div className="auth-divider">
        <div className="auth-divider-line" /> 또는 <div className="auth-divider-line" />
      </div>
      {socialNames.map((name) => {
        const { Logo, label, className } = SOCIAL_BUTTON[name];
        return (
          <button key={name} type="button" disabled={!providers} onClick={() => handleOAuthLogin(name)} className={className}>
            <Logo />
            {label}
          </button>
        );
      })}
    </div>
  );

  const Brand = () => (
    <div className="auth-brand">
      <span className="auth-brand-mark">W</span>
      <span className="auth-brand-name">myworld ID</span>
    </div>
  );

  /* 쿠키가 막혀 있으면 다른 오류가 없을 때도 안내가 보인다 */
  const shownError = error || (cookieBlocked ? COOKIE_BLOCKED : '');
  const ErrorMsg = () => shownError ? <p className="auth-error">⚠️ {shownError}</p> : null;

  if (view === 'checking') return null;

  return (
    <div className="auth-page">
      <div className="auth-card">
        <Brand />

        {/* ── 로그인 ── */}
        {view === 'login' && (
          <form onSubmit={handleLogin}>
            <h1 className="auth-title">로그인</h1>
            <p className="auth-desc">myworld 통합 계정으로 로그인하세요.</p>

            <div className="auth-field"><label className="auth-label">아이디</label><input className="auth-input" autoFocus value={inputLoginId} onChange={e => setInputLoginId(e.target.value)} placeholder="아이디" /></div>
            <div className="auth-field auth-field--last"><label className="auth-label">비밀번호</label><input className="auth-input" type="password" value={inputPassword} onChange={e => setInputPassword(e.target.value)} placeholder="비밀번호" /></div>
            <ErrorMsg />
            <button className="auth-btn auth-btn--spaced" disabled={submitting}>{submitting ? '로그인 중...' : '로그인'}</button>

            {social}

            <p className="auth-foot">
              계정이 없으신가요?{' '}<button type="button" className="auth-ghost" onClick={() => { setView('register'); setError(''); }}>회원가입</button>
            </p>
            {backTarget && <p className="auth-back"><button type="button" className="auth-ghost auth-ghost--muted auth-ghost--small" onClick={() => { window.location.href = backTarget; }}>돌아가기</button></p>}
          </form>
        )}

        {/* ── 회원가입 ── */}
        {view === 'register' && (
          <form onSubmit={handleRegister}>
            <h1 className="auth-title">회원가입</h1>
            <p className="auth-desc">myworld 통합 계정을 만드세요.</p>

            <div className="auth-field"><label className="auth-label">아이디</label><input className="auth-input" autoFocus value={inputLoginId} onChange={e => setInputLoginId(e.target.value)} placeholder="아이디" /></div>
            <div className="auth-field"><label className="auth-label">비밀번호</label><input className="auth-input" type="password" value={inputPassword} onChange={e => setInputPassword(e.target.value)} placeholder="비밀번호" /></div>
            <div className="auth-field auth-field--last"><label className="auth-label">닉네임</label><input className="auth-input" value={inputNickname} onChange={e => setInputNickname(e.target.value)} placeholder="표시 이름" /></div>
            <ErrorMsg />
            <button className="auth-btn auth-btn--spaced" disabled={submitting}>{submitting ? '가입 중...' : '가입 완료'}</button>

            <p className="auth-foot auth-foot--register">
              이미 계정이 있으신가요?{' '}<button type="button" className="auth-ghost" onClick={() => { setView('login'); setError(''); setInputPassword(''); setInputNickname(''); }}>로그인</button>
            </p>
          </form>
        )}

        {/* ── OAuth 기존 계정 확인 ── */}
        {view === 'oauth-confirm' && pendingInfo && (
          <div>
            <ProviderAvatar provider={pendingInfo.provider} />
            <h1 className="auth-title auth-title--sm">연동된 계정이 있어요</h1>
            <p className="auth-desc auth-desc--lg">
              <strong>{PROVIDER_LABEL[pendingInfo.provider] ?? pendingInfo.provider}</strong> 계정이 아래 myworld 통합 계정과 연결되어 있습니다.
            </p>

            <div className="auth-account">
              <div className="auth-account-label">연결된 계정</div>
              {/* 닉네임은 글자 그대로 보인다(React가 텍스트로 넣는다). 길어도 줄이 넘치지 않게 CSS에서 줄인다 */}
              {pendingInfo.nickname && <div className="auth-account-value auth-account-value--clip" title={pendingInfo.nickname}>{pendingInfo.nickname}</div>}
              {pendingInfo.email
                ? <div className={pendingInfo.nickname ? 'auth-account-sub' : 'auth-account-value'}>{pendingInfo.email}</div>
                : !pendingInfo.nickname && <div className="auth-account-value">(이메일 없음)</div>}
            </div>

            <ErrorMsg />

            <button className="auth-btn" disabled={submitting} onClick={() => handleOAuthConfirm()}>
              {submitting ? '로그인 중...' : '이 계정으로 로그인'}
            </button>

            <p className="auth-foot auth-foot--compact">
              본인 계정이 아닌가요?{' '}
              <button type="button" className="auth-ghost" onClick={() => { setView('login'); setError(''); setPendingToken(''); }}>다른 방법으로 로그인</button>
            </p>
          </div>
        )}

        {/* ── OAuth 같은 이메일의 계정에 잇기 확인 ── */}
        {view === 'oauth-link' && pendingInfo && (
          <div>
            <ProviderAvatar provider={pendingInfo.provider} />
            <h1 className="auth-title auth-title--sm">같은 이메일의 계정이 있어요</h1>
            <p className="auth-desc auth-desc--lg">
              이 이메일로 가입한 myworld 통합 계정에 <strong>{PROVIDER_LABEL[pendingInfo.provider] ?? pendingInfo.provider}</strong> 계정을 이을까요?
              이으면 다음부터 {PROVIDER_LABEL[pendingInfo.provider] ?? pendingInfo.provider} 계정으로도 이 계정에 로그인됩니다.
            </p>

            <div className="auth-account">
              <div className="auth-account-label">이을 계정</div>
              <div className="auth-account-value">{pendingInfo.email}</div>
            </div>

            <ErrorMsg />

            <button className="auth-btn" disabled={submitting} onClick={() => handleOAuthConfirm('계정을 잇지 못했습니다.')}>
              {submitting ? '잇는 중...' : '이 계정으로 잇기'}
            </button>

            <p className="auth-foot auth-foot--compact">
              본인 계정이 아닌가요?{' '}
              <button type="button" className="auth-ghost" onClick={() => { setView('login'); setError(''); setPendingToken(''); }}>잇지 않고 돌아가기</button>
            </p>
          </div>
        )}

        {/* ── OAuth 신규 가입 ── */}
        {view === 'oauth-register' && pendingInfo && (
          <form onSubmit={handleOAuthRegister}>
            <ProviderAvatar provider={pendingInfo.provider} />
            <h1 className="auth-title auth-title--sm">
              {PROVIDER_LABEL[pendingInfo.provider] ?? pendingInfo.provider}으로 가입
            </h1>
            <p className="auth-desc">
              처음 오셨군요! myworld 통합 계정을 만들어 드릴게요.
              {pendingInfo.email && <><br /><span className="auth-desc-sub">{pendingInfo.email}</span></>}
            </p>

            <div className="auth-field auth-field--last">
              <label className="auth-label">닉네임</label>
              <input className="auth-input" autoFocus value={inputNickname} onChange={e => setInputNickname(e.target.value)} placeholder="표시 이름을 입력해 주세요" />
            </div>
            <ErrorMsg />
            <button className="auth-btn auth-btn--spaced" disabled={submitting} type="submit">
              {submitting ? '가입 중...' : '가입 완료'}
            </button>

            <p className="auth-foot auth-foot--compact">
              <button type="button" className="auth-ghost auth-ghost--muted" onClick={() => { setView('login'); setError(''); }}>취소</button>
            </p>
          </form>
        )}
      </div>
    </div>
  );
}
