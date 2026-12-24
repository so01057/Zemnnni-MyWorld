#!/usr/bin/env node
/*
 * 화면 e2e(scripts/e2e-screens.mjs)가 앱 하나의 Vite dev 서버를 띄울 때 쓴다. vite CLI 와 같지만 의존성 캐시 폴더를 서버마다 따로 준다.
 *
 *   node scripts/e2e-vite-server.mjs <앱 폴더> <포트> <캐시 폴더>
 *
 * 왜: 장면이 많은 앱(yuunnmy)은 묶음마다 서버를 하나씩, 같은 앱 폴더에서 동시에 띄운다. vite CLI 는 캐시 폴더를 고를 수 없어
 * 모두 <앱>/node_modules/.vite 하나를 썼고, 서버들이 저마다 의존성을 다시 묶어 그 폴더를 통째로 바꿔 놓았다. 그러면 한 서버가
 * 기억하는 묶음과 디스크의 묶음이 어긋나 React 가 두 벌 읽히고("Invalid hook call") 그 서버의 화면은 끝날 때까지 비었다(T-65).
 * 앱의 vite.config.js 는 그대로 읽는다. VITE_* 환경 변수도 CLI 처럼 process.env 에서 읽는다.
 */
import { createServer } from 'vite';

const [appDir, port, cacheDir] = process.argv.slice(2);
if (!appDir || !Number(port) || !cacheDir) {
  console.error('사용법: node scripts/e2e-vite-server.mjs <앱 폴더> <포트> <캐시 폴더>');
  process.exit(2);
}

const server = await createServer({ root: appDir, cacheDir, server: { port: Number(port), strictPort: true } });
await server.listen();
server.printUrls();
