/**
 * @파일명 : postApi
 * @설명 : 관리자 글 API(/api/v1/blog/admin/...). api는 useAuthSession이 만든 토큰 붙은 클라이언트다.
 *        화면 없이 테스트할 수 있게 공용 모듈을 들이지 않고 클라이언트를 받아서 쓴다.
 */
export const BLOG_BASE = '/api/v1/blog';
const ADMIN = `${BLOG_BASE}/admin`;

export const postAdminApi = (api) => ({
  list: ({ status, page = 0, size = 20 } = {}) =>
    api.get(`${ADMIN}/posts`, { query: { status: status || undefined, page, size } }),
  get: (postId) => api.get(`${ADMIN}/posts/${encodeURIComponent(postId)}`),
  create: (input) => api.post(`${ADMIN}/posts`, input),
  update: (postId, input) => api.put(`${ADMIN}/posts/${encodeURIComponent(postId)}`, input),
  /* publishDate(YYYY-MM-DD)를 비우면 서버가 처음 발행일을 지키고, 처음 발행이면 오늘로 정한다 */
  setStatus: (postId, status, publishDate) =>
    api.put(`${ADMIN}/posts/${encodeURIComponent(postId)}/status`, publishDate ? { status, publishDate } : { status }),
  statuses: () => api.get(`${ADMIN}/post-statuses`),
  categories: () => api.get(`${ADMIN}/categories`),
  series: () => api.get(`${ADMIN}/series`),
});

/* 글 본문의 이미지 상대 경로가 붙는 곳. 공개 글 응답의 assetBase와 같은 규칙이다 */
export const assetPath = (slug) => `${BLOG_BASE}/assets/${slug}/`;
