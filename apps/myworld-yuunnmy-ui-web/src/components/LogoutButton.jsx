/**
 * @작성자 : zemnnni
 * @파일명 : LogoutButton
 * @작성일 : 2026-12-26
 * @설명 : 공통 헤더가 없는 화면의 로그아웃 버튼. 헤더처럼 요청이 끝날 때까지 눌리지 않고, 진행 중임을 글자로 보인다.
 */
import { useState } from 'react';
import { trackPending } from '../lib/trackPending.js';

export function LogoutButton({ onLogout }) {
  const [pending, setPending] = useState(false);
  return (
    <button type="button" className="btn btn-secondary" disabled={pending} aria-busy={pending}
            onClick={() => trackPending(onLogout, setPending)}>
      {pending ? '로그아웃 중…' : '로그아웃'}
    </button>
  );
}
