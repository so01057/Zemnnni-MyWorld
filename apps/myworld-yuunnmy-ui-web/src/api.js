/**
 * @파일명 : api
 * @설명 : yuunnmy 정회원·사용 신청·블로그 주인용 리뷰 API. api는 useAuthSession이 만든 토큰 붙은 클라이언트다.
 *        사진 바이트는 createApiClient가 받지 못하므로 @myworld/ui-common AuthorizedImage(useAuthorizedImage)가 직접 fetch한다.
 */
export const GATEWAY_URL = import.meta.env.VITE_GATEWAY_URL ?? 'http://localhost:8080';
export const AUTH_UI_URL = import.meta.env.VITE_AUTH_UI_URL ?? 'http://localhost:5173';

const MEMBERSHIP = '/api/v1/yuunnmy/membership';
const ACCESS = '/api/v1/yuunnmy/access';
const REVIEW = '/api/v1/yuunnmy/review';
const BASE = `${REVIEW}/reviews`;
const ADMIN = `${REVIEW}/admin`;
const id = (value) => encodeURIComponent(value);

export const membershipApi = (api) => ({
  status: () => api.get(`${MEMBERSHIP}/status`),
  join: () => api.post(`${MEMBERSHIP}/join`),
});

/* 사용 신청(누구나)과 관리자 승인(ADMIN만). 관리자 화면 밖에서는 admin 쪽을 부르지 않는다 */
export const accessApi = (api) => ({
  mine: () => api.get(`${ACCESS}/requests/me`),
  apply: (note) => api.post(`${ACCESS}/requests`, { note }),
  requests: (status) => api.get(`${ACCESS}/admin/requests?status=${id(status)}`),
  approve: (requestId) => api.post(`${ACCESS}/admin/requests/${id(requestId)}/approve`),
  reject: (requestId) => api.post(`${ACCESS}/admin/requests/${id(requestId)}/reject`),
  members: () => api.get(`${ACCESS}/admin/members`),
  revoke: (userId) => api.post(`${ACCESS}/admin/members/${id(userId)}/revoke`),
});

export const reviewApi = (api) => ({
  /* 고를 수 있는 포스팅 컨셉(ACTIVE) [{ id, name, description, sort }]. 프롬프트는 오지 않는다 */
  concepts: () => api.get(`${REVIEW}/concepts`),
  /* 네이버 지역 검색 [{ name, category, address, roadAddress, mapx, mapy, link }] 5개까지. 키가 없으면 503 REVIEW030 */
  places: (query) => api.get(`${REVIEW}/places?query=${id(query)}`),
  /* 고를 수 있는(켜진) 협찬처 [{ sponsorId, name, linkUrl, sponsorText, bannerUrl }] 순서대로(T-40ao) */
  sponsors: () => api.get(`${REVIEW}/sponsors`),
  list: () => api.get(BASE),
  /* 사진이 없으면 서버가 photos를 빼고 주므로 빈 배열로 채운다(PATCH 응답처럼 사진이 없는 응답과 가르기 위해) */
  get: (reviewId) => api.get(`${BASE}/${id(reviewId)}`).then((r) => r && { ...r, photos: r.photos ?? [] }),
  create: (body) => api.post(BASE, body),
  update: (reviewId, body) => api.patch(`${BASE}/${id(reviewId)}`, body),
  uploadPhoto: (reviewId, file) => {
    const form = new FormData();
    form.append('file', file);
    return api.post(`${BASE}/${id(reviewId)}/photos`, form);
  },
  reorderPhotos: (reviewId, photoIds) => api.patch(`${BASE}/${id(reviewId)}/photos/order`, { photoIds }),
  updateCaption: (reviewId, photoId, caption) => api.patch(`${BASE}/${id(reviewId)}/photos/${id(photoId)}`, { caption }),
  /* 사진 메뉴 지정(T-40bd): body는 lib/photoMenu.js photoMenuBody. 응답은 사진 하나(menu 포함) */
  updatePhotoMenu: (reviewId, photoId, body) => api.patch(`${BASE}/${id(reviewId)}/photos/${id(photoId)}`, body),
  deletePhoto: (reviewId, photoId) => api.delete(`${BASE}/${id(reviewId)}/photos/${id(photoId)}`),
  startDraft: (reviewId) => api.post(`${BASE}/${id(reviewId)}/drafts`),
  drafts: (reviewId) => api.get(`${BASE}/${id(reviewId)}/drafts`),
  draft: (reviewId, version) => api.get(`${BASE}/${id(reviewId)}/drafts/${version}`),
  saveDraft: (reviewId, version, body) => api.put(`${BASE}/${id(reviewId)}/drafts/${version}`, body),
  confirmDraft: (reviewId, version) => api.post(`${BASE}/${id(reviewId)}/drafts/${version}/confirm`),
});

