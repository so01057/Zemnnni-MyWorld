/**
 * @파일명 : api
 * @설명 : 블로그 API. 전부 공개 경로라 토큰 없이 부른다. 댓글은 닉네임과 비밀번호로 쓰고 고친다. 응답은 서버가 이미 정리한 값(날짜 문구, 목차)을 그대로 쓴다.
 */
import { ApiError, createApiClient } from '@myworld/ui-common';

export const GATEWAY_URL = import.meta.env.VITE_GATEWAY_URL ?? 'http://localhost:8080';
const BASE = '/api/v1/blog';

const client = createApiClient({ baseUrl: GATEWAY_URL });

export const blogApi = {
  posts: ({ category, tag, series, page = 0, size = 10 } = {}) =>
    client.get(`${BASE}/posts`, { query: { category: category || undefined, tag: tag || undefined, series: series || undefined, page, size } }),
  post: (slug) => client.get(`${BASE}/posts/${encodeURIComponent(slug)}`),
  categories: () => client.get(`${BASE}/categories`),
  tags: () => client.get(`${BASE}/tags`),
  series: () => client.get(`${BASE}/series`),
  comments: (slug) => client.get(`${BASE}/posts/${encodeURIComponent(slug)}/comments`),
  writeComment: (slug, input) => client.post(`${BASE}/posts/${encodeURIComponent(slug)}/comments`, input),
  editComment: (id, password, body) => client.put(`${BASE}/comments/${encodeURIComponent(id)}`, { password, body }),
  deleteComment: (id, password) => client.delete(`${BASE}/comments/${encodeURIComponent(id)}`, { body: { password } }),
};

/* 서버가 준 경로(/api/v1/blog/...)를 절대 주소로 바꾼다 */
export const absolute = (path) => `${GATEWAY_URL}${path}`;

/* 학습용 순수 md를 파일로 내려받는다. 다른 출처라 <a download>가 안 먹으므로 blob으로 받는다 */
export async function downloadMarkdown(markdownUrl, slug) {
  const res = await fetch(absolute(markdownUrl));
  if (!res.ok) throw new ApiError({ status: res.status });
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = `${slug}.md`;
  a.click();
  URL.revokeObjectURL(url);
}
