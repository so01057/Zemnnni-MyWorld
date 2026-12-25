/**
 * @파일명 : NotFoundPage
 * @설명 : 게이트웨이 허용 목록 밖 사용자에게 보이는 화면. 서비스가 있다는 티를 내지 않도록 공통 헤더(서비스 이름·메뉴)도,
 *        신청 화면도 없이 가운데 "페이지를 찾을 수 없어요" 한 줄과 로그아웃만 둔다. 문서 제목도 같은 말로 바꾼다.
 */
import { useEffect } from 'react';
import { LogoutButton } from './LogoutButton.jsx';

export const NOT_FOUND_TEXT = '페이지를 찾을 수 없어요';

export function NotFoundPage({ onLogout }) {
  useEffect(() => {
    const before = document.title;
    document.title = NOT_FOUND_TEXT;
    return () => { document.title = before; };
  }, []);

  return (
    <main className="not-found">
      <h1 className="not-found-text">{NOT_FOUND_TEXT}</h1>
      <LogoutButton onLogout={onLogout} />
    </main>
  );
}
