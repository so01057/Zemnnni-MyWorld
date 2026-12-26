/**
 * @파일명 : WindowsAppLink
 * @설명 : 더보기 메뉴의 "Windows 앱 받기" 링크. Windows 브라우저에서만 그린다(lib/windowsApp.js).
 *        새 탭 없이 내려받는다(GitHub가 릴리스 파일을 첨부로 준다).
 */
import { WINDOWS_APP_URL, canGetWindowsApp } from '../lib/windowsApp.js';

export function WindowsAppLink() {
  if (!canGetWindowsApp(navigator.userAgent)) return null;
  return (
    <div className="windows-app">
      <a className="btn btn-secondary windows-app-link" href={WINDOWS_APP_URL} download aria-describedby="windows-app-hint">
        Windows 앱 받기
      </a>
      <p className="windows-app-hint" id="windows-app-hint">처음 실행할 때 Windows 경고가 뜨면 추가 정보 → 실행</p>
    </div>
  );
}