/*
 * 데스크톱 앱 오토 포스팅 배포본(정회원). latest는 { version, fileName, byteSize, sha256, note, createdAt, url }, 없으면 404 REVIEW035.
 * zip 바이트는 createApiClient가 받지 못하므로 화면이 url(latest.url, 게이트웨이 상대경로)을 Authorization을 붙여 직접 fetch한다(lib/autopost.js)
 */
export const DESKTOP_FILE_PATH = `${REVIEW}/desktop-releases/latest/file`;

export const desktopApi = (api) => ({
  latest: () => api.get(`${REVIEW}/desktop-releases/latest`),
});

/* 관리자(ADMIN만): 컨셉, 말투 가이드, 수집, 협찬처. 관리자 화면 밖에서는 부르지 않는다 */
export const adminApi = (api) => ({
  concepts: () => api.get(`${ADMIN}/concepts`),
  createConcept: (body) => api.post(`${ADMIN}/concepts`, body),
  updateConcept: (conceptId, body) => api.put(`${ADMIN}/concepts/${id(conceptId)}`, body),
  archiveConcept: (conceptId) => api.post(`${ADMIN}/concepts/${id(conceptId)}/archive`),
  orderConcepts: (conceptIds) => api.put(`${ADMIN}/concepts/order`, { conceptIds }),
  guides: () => api.get(`${ADMIN}/style-guides`),
  guide: (version) => api.get(`${ADMIN}/style-guides/${id(version)}`),
  approveGuide: (version) => api.post(`${ADMIN}/style-guides/${id(version)}/approve`),
  generateGuide: () => api.post(`${ADMIN}/style-guides`, {}),
  guideRuns: () => api.get(`${ADMIN}/style-guide-runs`),
  collect: () => api.post(`${ADMIN}/collect`, {}),
  collectRuns: () => api.get(`${ADMIN}/collect-runs`),
  /* 협찬처(T-40ao). 목록은 꺼진 것까지, 켜진 것이 순서대로 먼저. 고치기는 보낸 칸만 */
  sponsors: () => api.get(`${ADMIN}/sponsors`),
  createSponsor: (body) => api.post(`${ADMIN}/sponsors`, body),
  updateSponsor: (sponsorId, body) => api.patch(`${ADMIN}/sponsors/${id(sponsorId)}`, body),
  uploadBanner: (sponsorId, file) => {
    const form = new FormData();
    form.append('file', file);
    return api.put(`${ADMIN}/sponsors/${id(sponsorId)}/banner`, form);
  },
  deleteBanner: (sponsorId) => api.delete(`${ADMIN}/sponsors/${id(sponsorId)}/banner`),
});

/* 협찬처 배너 바이트(정회원). 초안 sponsorBanner 블록은 sponsorId만 주므로 화면이 주소를 만든다. AuthorizedImage가 받는다 */
export const sponsorBannerPath = (sponsorId) => `${REVIEW}/sponsors/${id(sponsorId)}/banner`;

/* 서버가 준 상대경로(/api/v1/yuunnmy/...)를 게이트웨이 절대 주소로 */
export const absolute = (path) => (!path || /^https?:\/\//.test(path) ? path : `${GATEWAY_URL}${path}`);
