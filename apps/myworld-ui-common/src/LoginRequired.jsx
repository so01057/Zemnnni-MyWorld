import { useEffect } from 'react';
import {
  LOGIN_CHECKING_TEXT, LOGIN_RETRY_FAILED_BODY, LOGIN_RETRY_PENDING_LABEL, LOGIN_SLOW_TEXT, LOGIN_STALLED_BODY, LOGIN_STALLED_TITLE,
  LOGIN_UNVERIFIED_BODY, LOGIN_UNVERIFIED_TITLE,
} from './auth/session.js';
import { useRetryNotice, useSlowCheck } from './auth/useLoginNotice.js';
import PendingStatus from './PendingStatus.jsx';
import { dismissToast } from './toast.js';
import './themeTokens.css';
import './loginRequired.css';

/**
 * @파일명 : LoginRequired
 * @설명 : 로그인이 필요한 앱이 토큰이 없을 때 그리는 화면. 네 가지 상태를 한 곳에서 다룬다.
 *         - checking: SSO silent 로그인으로 토큰을 받는 동안 "로그인 확인 중"(금방 끝나면 깜빡이지 않게 늦게 나타난다).
 *           4초가 지나면 "연결이 늦어지고 있어요"로 바꾼다.
 *         - stalled: 로그인 화면에서 막 돌아왔는데도 silent가 실패했다. 로그인 화면으로 다시 보내지 않고 안내와
 *           "다시 로그인" 버튼만 보인다(자동으로 보내면 끝없이 오간다).
 *           떠 있던 toast(다른 계정으로 로그인됨 등)는 이 안내와 겹치므로 치운다.
 *         - unverified: 서버의 답을 받지 못해 로그인했는지 모른다. 로그인 화면으로 보내지 않고 안내와 "다시 시도" 버튼을 보인다.
 *           다시 확인하는 동안(checking도 true)에도 안내를 그대로 두고 버튼만 바꾼다. 또 안 되면 본문을 바꾸고 그때마다 읽어 준다.
 *         - 그 밖: onLogin을 한 번 불러 로그인 화면으로 보낸다.
 *
 * @param checking useAuthSession의 checking
 * @param stalled  useAuthSession의 loginStalled
 * @param unverified useAuthSession의 loginUnverified
 * @param onRetry  다시 확인하는 함수(useAuthSession의 retryLogin)
 * @param onLogin  로그인 화면으로 보내는 함수(redirectToLogin을 앱의 돌아올 주소로 부른다)
 */
export default function LoginRequired({ checking, stalled, unverified, onRetry, onLogin }) {
  const redirecting = !checking && !stalled && !unverified;

  useEffect(() => {
    if (redirecting) onLogin();
    // 상태가 바뀔 때만 보낸다(onLogin은 앱이 렌더마다 새로 만든다)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [redirecting]);

  const stalledShown = stalled && !checking;
  useEffect(() => { if (stalledShown) dismissToast(); }, [stalledShown]);

  const slow = useSlowCheck(!!checking && !unverified);
  const { failedAgain, announcement } = useRetryNotice(unverified, checking);

  if (unverified) {
    return (
      <main className="mw-login-required">
        <div className="mw-login-required-card">
          <div role="alert">
            <h1 className="mw-login-required-title">{LOGIN_UNVERIFIED_TITLE}</h1>
            {!failedAgain && <p className="mw-login-required-body">{LOGIN_UNVERIFIED_BODY}</p>}
          </div>
          {failedAgain && <p className="mw-login-required-body">{LOGIN_RETRY_FAILED_BODY}</p>}
          <button type="button" className="mw-login-required-button" aria-disabled={checking} aria-busy={checking}
                  onClick={() => { if (!checking) onRetry(); }}>
            {checking ? LOGIN_RETRY_PENDING_LABEL : '다시 시도'}
          </button>
          <PendingStatus label={announcement} />
        </div>
      </main>
    );
  }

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
      <p className="mw-login-required-checking" role="status">{slow ? LOGIN_SLOW_TEXT : LOGIN_CHECKING_TEXT}</p>
    </main>
  );
}
