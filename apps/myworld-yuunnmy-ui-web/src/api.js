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
  /* 고를 수 있는 협찬 코드 템플릿(켜진 것) [{ templateId, name }]. HTML은 오지 않는다(T-40dd) */
  sponsorTemplates: () => api.get(`${REVIEW}/sponsor-templates`),
  /* 네이버 지역 검색 [{ name, category, address, roadAddress, mapx, mapy, link }] 5개까지. 키가 없으면 503 REVIEW030 */
  places: (query) => api.get(`${REVIEW}/places?query=${id(query)}`),
  /* 주소 검색 [{ address, roadAddress, building, mapx, mapy }] 5개까지. 지도 키가 없으면 503 REVIEW048(가게 검색 키와 서로 독립) */
  placesByAddress: (query) => api.get(`${REVIEW}/places/address?query=${id(query)}`),
  list: (options) => api.get(BASE, options),
  /* options는 요청을 끊을 { signal }(선택, lib/draftStart.js withDeadlines) */
  /* 사진이 없으면 서버가 photos를 빼고 주므로 빈 배열로 채운다(PATCH 응답처럼 사진이 없는 응답과 가르기 위해) */
  get: (reviewId, options) => api.get(`${BASE}/${id(reviewId)}`, options).then((r) => r && { ...r, photos: r.photos ?? [] }),
  create: (body, options) => api.post(BASE, body, options),
  update: (reviewId, body, options) => api.patch(`${BASE}/${id(reviewId)}`, body, options),
  /* 리뷰 지우기(T-40cy): 사진·초안까지 모두. 200 { reviewId, filesRemovedYn, warning }. 만드는 중이면 409 REVIEW017 */
  deleteReview: (reviewId) => api.delete(`${BASE}/${id(reviewId)}`),
  uploadPhoto: (reviewId, file) => {
    const form = new FormData();
    form.append('file', file);
    return api.post(`${BASE}/${id(reviewId)}/photos`, form);
  },
  reorderPhotos: (reviewId, photoIds) => api.patch(`${BASE}/${id(reviewId)}/photos/order`, { photoIds }),
  updateCaption: (reviewId, photoId, caption) => api.patch(`${BASE}/${id(reviewId)}/photos/${id(photoId)}`, { caption }),
  /* 사진 메뉴 지정(T-40bd): body는 lib/photoMenu.js photoMenuBody. 응답은 사진 하나(menu 포함) */
  updatePhotoMenu: (reviewId, photoId, body) => api.patch(`${BASE}/${id(reviewId)}/photos/${id(photoId)}`, body),
  /* 사진 종류(kind)·넣기/빼기(use) 고치기(T-40bk). body는 lib/photoGroups.js photoKindBody·photoUseBody. 응답은 사진 하나 */
  updatePhoto: (reviewId, photoId, body) => api.patch(`${BASE}/${id(reviewId)}/photos/${id(photoId)}`, body),
  /* 사진 분석 다시(T-40bk): 분석을 지우고 백그라운드로 다시 읽는다. 응답은 사진 목록(분석 null) */
  analyzePhotos: (reviewId) => api.post(`${BASE}/${id(reviewId)}/photos/analyze`),
  deletePhoto: (reviewId, photoId) => api.delete(`${BASE}/${id(reviewId)}/photos/${id(photoId)}`),
  startDraft: (reviewId, options) => api.post(`${BASE}/${id(reviewId)}/drafts`, undefined, options),
  drafts: (reviewId, options) => api.get(`${BASE}/${id(reviewId)}/drafts`, options),
  draft: (reviewId, version) => api.get(`${BASE}/${id(reviewId)}/drafts/${version}`),
  saveDraft: (reviewId, version, body) => api.put(`${BASE}/${id(reviewId)}/drafts/${version}`, body),
  confirmDraft: (reviewId, version) => api.post(`${BASE}/${id(reviewId)}/drafts/${version}/confirm`),
  /* DRAFT 버전 하나 지우기(T-40cy). 200과 지운 뒤의 리뷰. 확정한 버전·리뷰는 409 REVIEW012 */
  deleteDraft: (reviewId, version) => api.delete(`${BASE}/${id(reviewId)}/drafts/${version}`),
  /* 주인 의견대로 다음 버전을 백그라운드로(T-40bq). body는 lib/revise.js feedbackBody. 201과 draftingYn: Y 리뷰 */
  reviseDraft: (reviewId, version, body) => api.post(`${BASE}/${id(reviewId)}/drafts/${version}/revise`, body),
});

/*
 * 데스크톱 앱 오토 포스팅 배포본(정회원). latest는 { version, fileName, byteSize, sha256, note, createdAt, url }, 없으면 404 REVIEW035.
 * zip 바이트는 createApiClient가 받지 못하므로 화면이 url(latest.url, 게이트웨이 상대경로)을 Authorization을 붙여 직접 fetch한다(lib/autopost.js)
 */
export const DESKTOP_FILE_PATH = `${REVIEW}/desktop-releases/latest/file`;

export const desktopApi = (api) => ({
  latest: () => api.get(`${REVIEW}/desktop-releases/latest`),
});

/* 관리자(ADMIN만): 컨셉, 협찬 코드 템플릿, 말투 가이드, 수집. 관리자 화면 밖에서는 부르지 않는다 */
export const adminApi = (api) => ({
  concepts: () => api.get(`${ADMIN}/concepts`),
  createConcept: (body) => api.post(`${ADMIN}/concepts`, body),
  updateConcept: (conceptId, body) => api.put(`${ADMIN}/concepts/${id(conceptId)}`, body),
  archiveConcept: (conceptId) => api.post(`${ADMIN}/concepts/${id(conceptId)}/archive`),
  orderConcepts: (conceptIds) => api.put(`${ADMIN}/concepts/order`, { conceptIds }),
  /* 협찬 코드 템플릿(T-40dd). 목록은 꺼진 것까지 html 원문 그대로 온다: 화면은 글자로만 보인다 */
  sponsorTemplates: () => api.get(`${ADMIN}/sponsor-templates`),
  createSponsorTemplate: (body) => api.post(`${ADMIN}/sponsor-templates`, body),
  updateSponsorTemplate: (templateId, body) => api.put(`${ADMIN}/sponsor-templates/${id(templateId)}`, body),
  disableSponsorTemplate: (templateId) => api.post(`${ADMIN}/sponsor-templates/${id(templateId)}/disable`),
  guides: () => api.get(`${ADMIN}/style-guides`),
  guide: (version) => api.get(`${ADMIN}/style-guides/${id(version)}`),
  approveGuide: (version) => api.post(`${ADMIN}/style-guides/${id(version)}/approve`),
  generateGuide: () => api.post(`${ADMIN}/style-guides`, {}),
  guideRuns: () => api.get(`${ADMIN}/style-guide-runs`),
  collect: () => api.post(`${ADMIN}/collect`, {}),
  collectRuns: () => api.get(`${ADMIN}/collect-runs`),
});

/* 서버가 준 상대경로(/api/v1/yuunnmy/...)를 게이트웨이 절대 주소로 */
export const absolute = (path) => (!path || /^https?:\/\//.test(path) ? path : `${GATEWAY_URL}${path}`);
