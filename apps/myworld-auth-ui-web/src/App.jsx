/**
 * @작성자 : jaemin.shin
 * @파일명 : App
 * @작성일 : 2026-06-26
 * @설명 : myworld ID 인증 포털 — 로그인 / 회원가입 / OAuth 확인 / OAuth 가입
 */
import { useState, useEffect, useRef } from 'react';
import { useThemePreference } from '@myworld/ui-common';
import { allowedRedirect, parsePatterns } from './redirect.js';
import { COOKIE_BLOCKED, LoginError, clearOauthRedirect, cookiesBlocked, messageOf, readOauthRedirect, saveOauthRedirect } from './cookieNotice.js';
import { GoogleLogo, KakaoLogo, ProviderAvatar } from './ProviderLogo.jsx';
import { SOCIAL_PROVIDERS, fetchEnabledProviders, noticeForProviders, oauthNotice, searchWithoutError } from './social.js';
import { MSG, PROVIDER_LABEL, confirmFailure, loginFailureMessage, pendingFailure, readJson, screenVisits, signUpThenLogin, socialRegisterFailure, socialRegisterTitle } from './authFlow.js';
import { LiveNotice } from './Notice.jsx';
import { LOGIN_ID_HINT, carriedLoginId, loginIdProblem, lowerAscii, lowerInput } from './loginId.js';
import { useNoticeLine } from './useNoticeLine.js';

const AUTH_URL  = import.meta.env.VITE_AUTH_URL  ?? 'http://localhost:8080';
const ADMIN_URL = import.meta.env.VITE_ADMIN_URL ?? 'http://localhost:5178';
/* 로그인 뒤 돌려보내도 되는 주소. 목록 밖이면 관리자 포털로 보낸다(redirect.js) */
const REDIRECT_ALLOWED = parsePatterns(import.meta.env.VITE_REDIRECT_ALLOWED ?? 'http://localhost:*,http://127.0.0.1:*');
const safeRedirect = (uri) => allowedRedirect(uri, REDIRECT_ALLOWED);

/* 대기 정보의 상태별 화면. existing: 이어진 계정으로 로그인 확인, link: 같은 이메일의 계정에 잇기 확인, 그 밖(new): 가입 */
const PENDING_VIEW = { existing: 'oauth-confirm', link: 'oauth-link' };
/* 소셜 로그인 버튼. 어느 것을 그릴지는 서버가 알려 준 켜진 제공자 목록이 정한다(social.js) */
const SOCIAL_BUTTON = {
  google: { Logo: GoogleLogo, label: `${PROVIDER_LABEL.GOOGLE}로 계속`, className: 'auth-social auth-social--google' },
  kakao:  { Logo: KakaoLogo,  label: `${PROVIDER_LABEL.KAKAO}로 계속`, className: 'auth-social auth-social--kakao' },
};

