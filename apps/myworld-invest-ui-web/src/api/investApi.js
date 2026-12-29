/**
 * @작성자 : zemnnni
 * @파일명 : investApi
 * @작성일 : 2026-10-28
 * @설명 : invest 앱 서버 호출 모음. 공용 API 클라이언트(useAuthSession의 api)를 받아 경로만 정한다.
 *        성공이면 data, 실패면 ApiError(message = 서버 detail)를 던진다.
 *        대시보드 실시간 스트림(SSE)은 응답을 끝까지 열어 두고 읽어서 여기에 두지 않는다(DASHBOARD_STREAM_PATH만 공유,
 *        연결은 dashboard/dashboardStream.js).
 */

const INVEST = '/api/v1/invest';
const BROKER_KEYS = `${INVEST}/broker-keys`;
const MANUAL_HOLDINGS = `${INVEST}/manual-holdings`;
const DIVIDENDS = `${INVEST}/dividends`;
const NOTIF = `${INVEST}/notification`;
const stockPath = (stockCode) => `${INVEST}/stocks/${encodeURIComponent(stockCode)}`;

export const DASHBOARD_STREAM_PATH = `${INVEST}/dashboard/stream`;
/* 종목 검색어의 글자 수. 서버(myworld-invest internal/stock의 maxQuery)와 같다. 넘으면 서버가 400을 준다 */
export const SEARCH_QUERY_MAX = 150;

export function createInvestApi(api) {
  return {
    getDashboard: () => api.get(`${INVEST}/dashboard`),

    /* 거래내역 한 쪽(50건까지). 첫 쪽은 { types }, 다음 쪽은 { cursor }만 보낸다. 아래 셋도 options.signal로 끊는다 */
    listTransactions: (query, options) => api.get(`${INVEST}/transactions`, { ...options, query }),
    getDividendSummary: (year, options) => api.get(`${DIVIDENDS}/summary`, { ...options, query: { year } }),
    listDividends: (query, options) => api.get(DIVIDENDS, { ...options, query }),
    listMarketIndicators: (options) => api.get(`${INVEST}/market/indicators`, options),

    listBrokerKeys: () => api.get(BROKER_KEYS),
    createBrokerKey: (body) => api.post(BROKER_KEYS, body),
    updateBrokerKey: (id, body) => api.put(`${BROKER_KEYS}/${id}`, body),
    updateBrokerKeyNickname: (id, nickname) => api.patch(`${BROKER_KEYS}/${id}/nickname`, { nickname }),
    deleteBrokerKey: (id) => api.delete(`${BROKER_KEYS}/${id}`),
    /* 토스 키의 계좌 목록: accountSeq, 계좌 종류 이름(name), 계좌번호 끝 네 자리(tail)만 온다. options.signal로 끊는다 */
    listBrokerKeyAccounts: (id, options) => api.get(`${BROKER_KEYS}/${encodeURIComponent(id)}/accounts`, options),

    listManualHoldings: () => api.get(MANUAL_HOLDINGS),
    createManualHolding: (body) => api.post(MANUAL_HOLDINGS, body),
    /* 보낸 칸만 바꾼다. body.expectedStockCode(보고 있던 종목)가 저장된 종목과 다르면 409 INV028이다. options.signal로 끊는다 */
    patchManualHolding: (id, body, options) => api.patch(`${MANUAL_HOLDINGS}/${encodeURIComponent(id)}`, body, options),
    deleteManualHolding: (id) => api.delete(`${MANUAL_HOLDINGS}/${encodeURIComponent(id)}`),

    searchStocks: (q, limit) => api.get(`${INVEST}/stocks/search`, { query: { q, limit } }),
    getStockChart: (stockCode, period) => api.get(`${stockPath(stockCode)}/chart`, { query: { period } }),
    getStockPrice: (stockCode) => api.get(`${stockPath(stockCode)}/price`),
    getStockDetail: (stockCode) => api.get(`${stockPath(stockCode)}/detail`),

    listNotificationSettings: () => api.get(`${NOTIF}/settings`),
    createNotificationSetting: (body) => api.post(`${NOTIF}/settings`, body),
    updateNotificationSetting: (id, body) => api.put(`${NOTIF}/settings/${id}`, body),
    deleteNotificationSetting: (id) => api.delete(`${NOTIF}/settings/${id}`),
    sendTestNotification: (id) => api.post(`${NOTIF}/settings/${id}/test`),
    upsertWatch: (settingId, body) => api.post(`${NOTIF}/settings/${settingId}/watchlist`, body),
    deleteWatch: (settingId, watchId) => api.delete(`${NOTIF}/settings/${settingId}/watchlist/${watchId}`),
    getKakaoAuthUrl: () => api.get(`${NOTIF}/kakao/auth-url`),
    disconnectKakao: () => api.post(`${NOTIF}/kakao/disconnect`),

    getMyIcon: (appKey) => api.get('/api/v1/users/me/icon', { query: { app: appKey } }),
  };
}
