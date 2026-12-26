/**
 * @파일명 : Notice
 * @설명 : 로그인 화면의 오류 줄과 안내 줄(T-58f). 모양과 역할은 web-ui.md의 오류·안내 기준을 따른다.
 *        ui-common에는 같은 컴포넌트가 아직 없어 이 앱에 둔다.
 */
import { useEffect, useRef, useState } from 'react';
import { NOTICE_TONE, announce, noticeTone } from './notice.js';

/* 경고는 !, 정보는 i. 글자가 아니라 그림이라 화면 읽기 프로그램에는 숨긴다 */
function NoticeIcon({ tone }) {
  return (
    <svg className="auth-notice-icon" width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true" focusable="false">
      <circle cx="8" cy="8" r="7" stroke="currentColor" strokeWidth="1.5" />
      {tone === 'info'
        ? <><circle cx="8" cy="4.75" r="1" fill="currentColor" /><path d="M8 7.25v4.25" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" /></>
        : <><path d="M8 4.25v4.5" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" /><circle cx="8" cy="11.25" r="1" fill="currentColor" /></>}
    </svg>
  );
}

/* 글 한 줄의 모양 */
export function NoticeLine({ tone = 'warning', children }) {
  const kind = noticeTone(tone);
  return (
    <p className={`auth-notice auth-notice--${kind}`}>
      <NoticeIcon tone={kind} />
      <span className="auth-notice-text">{children}</span>
    </p>
  );
}

/* live 영역. 처음에는 비어 있고 조금 뒤에 글이 들어간다. line은 useNoticeLine이 주는 상태다.
   id는 입력 칸이 aria-describedby로 이 줄을 가리킬 때 준다 */
export function LiveNotice({ line, className = '', id }) {
  const { message, seq, focusSeq } = line;
  const tone = noticeTone(line.tone);
  const [shown, setShown] = useState('');
  const region = useRef(null);
  /* 화면을 옮겨 줄이 새로 생길 때 지난 포커스를 되풀이하면 입력 칸의 autoFocus를 빼앗는다. 생긴 뒤에 오른 것만 따른다 */
  const focusedSeq = useRef(focusSeq);

  useEffect(() => announce(message, { set: setShown }), [message, seq]);
  useEffect(() => {
    if (focusSeq === focusedSeq.current) return;
    focusedSeq.current = focusSeq;
    region.current?.focus();
  }, [focusSeq]);

  const { role, live } = NOTICE_TONE[tone];
  return (
    <div ref={region} id={id} className={`auth-live ${className}`.trim()} role={role} aria-live={live} aria-atomic="true" tabIndex={-1}>
      {shown && <NoticeLine tone={tone}>{shown}</NoticeLine>}
    </div>
  );
}
