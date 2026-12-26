/**
 * @파일명 : navigation
 * @설명 : 창 안에서 열어도 되는 주소와 기본 브라우저로 넘길 주소를 가른다.
 */
import { isLoopbackHost, parseUrl } from './config.js';

/* MyWorld 화면들(*.zemnnni.com). 로그인 화면과 게이트웨이가 여기 있다 */
const HOME_DOMAIN = 'zemnnni.com';
/* 소셜 로그인이 거치는 주소. 로그인 제공자를 더하면 여기에 더한다 */
const LOGIN_HOSTS = ['kauth.kakao.com', 'accounts.kakao.com', 'accounts.google.com'];

/* "다시 시도"가 가는 주소. 안내 페이지(src/offline/offline.js)가 이 주소로 가면 main 이 알림 화면을 다시 부른다 */
export const RETRY_URL = 'myworld-notify://retry';

/*
 * 창 안에서 열어도 되면 true. https 의 허용 목록만이고, 개발용 로컬 주소로 띄웠을 때(local)는 loopback 의 http 도 된다.
 * 계정 정보가 든 주소(https://zemnnni.com@evil.example)는 호스트를 속이는 꼴이라 받지 않는다.
 */
export function isAllowedInApp(value, { local = false } = {}) {
  const url = parseUrl(value);
  if (!url || url.username || url.password) return false;
  const host = url.hostname.toLowerCase();
  if (local && isLoopbackHost(host) && (url.protocol === 'http:' || url.protocol === 'https:')) return true;
  if (url.protocol !== 'https:') return false;
  return host === HOME_DOMAIN || host.endsWith(`.${HOME_DOMAIN}`) || LOGIN_HOSTS.includes(host);
}

/* 기본 브라우저로 열 주소. http·https 만 넘기고 나머지(file:, javascript:, 다른 앱을 여는 주소)는 null 로 버린다 */
export function externalTarget(value) {
  const url = parseUrl(value);
  if (!url || (url.protocol !== 'http:' && url.protocol !== 'https:')) return null;
  return url.href;
}

export const isLoginProvider = (value) => LOGIN_HOSTS.includes(parseUrl(value)?.hostname.toLowerCase());

/* 권한을 요청한 곳이 알림 화면 자신인지 */
export function isSameOrigin(value, origin) {
  const url = parseUrl(value);
  return Boolean(url) && url.origin === origin;
}
