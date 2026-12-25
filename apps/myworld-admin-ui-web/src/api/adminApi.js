/**
 * @작성자 : zemnnni
 * @파일명 : adminApi
 * @작성일 : 2026-10-28
 * @설명 : 관리자 포털 서버 호출 모음. 공용 API 클라이언트(useAuthSession의 api)를 받아 경로만 정한다.
 *        성공이면 data, 실패면 ApiError(code·detail·traceId)를 던진다.
 */
import { GATEWAY_URL } from '../constants.js';

const USERS = '/api/v1/users';
const PORTAL_SERVICES = '/api/v1/portal/services';

export const appIconPath = (appKey) => `/api/v1/users/admin/apps/${appKey}/icon`;

export function createAdminApi(api) {
  return {
    /* 페이지 단위 목록: { items, page, size, hasNext, totalElements, totalPages } (page는 0부터) */
    listUsers: ({ page = 0, size = 20, keyword } = {}) => api.get(USERS, { query: { page, size, keyword: keyword || undefined } }),
    getUserSummary: () => api.get(`${USERS}/summary`),
    createUser: ({ loginId, password, nickname }) => api.post(USERS, { loginId, password, nickname }),
    changeUserRole: (userId, role) => api.patch(`${USERS}/${userId}/role`, undefined, { query: { role } }),
    toggleUserStatus: (userId) => api.patch(`${USERS}/${userId}/toggle-status`),
    deleteUser: (userId) => api.delete(`${USERS}/${userId}`),

    /* 숨긴 서비스까지 전체. 공개 목록(PORTAL_SERVICES)은 보이는 서비스만 주므로 관리자 전용 경로로 읽는다 */
    listServices: () => api.get(`${PORTAL_SERVICES}/all`),
    createService: (body) => api.post(PORTAL_SERVICES, body),
    updateService: (id, body) => api.put(`${PORTAL_SERVICES}/${id}`, body),
    deleteService: (id) => api.delete(`${PORTAL_SERVICES}/${id}`),

    getAppIcon: (appKey) => api.get(appIconPath(appKey)),
    resetAppIcon: (appKey) => api.delete(appIconPath(appKey)),

    /* 서비스별 등급·접근 정책 (portfolio, invest, plan 공통 모양) */
    listGrades: (svc) => api.get(`/api/v1/${svc}/admin/grades`),
    createGrade: (svc, body) => api.post(`/api/v1/${svc}/admin/grades`, body),
    updateGrade: (svc, code, body) => api.put(`/api/v1/${svc}/admin/grades/${encodeURIComponent(code)}`, body),
    deleteGrade: (svc, code) => api.delete(`/api/v1/${svc}/admin/grades/${encodeURIComponent(code)}`),
    listPolicies: (svc) => api.get(`/api/v1/${svc}/admin/access-policies`),
    createPolicy: (svc, body) => api.post(`/api/v1/${svc}/admin/access-policies`, body),
    updatePolicy: (svc, id, body) => api.put(`/api/v1/${svc}/admin/access-policies/${encodeURIComponent(id)}`, body),
    deletePolicy: (svc, id) => api.delete(`/api/v1/${svc}/admin/access-policies/${encodeURIComponent(id)}`),
    refreshPolicies: (svc) => api.post(`/api/v1/${svc}/admin/access-policies/refresh`),

    /* 서비스 공용 설정 규격: path는 constants의 SETTING_SERVICES에서 고른다 */
    listSettings: (path) => api.get(path),
    updateSetting: (path, key, value) => api.put(`${path}/${encodeURIComponent(key)}`, { value }),

    /* 헬스체크 — 실패를 예외 대신 false로.
       게이트웨이 자신의 /health 는 라우트가 아니라 CORS 헤더가 붙지 않아 브라우저가 늘 막았다(항상 OFFLINE).
       CORS가 붙는 라우트 /auth/health 를 부르고, 응답이 오기만 하면(뒤의 auth가 502여도) 게이트웨이는 살아 있다 */
    isGatewayUp: async () => {
      try {
        await fetch(`${GATEWAY_URL}/auth/health`);
        return true;
      } catch {
        return false;
      }
    },
    isAuthServerUp: async () => {
      try {
        await api.get(USERS);
        return true;
      } catch {
        return false;
      }
    },
  };
}
