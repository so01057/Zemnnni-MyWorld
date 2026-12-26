/**
 * @파일명 : windowsApp
 * @설명 : Windows 데스크톱 앱(apps/myworld-notify-desktop) 설치 파일 주소와, 받기 링크를 보일 기기 판정.
 */

/* 늘 최신 릴리스의 설치 파일을 받는 고정 주소. 파일 이름은 릴리스 워크플로가 정한다(docs/reference/services/notify.md "데스크톱 앱 릴리스") */
export const WINDOWS_APP_URL = 'https://github.com/so01057/Zemnnni-MyWorld/releases/latest/download/MyWorld-Notify-Setup.exe';

/* Windows의 브라우저면 true. 앱 창(Electron)은 이미 앱 안이고, Windows Phone·Xbox에는 설치할 수 없다 */
export function canGetWindowsApp(userAgent) {
  if (typeof userAgent !== 'string') return false;
  return userAgent.includes('Windows NT') && !/Electron\/|Windows Phone|Xbox/.test(userAgent);
}
