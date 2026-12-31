/**
 * @파일명 : LoginEndedDialog
 * @설명 : 고치던 중 로그인이 끊겼을 때 화면 위에 띄우는 창(T-40ee). 뒤 화면과 고친 내용은 그대로다. 언제 띄우고 닫는지는 useKeptLogin이 정한다.
 *        다시 로그인하거나 떠나기 전에는 Escape나 바탕 누름으로 닫히지 않는다.
 */
import { useState } from 'react';
import { LOGIN_CHECKING_TEXT, LOGIN_SLOW_TEXT, loginPageUrl, useSlowCheck } from '@myworld/ui-common';
import { AUTH_UI_URL } from '../api.js';
import { Modal } from './Modal.jsx';
import { Notice } from './Notice.jsx';

const BLOCKED_TEXT = '새 창을 열지 못했어요. 브라우저의 팝업 차단을 풀고 다시 눌러 주세요.';

export function LoginEndedDialog({ look, onCheck, onLeave }) {
  const [blocked, setBlocked] = useState(false);
  const slow = useSlowCheck(look.busy);
  /* 누른 바로 그때 열어야 브라우저가 막지 않는다. noopener로 열면 막혔는지 알 수 없어 연 뒤에 끊는다 */
  const openLogin = () => {
    const opened = window.open(loginPageUrl(AUTH_UI_URL), '_blank');
    if (opened) opened.opener = null;
    setBlocked(!opened);
  };
  return (
    <Modal
      title="로그인이 끝났어요"
      onClose={null}
      actions={(
        <>
          <button type="button" className="btn btn-primary" onClick={openLogin}>새 창에서 로그인</button>
          <button type="button" className="btn btn-secondary" aria-disabled={look.busy || undefined} onClick={() => { if (!look.busy) onCheck(); }}>로그인했어요</button>
          <button type="button" className="btn btn-text btn-danger-text" onClick={onLeave}>저장하지 않고 로그인 화면으로</button>
        </>
      )}
    >
      <p>고친 내용은 이 화면에 그대로 있어요. 새 창에서 로그인하고 돌아오면 이어서 저장할 수 있어요.</p>
      <p className="muted small" role="status">{look.busy ? (slow ? LOGIN_SLOW_TEXT : LOGIN_CHECKING_TEXT) : ''}</p>
      <Notice>{blocked ? BLOCKED_TEXT : look.why}</Notice>
    </Modal>
  );
}
