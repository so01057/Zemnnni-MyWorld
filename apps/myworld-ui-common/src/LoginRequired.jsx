import { useEffect } from 'react';
import { LOGIN_STALLED_BODY, LOGIN_STALLED_TITLE } from './auth/session.js';
import { dismissToast } from './toast.js';
import './themeTokens.css';
import './loginRequired.css';

/**
 * @파일명 : LoginRequired
 * @설명 : 로그인이 필요한 앱이 토큰이 없을 때 그리는 화면. 세 가지 상태를 한 곳에서 다룬다.
 *         - checking: SSO silent 로그인으로 토큰을 받는 동안 "로그인 확인 중"(금방 끝나면 깜빡이지 않게 늦게 나타난다).
 *         - stalled: 로그인 화면에서 막 돌아왔는데도 silent가 실패했다. 로그인 화면으로 다시 보내지 않고 안내와
 *           "다시 로그인" 버튼만 보인다(자동으로 보내면 끝없이 오간다).
 *           떠 있던 toast(다른 계정으로 로그인됨 등)는 이 안내와 겹치므로 치운다.
 *         - 그 밖: onLogin을 한 번 불러 로그인 화면으로 보낸다.
 *
 * @param checking useAuthSession의 checking
 * @param stalled  useAuthSession의 loginStalled
 * @param onLogin  로그인 화면으로 보내는 함수(redirectToLogin을 앱의 돌아올 주소로 부른다)
 */
export default function LoginRequired({ checking, stalled, onLogin }) {
  const redirecting = !checking && !stalled;

  useEffect(() => {
    if (redirecting) onLogin();
    // 상태가 바뀔 때만 보낸다(onLogin은 앱이 렌더마다 새로 만든다)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [redirecting]);

  const stalledShown = stalled && !checking;
  useEffect(() => { if (stalledShown) dismissToast(); }, [stalledShown]);

  if (stalledShown) {
    return (
      <main className="mw-login-required">
        <div className="mw-login-required-card" role="alert">
          <h1 className="mw-login-required-title">{LOGIN_STALLED_TITLE}</h1>
          <p className="mw-login-required-body">{LOGIN_STALLED_BODY}</p>
          <button type="button" className="mw-login-required-button" onClick={onLogin}>다시 로그인</button>
        </div>
      </main>
    );
  }

  return (
    <main className="mw-login-required">
      <p className="mw-login-required-checking" role="status">로그인 확인 중…</p>
    </main>
  );
}
