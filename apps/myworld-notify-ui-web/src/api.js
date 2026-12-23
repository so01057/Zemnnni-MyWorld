/**
 * @파일명 : api
 * @설명 : 알림 API(docs/reference/services/notify.md)와 화면이 쓰는 주소. api는 useAuthSession이 만든 토큰 붙은 클라이언트다.
 */
const env = import.meta.env;

export const GATEWAY_URL = env.VITE_GATEWAY_URL ?? 'http://localhost:8080';
export const AUTH_UI_URL = env.VITE_AUTH_UI_URL ?? 'http://localhost:5173';

/*
 * 알림의 service → 그 서비스 화면 주소. 알림을 누르면 이 주소 + path로 간다(lib/link.js).
 * system은 서비스 화면이 따로 없어 홈으로 간다. 주소가 비어 있으면 그 service의 알림은 누를 수 없다.
 */
export const SERVICE_URLS = {
  plan: env.VITE_PLAN_UI_URL ?? '',
  invest: env.VITE_INVEST_UI_URL ?? '',
  portfolio: env.VITE_PORTFOLIO_UI_URL ?? '',
  blog: env.VITE_BLOG_UI_URL ?? '',
  yuunnmy: env.VITE_YUUNNMY_UI_URL ?? '',
  system: env.VITE_HOME_URL ?? '',
};

const BASE = '/api/v1/notify';
const id = (value) => encodeURIComponent(value);

export const notifyApi = (api) => ({
  /* { unreadCount, rooms: [{ service, unreadCount, last: { id, title, occurredAt } }] } 마지막 알림이 새로운 방부터 */
  rooms: () => api.get(`${BASE}/rooms`),
  /* 새것부터 { items, hasNext, nextBefore }. before를 주면 그 id보다 오래된 쪽 */
  notifications: (service, before) => api.get(`${BASE}/rooms/${id(service)}/notifications`, { query: { before } }),
  /* upTo까지(포함) 읽음으로. { service, unreadCount } */
  read: (service, upTo) => api.post(`${BASE}/rooms/${id(service)}/read`, { upTo }),
  /* 없거나 남의 것이면 404 COMMON404 */
  remove: (notificationId) => api.delete(`${BASE}/notifications/${id(notificationId)}`),
});
