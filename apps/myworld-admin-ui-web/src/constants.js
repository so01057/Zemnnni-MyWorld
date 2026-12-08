/**
 * @작성자 : zemnnni
 * @파일명 : constants
 * @작성일 : 2026-10-28
 * @설명 : 관리자 포털 설정·상수(서버 주소, 탭, 아이콘 관리 대상 앱, 온보딩 단계)
 */

export const GATEWAY_URL = import.meta.env.VITE_GATEWAY_URL ?? 'http://localhost:8080';
export const AUTH_URL = import.meta.env.VITE_AUTH_URL ?? 'http://localhost:8080';
export const AUTH_UI_URL = import.meta.env.VITE_AUTH_UI_URL ?? 'http://localhost:5175';

export const ADMIN_TABS = [
  { key: 'accounts', label: '계정 관리' },
  { key: 'services', label: '서비스 관리' },
  { key: 'gateway', label: 'Gateway 모니터링' },
  { key: 'icons', label: '아이콘 관리' },
  { key: 'settings', label: '시스템 설정' },
];

/* 설정 탭에서 고를 서비스 — 모두 같은 규격(GET {path}, PUT {path}/{key})으로 설정을 내준다.
   새 서비스가 설정을 내주면 여기에 한 줄 더한다 */
export const SETTING_SERVICES = [
  { key: 'auth', label: '로그인·계정', path: '/api/v1/users/admin/settings' },
  { key: 'blog', label: '블로그', path: '/api/v1/blog/admin/settings' },
];

/* 웹앱 아이콘 관리 대상 - myworld-auth의 ALLOWED_APP_KEYS와 동일하게 유지 */
export const ICON_APPS = [
  { key: 'plan', label: 'myworld Plan' },
  { key: 'invest', label: 'myworld Invest' },
  { key: 'portfolio', label: 'myworld Portfolio' },
];

/* 온보딩 가이드 — 실제 화면 흐름 순서대로. 대상이 없는 단계는 자동으로 건너뜀 */
export const ADMIN_TOUR_STEPS = [
  {
    selector: '[data-tour="nav-tabs"]',
    title: '관리 영역',
    description: '계정 관리, 서비스 관리, Gateway 모니터링, 아이콘 관리, 시스템 설정 탭을 오가며 전체 시스템을 관리할 수 있어요.',
  },
  {
    selector: '[data-tour="stats-grid"]',
    title: '계정 현황 요약',
    description: '전체·활성·관리자 계정 수를 한눈에 확인할 수 있어요.',
  },
  {
    selector: '[data-tour="new-account-form"]',
    title: '신규 계정 등록',
    description: '여기서 로그인 아이디와 비밀번호를 입력해 새 계정을 직접 만들 수 있어요.',
  },
  {
    selector: '[data-tour="account-table"]',
    title: '전체 계정 관리',
    description: '계정별 권한·등급·사용 여부를 여기서 확인하고 변경할 수 있어요.',
  },
];
