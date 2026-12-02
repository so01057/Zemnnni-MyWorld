/**
 * @작성자 : zemnnni
 * @파일명 : portfolioApi
 * @작성일 : 2026-10-28
 * @설명 : portfolio 앱 서버 호출 모음. 공용 API 클라이언트(useAuthSession의 api)를 받아 경로만 정한다.
 *        성공이면 data, 실패면 ApiError(message = 서버 detail)를 던진다.
 */

const PORTFOLIOS = '/api/v1/portfolios';
const JOB_SYNC = '/api/v1/job-sync';
const PREFERENCES = '/api/v1/users/me/preferences';

export function createPortfolioApi(api, { syncHttpUrl } = {}) {
  return {
    joinMembership: () => api.post('/api/v1/membership/join'),

    listPortfolios: () => api.get(PORTFOLIOS),
    createPortfolio: (body) => api.post(PORTFOLIOS, body),
    updatePortfolio: (id, body) => api.put(`${PORTFOLIOS}/${id}`, body),
    togglePortfolio: (id) => api.patch(`${PORTFOLIOS}/${id}/toggle-status`),
    deletePortfolio: (id) => api.delete(`${PORTFOLIOS}/${id}`),

    listTechStacks: () => api.get('/api/v1/tech-stacks'),
    listCodes: (groupCode) => api.get(`/api/v1/codes/${groupCode}`),

    getPreferences: () => api.get(PREFERENCES),
    updatePreferences: (body) => api.put(PREFERENCES, body),
    getMyIcon: (appKey) => api.get('/api/v1/users/me/icon', { query: { app: appKey } }),

    getJobProfile: () => api.get(`${JOB_SYNC}/profile`),
    getJobHistory: () => api.get(`${JOB_SYNC}/history`),
    saveJobProfile: (summary) => api.put(`${JOB_SYNC}/profile`, { summary }),

    /* 이력서 동기화 서버(별도 주소) — 응답이 ApiResponse가 아니라 { sessionId, error } 그대로 */
    startSync: (siteCode) => api.post(`${syncHttpUrl}/sync/start`, { siteCode }),
  };
}
