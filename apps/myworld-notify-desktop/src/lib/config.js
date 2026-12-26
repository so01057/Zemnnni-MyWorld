/**
 * @파일명 : config
 * @설명 : 창에 띄울 알림 화면 주소(설정 값은 이것 하나다)와 앱의 이름표.
 */
/* electron-builder 의 appId 와 같아야 설치된 바로 가기와 토스트가 이어진다. 자동 실행 등록의 이름이기도 하다 */
export const APP_ID = 'com.zemnnni.myworld.notify';
/* %APPDATA% 아래 사용자 데이터 폴더. 제거 스크립트(installer/installer.nsh)가 같은 이름을 지운다 */
export const DATA_DIR = 'myworld-notify-desktop';

export const DEFAULT_APP_URL = 'https://notify.zemnnni.com';
export const APP_URL_ENV = 'MYWORLD_NOTIFY_URL';

/* 화면(apps/myworld-notify-ui-web 의 VITE_AUTH_UI_URL)이 쓰는 로그인 화면과 같다 */
const LOGIN_URL = 'https://auth.zemnnni.com';
const LOCAL_LOGIN_URL = 'http://localhost:5173';

const LOOPBACK_HOSTS = ['localhost', '127.0.0.1', '[::1]'];

export const isLoopbackHost = (hostname) => LOOPBACK_HOSTS.includes(String(hostname ?? '').toLowerCase());

export function parseUrl(value) {
  if (typeof value !== 'string' || !value.trim()) return null;
  try {
    return new URL(value.trim());
  } catch {
    return null;
  }
}

/*
 * 환경 변수 값 → { url, origin, local }.
 * https 주소, 또는 이 PC(loopback)의 http 주소만 받는다. 그 밖의 값과 계정 정보가 든 주소는 버리고 기본 주소를 쓴다.
 * local 은 개발용 로컬 주소라는 뜻이고, 이때만 창 안에서 다른 loopback 포트(로컬 로그인 화면·게이트웨이)로 갈 수 있다.
 */
export function resolveAppUrl(value) {
  const parsed = parseUrl(value);
  if (parsed && !parsed.username && !parsed.password) {
    const local = isLoopbackHost(parsed.hostname);
    if (parsed.protocol === 'https:' || (parsed.protocol === 'http:' && local)) {
      return { url: parsed.href, origin: parsed.origin, local };
    }
  }
  const fallback = new URL(DEFAULT_APP_URL);
  return { url: fallback.href, origin: fallback.origin, local: false };
}

/* 로그인한 뒤 알림 화면으로 돌아오는 로그인 화면 주소. 웹의 loginPageUrl(myworld-ui-common)과 같은 꼴이다 */
export const loginUrl = ({ url, local }) => `${local ? LOCAL_LOGIN_URL : LOGIN_URL}?redirect_uri=${encodeURIComponent(url)}`;
