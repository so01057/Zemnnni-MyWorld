import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

/* 게이트웨이에 블로그 라우트가 생기기 전까지 로컬에서는 Go 서버(8085)로 바로 보낸다.
   .env.development 의 VITE_GATEWAY_URL 이 비어 있으면 /api/v1/blog 요청이 이 프록시를 탄다. */
export default defineConfig({
  plugins: [react()],
  resolve: {
    dedupe: ['react', 'react-dom'],
  },
  server: {
    proxy: {
      '/api/v1/blog': process.env.BLOG_API_TARGET || 'http://localhost:8085',
    },
  },
});