export default function App() {
  /* 로그인 전 화면이라 토큰이 없다. 훅은 서버를 부르지 않고 이 기기의 마지막 값(없으면 시스템 설정)으로 칠한다 */
  useThemePreference();

  const urlParams   = new URLSearchParams(window.location.search);
  /* 돌아갈 주소는 이 탭의 주소창에 있는 redirect_uri다. 여기의 것은 화면을 그릴 때 쓰는 사본이다. 소셜 로그인에서 돌아온
     주소에는 없어, 저장해 둔 값을 지우면서 주소와 여기로 옮긴다(dropOauthRedirect) */
  const redirectInUrl = () => new URLSearchParams(window.location.search).get('redirect_uri');
  const [redirectUri, setRedirectUri] = useState(redirectInUrl);
  const oauthPending = urlParams.get('oauth_pending');

  const [view, setView]               = useState('checking'); /* checking | login | register | oauth-retry | oauth-confirm | oauth-link | oauth-register */
  const [pendingInfo, setPendingInfo] = useState(null);       /* { status, provider, email, nickname } */
  const [pendingToken, setPendingToken] = useState('');
  const [inputLoginId, setInputLoginId]   = useState('');
  /* 가입 화면의 아이디. 새 아이디 규칙으로 바꾸므로 로그인 칸의 값과 따로 둔다(loginId.js) */
  const [newLoginId, setNewLoginId]       = useState('');
  const [inputPassword, setInputPassword] = useState('');
  const [inputNickname, setInputNickname] = useState('');
  /* 오류 줄(칸 아래, role="alert"). setError는 글을 놓을 때마다 다시 알린다. 같은 글을 다시 알리며 포커스까지
     줄로 옮기려면(요청을 보내지 않고 멈출 때) errorLine.announce(글)을 쓴다 */
  const errorLine = useNoticeLine();
  const setError = errorLine.set;
  /* 가입 화면의 칸 아래 오류 줄. 어느 칸의 오류인지 서버 코드로 알 때만 쓴다(authFlow.js) */
  const loginIdLine = useNoticeLine();
  const nicknameLine = useNoticeLine();
  const clearErrors = () => { setError(''); loginIdLine.set(''); nicknameLine.set(''); };
  const showFailure = ({ next, field, message }) => {
    if (next === 'login') returnToLogin(message);
    else if (field === 'loginId') loginIdLine.set(message);
    else if (field === 'nickname') nicknameLine.set(message);
    else setError(message);
  };
  /* 소셜 로그인 안내 줄(소셜 버튼 바로 위, 버튼이 없으면 카드 위쪽). 소셜 로그인이 돌려보내며 주소에 실은 안내 코드로
     시작한다. 아는 코드만 문구가 된다(social.js). 주소는 아래 초기화에서 지우므로 처음 그릴 때의 주소로 정한다
     (effect가 두 번 돌아도 문구가 남는다). 취소는 정보 톤, 나머지는 경고 톤이다 */
  const socialLine = useNoticeLine(oauthPending ? undefined : oauthNotice(window.location.search));
  /* 카드 위쪽 안내 줄(정보 톤). 가입은 됐고 자동 로그인만 안 됐을 때 쓴다 */
  const topLine = useNoticeLine({ tone: 'info' });
  const clearNotices = () => { socialLine.set(''); topLine.set(''); };
  const [submitting, setSubmitting]   = useState(false);
  /* 떠난 화면의 늦은 실패를 버린다(authFlow.js). 화면은 goTo로만 옮긴다. 늦게 온 로그인 성공은 그대로 이어 간다 */
  const [visits] = useState(() => screenVisits(setSubmitting));
  const goTo = (next) => { visits.leave(); setView(next); };
  const [providers, setProviders]     = useState(null);       /* 켜진 소셜 제공자. null: 읽는 중, []: 없음 또는 읽기 실패 */

  /* 소셜 확인이나 가입이 거절돼 로그인 화면으로 돌아왔거나, "다시 확인"으로 다른 화면에 옮겨 갔을 때만 그 화면의 제목이
     포커스를 받는다. 오류 줄은 role="alert"라 스스로 읽히므로 포커스까지 그리로 옮기면 두 번 읽힌다. 이때는 입력 칸의
     autoFocus도 끈다 */
  const [focusTitle, setFocusTitle] = useState(false);
  const titleRef = useRef(null);
  useEffect(() => {
    if (!focusTitle || view === 'checking' || view === 'oauth-retry') return;
    titleRef.current?.focus();
    setFocusTitle(false);
  }, [view, focusTitle]);

  /* "돌아가기"가 갈 곳. 주소로 받은 값을 그대로 location에 넣으면 바깥 사이트로 보내는 링크가 되고,
     javascript: 주소면 로그인 화면 출처에서 스크립트가 돈다. 허용 목록을 통과한 주소만 쓰고, 아니면 버튼을 그리지 않는다 */
  const backTarget = safeRedirect(redirectUri);

  /* 쿠키가 막혀 있으면 로그인해도 refresh 쿠키가 저장되지 않아 앱이 들어가지 못한다(앱과 끝없이 오가지는 않지만
     누를 때마다 헛걸음이다). 요청을 보내지 않고 처음부터 쿠키 안내를 보인다 */
  const cookieBlocked = cookiesBlocked();
  const stopIfCookieBlocked = () => {
    if (cookieBlocked) errorLine.announce(COOKIE_BLOCKED);
    return cookieBlocked;
  };

  /* 떠난 화면의 요청이 뒤늦게 성공해도 원래 앱으로 가게, 요청을 보낼 때 그린 값(redirectUri)이 아니라 지금 주소창을 읽는다.
     주소창의 허용된 값이 먼저다. 저장해 둔 것이 함께 있으면 그것은 앞서 끝내지 않은 다른 로그인의 것이다 */
  const returnTarget = () => safeRedirect(redirectInUrl()) || safeRedirect(readOauthRedirect()) || ADMIN_URL;

  /* 돌려보낼 주소에 토큰을 붙이지 않는다. 주소의 토큰은 화면 서버 접근 로그, 브라우저 기록, 첫 JS·CSS 요청의
     Referer에 남는다. 앱은 돌아온 뒤 refresh 쿠키로 /api/v1/auth/silent를 불러 스스로 토큰을 받는다.
     그래서 여기로 오기 전의 로그인 요청은 모두 credentials: 'include'여야 한다(쿠키가 저장되지 않으면 앱이 들어가지 못한다) */
  const goToService = () => {
    const target = returnTarget();
    clearOauthRedirect();
    window.location.href = target;
  };

  /* 저장해 둔 돌아갈 주소는 소셜 로그인이 이어지는 동안에만 둔다. 로그인 화면으로 돌아오면(그만둠, 실패, 소셜 화면에서
     새로 고침) 지우고, 이어서 다른 방법으로 로그인해도 원래 앱으로 가게 이 탭의 주소로 옮긴다. 주소에 허용된 값이
     없으면 저장해 둔 값으로 바꿔 넣는다(같은 이름이 여럿이면 하나만 남는다). 주소에 허용된 값이 있거나 저장해 둔
     값이 허용하지 않은 주소면 옮기지 않는다 */
  const dropOauthRedirect = () => {
    const kept = readOauthRedirect();
    clearOauthRedirect();
    if (safeRedirect(redirectInUrl()) || !safeRedirect(kept)) return;
    const params = new URLSearchParams(window.location.search);
    params.set('redirect_uri', kept);
    window.history.replaceState({}, '', `${window.location.pathname}?${params}`);
    setRedirectUri(kept);
  };
  const giveUpSocial = () => { goTo('login'); setPendingToken(''); dropOauthRedirect(); };

  /* ── 소셜 대기 정보 조회 ──
     대기 토큰은 화면 메모리에만 둔다. 다시 확인할 수 있는 실패면 버리지 않는다. again은 "다시 확인"을 눌렀을 때다 */
  const loadPending = async (token, again = false) => {
    setError('');
    const request = visits.begin();
    let failed;
    try {
      /* 소셜 로그인 콜백이 이 브라우저에 내린 쿠키가 함께 가야 조회된다(주소의 토큰만으로는 안 된다) */
      const res  = await fetch(`${AUTH_URL}/api/v1/auth/oauth/pending/${encodeURIComponent(token)}`, { credentials: 'include' });
      const json = await readJson(res);
      if (!request.here()) return;
      if (res.ok && json?.data) {
        setPendingInfo(json.data);
        setInputNickname(json.data.nickname || '');
        if (again) setFocusTitle(true);
        goTo(PENDING_VIEW[json.data.status] ?? 'oauth-register');
        return;
      }
      failed = pendingFailure(res.status, json);
    } catch { failed = pendingFailure(); }
    if (!request.here()) return;
    if (failed.next === 'login') returnToLogin(failed.message, again);
    else { setError(failed.message); goTo('oauth-retry'); }
  };

  /* ── 초기화: oauth_pending 있으면 pending 조회, 없으면 silent 체크 ── */
  useEffect(() => {
    /* 켜진 소셜 로그인 목록. 세션 확인과 함께 읽어, 로그인 화면이 뜰 때는 대개 이미 정해져 있다 */
    fetchEnabledProviders(AUTH_URL).then(setProviders);

    if (oauthPending) {
      setPendingToken(oauthPending);
      loadPending(oauthPending);
      /* 주소에서 대기 토큰을 지운다. 기록 항목을 바꿔치기하므로 뒤로 가거나 새로 고쳐도 확인 화면이 다시 뜨지 않는다 */
      window.history.replaceState({}, '', window.location.pathname + (redirectUri ? `?redirect_uri=${encodeURIComponent(redirectUri)}` : ''));
      return;
    }

    /* 안내 코드는 위에서 읽었다. 새로 고침 때 다시 뜨지 않게 주소에서 error만 지운다 */
    if (urlParams.has('error')) {
      window.history.replaceState({}, '', window.location.pathname + searchWithoutError(window.location.search));
    }

    const showLogin = () => { dropOauthRedirect(); setView('login'); };
    /* 기존 세션 확인 */
    fetch(`${AUTH_URL}/api/v1/auth/silent`, { method: 'POST', credentials: 'include' })
      .then(r => r.ok ? r.json() : null)
      .then(json => {
        if (json?.data?.accessToken) {
          goToService();
          return;
        }
        showLogin();
      })
      .catch(showLogin);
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
    clearNotices();
    if (stopIfCookieBlocked()) return;
    if (!inputLoginId.trim() || !inputPassword) { setError(MSG.loginRequired); return; }
    const request = visits.begin();
    try {
      const res  = await fetch(`${AUTH_URL}/api/v1/auth/login`, {
        method: 'POST', credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ loginId: inputLoginId.trim(), password: inputPassword })
      });
      if (!res.ok) throw new LoginError(loginFailureMessage(res.status, await readJson(res), res.headers.get('Retry-After')));
      goToService();
    } catch (err) { if (request.here()) setError(messageOf(err, MSG.request)); }
    request.end();
  };

  /* ── 일반 회원가입 ── */
  const handleRegister = async (e) => {
    e.preventDefault();
    clearErrors();
    if (stopIfCookieBlocked()) return;
    if (!newLoginId.trim() || !inputPassword || !inputNickname.trim()) {
      setError(MSG.registerRequired); return;
    }
    const loginId = lowerAscii(newLoginId.trim());
    setNewLoginId(loginId);
    const problem = loginIdProblem(loginId);
    if (problem) { loginIdLine.set(problem); return; }
    const request = visits.begin();
    try {
      const result = await signUpThenLogin({ authUrl: AUTH_URL, loginId, password: inputPassword, nickname: inputNickname.trim() });
      if (result.status === 'in') goToService();
      else if (result.status === 'registered') {
        /* 가입은 됐다. 가입 화면에 두면 다시 눌러 가입을 또 보내게 되므로 로그인 화면으로 보낸다.
           아이디는 채워 두고 비밀번호는 비운다. 이미 떠났으면 넣던 값과 화면은 두고 가입됐다는 안내만 놓는다 */
        topLine.set(MSG.signedUp, 'info');
        if (request.here()) {
          setInputLoginId(loginId);
          setInputPassword('');
          setInputNickname('');
          socialLine.set('');
          goTo('login');
        }
      } else if (request.here()) showFailure(result);
    } catch (err) { if (request.here()) setError(messageOf(err, MSG.request, MSG.registerUnavailable)); }
    request.end();
  };

  /* 소셜 확인이나 가입이 거절돼 끝났을 때: 죽은 대기 정보를 버리고 로그인 화면에서 까닭을 보인다 */
  const returnToLogin = (message, focus = true) => {
    setPendingToken('');
    setPendingInfo(null);
    setInputNickname('');
    setError(message);
    setFocusTitle(focus);
    goTo('login');
    dropOauthRedirect();
  };

  /* ── OAuth 기존 계정 로그인 확인, 같은 이메일의 계정에 잇기 확인 ──
     두 화면 모두 사용자가 버튼을 눌렀을 때만 이 요청을 보낸다. 잇기는 서버가 이 요청을 받은 뒤에만 한다 */
  const handleOAuthConfirm = async (fallback = MSG.loginFailed) => {
    setError('');
    if (stopIfCookieBlocked()) return;
    const request = visits.begin();
    try {
      const res  = await fetch(`${AUTH_URL}/api/v1/auth/oauth/confirm/${encodeURIComponent(pendingToken)}`, { method: 'POST', credentials: 'include' });
      const json = await readJson(res);
      if (res.ok) goToService();
      else if (request.here()) showFailure(confirmFailure(res.status, json, fallback));
    } catch (err) { if (request.here()) setError(messageOf(err, MSG.request)); }
    request.end();
  };

  /* ── OAuth 신규 계정 가입 ── */
  const handleOAuthRegister = async (e) => {
    e.preventDefault();
    clearErrors();
    if (stopIfCookieBlocked()) return;
    if (!inputNickname.trim()) { nicknameLine.set(MSG.nicknameRequired); return; }
    const request = visits.begin();
    try {
      const res  = await fetch(`${AUTH_URL}/api/v1/auth/oauth/register`, {
        method: 'POST', credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token: pendingToken, nickname: inputNickname.trim() })
      });
      const json = await readJson(res);
      if (res.ok) goToService();
      else if (request.here()) showFailure(socialRegisterFailure(res.status, json));
    } catch (err) { if (request.here()) setError(messageOf(err, MSG.request, MSG.registerUnavailable)); }
    request.end();
  };

  /* 구분선과 소셜 버튼은 한 덩어리다. 켜진 제공자가 없으면 구분선도 그리지 않는다.
     목록을 읽는 동안은 같은 크기의 자리를 보이지 않게 잡아 두어, 버튼이 나타날 때 아래 줄이 밀리지 않는다 */
  const socialNames = providers ?? SOCIAL_PROVIDERS;
  /* 소셜 안내 줄은 목록이 정해진 뒤에 한 곳에만 그린다(버튼 바로 위, 버튼이 없으면 카드 위쪽).
     읽는 동안 그렸다가 자리를 옮기면 줄이 새로 생겨 두 번 읽힌다 */
  const socialNotice = providers && <LiveNotice line={noticeForProviders(socialLine.line, providers)} />;
  const social = socialNames.length > 0 && (
    <div className={providers ? 'auth-social-area' : 'auth-social-area auth-social-area--pending'} aria-hidden={providers ? undefined : true}>
      <div className="auth-divider">
        <div className="auth-divider-line" /> 또는 <div className="auth-divider-line" />
      </div>
      {socialNotice}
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

  /* 오류 줄. 화면마다 하나씩 있고, 화면이 바뀌어 새로 생겨도 빈 채로 먼저 그린 뒤 글을 넣어 한 번 읽힌다.
     쿠키가 막혀 있으면 다른 오류가 없을 때도 안내가 보인다 */
  const shownError = errorLine.line.message || (cookieBlocked ? COOKIE_BLOCKED : '');
  const errorMsg = <LiveNotice line={{ ...errorLine.line, message: shownError }} />;
  const loginIdError = <LiveNotice id="auth-login-id-error" className="auth-live--field" line={loginIdLine.line} />;
  const nicknameError = <LiveNotice id="auth-nickname-error" className="auth-live--field" line={nicknameLine.line} />;
  /* 칸에 오류가 있을 때만 그 칸이 오류 줄을 가리킨다 */
  const invalidProps = ({ line }, id) => (line.message ? { 'aria-invalid': true, 'aria-describedby': id } : {});
  /* 가입한 바로 뒤에는 아이디가 채워져 있으므로 비밀번호 칸에서 시작한다 */
  const signedUp = topLine.line.message === MSG.signedUp;

  if (view === 'checking') return null;

  return (
    <div className="auth-page">
      <div className="auth-card">
        <Brand />

        {/* ── 로그인 ── */}
        {view === 'login' && (
          <form onSubmit={handleLogin}>
            <h1 className="auth-title" ref={titleRef} tabIndex={-1}>로그인</h1>
            <p className="auth-desc">myworld 통합 계정으로 로그인하세요.</p>

            <div className="auth-top">
              <LiveNotice line={topLine.line} />
              {socialNames.length === 0 && socialNotice}
            </div>
            <div className="auth-field"><label className="auth-label" htmlFor="auth-login-id">아이디</label><input id="auth-login-id" className="auth-input" autoFocus={!signedUp && !focusTitle} value={inputLoginId} onChange={e => setInputLoginId(e.target.value)} placeholder="아이디" /></div>
            <div className="auth-field auth-field--last"><label className="auth-label" htmlFor="auth-login-password">비밀번호</label><input id="auth-login-password" className="auth-input" type="password" autoFocus={signedUp} value={inputPassword} onChange={e => setInputPassword(e.target.value)} placeholder="비밀번호" /></div>
            {errorMsg}
            <button className="auth-btn auth-btn--spaced" disabled={submitting}>{submitting ? '로그인 중...' : '로그인'}</button>

            {social}

            <p className="auth-foot">
              계정이 없으신가요?{' '}<button type="button" className="auth-ghost" onClick={() => { setNewLoginId(lowerAscii(inputLoginId)); goTo('register'); setError(''); clearNotices(); }}>회원가입</button>
            </p>
            {backTarget && <p className="auth-back"><button type="button" className="auth-ghost auth-ghost--muted auth-ghost--small" onClick={() => { window.location.href = backTarget; }}>돌아가기</button></p>}
          </form>
        )}

        {/* ── 회원가입 ── */}
        {view === 'register' && (
          <form onSubmit={handleRegister}>
            <h1 className="auth-title">회원가입</h1>
            <p className="auth-desc">myworld 통합 계정을 만드세요.</p>

            <div className="auth-field">
              <label className="auth-label" htmlFor="auth-register-id">아이디</label>
              <input id="auth-register-id" className="auth-input" autoFocus autoCapitalize="none" spellCheck={false}
                {...invalidProps(loginIdLine, 'auth-login-id-error')}
                aria-describedby={loginIdLine.line.message ? 'auth-login-id-hint auth-login-id-error' : 'auth-login-id-hint'}
                value={newLoginId}
                onChange={e => setNewLoginId(lowerInput(e.target, e.nativeEvent.isComposing))}
                onCompositionEnd={e => setNewLoginId(lowerInput(e.target))}
                placeholder="아이디" />
              <p id="auth-login-id-hint" className="auth-hint">{LOGIN_ID_HINT}</p>
              {loginIdError}
            </div>
            <div className="auth-field"><label className="auth-label" htmlFor="auth-register-password">비밀번호</label><input id="auth-register-password" className="auth-input" type="password" value={inputPassword} onChange={e => setInputPassword(e.target.value)} placeholder="비밀번호" /></div>
            <div className="auth-field auth-field--last"><label className="auth-label" htmlFor="auth-register-nickname">닉네임</label><input id="auth-register-nickname" className="auth-input" {...invalidProps(nicknameLine, 'auth-nickname-error')} value={inputNickname} onChange={e => setInputNickname(e.target.value)} placeholder="표시 이름" />{nicknameError}</div>
            {errorMsg}
            <button className="auth-btn auth-btn--spaced" disabled={submitting}>{submitting ? '가입 중...' : '가입 완료'}</button>

            <p className="auth-foot auth-foot--register">
              이미 계정이 있으신가요?{' '}<button type="button" className="auth-ghost" onClick={() => { setInputLoginId(carriedLoginId(inputLoginId, newLoginId)); goTo('login'); clearErrors(); setInputPassword(''); setInputNickname(''); }}>로그인</button>
            </p>
          </form>
        )}

        {/* ── 소셜 대기 정보를 확인하지 못함 ── */}
        {view === 'oauth-retry' && (
          <div>
            <h1 className="auth-title auth-title--sm">소셜 로그인 확인</h1>
            {errorMsg}
            {/* disabled로 막으면 누른 단추가 포커스를 잃는다. aria-disabled로 알리고 누름은 여기서 거른다 */}
            <button type="button" className="auth-btn auth-btn--spaced" aria-disabled={submitting || undefined} onClick={() => { if (!submitting) loadPending(pendingToken, true); }}>
              {submitting ? '확인 중...' : '다시 확인'}
            </button>
            <p className="auth-foot auth-foot--compact">
              <button type="button" className="auth-ghost" onClick={() => { giveUpSocial(); setError(''); }}>다른 방법으로 로그인</button>
            </p>
          </div>
        )}

        {/* ── OAuth 기존 계정 확인 ── */}
        {view === 'oauth-confirm' && pendingInfo && (
          <div>
            <ProviderAvatar provider={pendingInfo.provider} />
            <h1 className="auth-title auth-title--sm" ref={titleRef} tabIndex={-1}>연동된 계정이 있어요</h1>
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

            {errorMsg}

            <button className="auth-btn" disabled={submitting} onClick={() => handleOAuthConfirm()}>
              {submitting ? '로그인 중...' : '이 계정으로 로그인'}
            </button>

            <p className="auth-foot auth-foot--compact">
              본인 계정이 아닌가요?{' '}
              <button type="button" className="auth-ghost" onClick={() => { giveUpSocial(); setError(''); }}>다른 방법으로 로그인</button>
            </p>
          </div>
        )}

        {/* ── OAuth 같은 이메일의 계정에 잇기 확인 ── */}
        {view === 'oauth-link' && pendingInfo && (
          <div>
            <ProviderAvatar provider={pendingInfo.provider} />
            <h1 className="auth-title auth-title--sm" ref={titleRef} tabIndex={-1}>같은 이메일의 계정이 있어요</h1>
            <p className="auth-desc auth-desc--lg">
              이 이메일로 가입한 myworld 통합 계정에 <strong>{PROVIDER_LABEL[pendingInfo.provider] ?? pendingInfo.provider}</strong> 계정을 이을까요?
              이으면 다음부터 {PROVIDER_LABEL[pendingInfo.provider] ?? pendingInfo.provider} 계정으로도 이 계정에 로그인됩니다.
            </p>

            <div className="auth-account">
              <div className="auth-account-label">이을 계정</div>
              <div className="auth-account-value">{pendingInfo.email}</div>
            </div>

            {errorMsg}

            <button className="auth-btn" disabled={submitting} onClick={() => handleOAuthConfirm(MSG.linkFailed)}>
              {submitting ? '잇는 중...' : '이 계정에 잇기'}
            </button>

            <p className="auth-foot auth-foot--compact">
              본인 계정이 아닌가요?{' '}
              <button type="button" className="auth-ghost" onClick={() => { giveUpSocial(); setError(''); }}>잇지 않고 돌아가기</button>
            </p>
          </div>
        )}

        {/* ── OAuth 신규 가입 ── */}
        {view === 'oauth-register' && pendingInfo && (
          <form onSubmit={handleOAuthRegister}>
            <ProviderAvatar provider={pendingInfo.provider} />
            <h1 className="auth-title auth-title--sm" ref={titleRef} tabIndex={-1}>
              {socialRegisterTitle(pendingInfo.provider)}
            </h1>
            <p className="auth-desc">
              처음 오셨군요! myworld 통합 계정을 만들어 드릴게요.
              {pendingInfo.email && <><br /><span className="auth-desc-sub">{pendingInfo.email}</span></>}
            </p>

            <div className="auth-field auth-field--last">
              <label className="auth-label" htmlFor="auth-social-nickname">닉네임</label>
              <input id="auth-social-nickname" className="auth-input" autoFocus={!focusTitle} {...invalidProps(nicknameLine, 'auth-nickname-error')} value={inputNickname} onChange={e => setInputNickname(e.target.value)} placeholder="표시 이름을 입력해 주세요" />
              {nicknameError}
            </div>
            {errorMsg}
            <button className="auth-btn auth-btn--spaced" disabled={submitting} type="submit">
              {submitting ? '가입 중...' : '가입 완료'}
            </button>

            <p className="auth-foot auth-foot--compact">
              <button type="button" className="auth-ghost auth-ghost--muted" onClick={() => { giveUpSocial(); clearErrors(); }}>취소</button>
            </p>
          </form>
        )}
      </div>
    </div>
  );
}
