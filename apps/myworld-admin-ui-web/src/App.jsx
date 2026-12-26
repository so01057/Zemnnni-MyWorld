/**
 * @작성자 : jaemin.shin
 * @파일명 : App
 * @작성일 : 2026-06-18
 * @설명 : myworld 운영 관리자 포털 — 로그인 세션·ADMIN 확인·탭 전환만 맡고, 탭별 화면과 서버 호출은
 *        features/·api/에 둔다(U-1). 토큰은 메모리에만 두고 공용 API 클라이언트로 Gateway에 Bearer 통신한다.
 */
import { useMemo, useState } from 'react';
import {
  AppHeader, OnboardingGuide, ScrollFade, ThemeColorPicker, ThemeModeControl, useAccentColor, useAuthSession, useThemePreference,
  darkenHex, hasRole, LoginRequired, redirectToLogin, resolveAccentColor,
} from '@myworld/ui-common';
import { ADMIN_TABS, ADMIN_TOUR_STEPS, AUTH_UI_URL, GATEWAY_URL } from './constants.js';
import { createAdminApi } from './api/adminApi.js';
import UsersTab from './features/users/UsersTab.jsx';
import ServicesTab from './features/services/ServicesTab.jsx';
import MonitoringTab from './features/monitoring/MonitoringTab.jsx';
import IconsTab from './features/icons/IconsTab.jsx';
import SettingsTab from './features/settings/SettingsTab.jsx';
import PoliciesTab from './features/policies/PoliciesTab.jsx';

export default function App() {
  const { accessToken, checking, isLoggedIn, loginStalled, loginUnverified, retryLogin, api, logout } = useAuthSession(GATEWAY_URL);
  const adminApi = useMemo(() => createAdminApi(api), [api]);
  const [accentColor, handleChangeAccentColor] = useAccentColor(GATEWAY_URL, accessToken, 'adminAccentColor');
  /* 화면 테마(시스템/라이트/다크)는 계정 단위 설정이다. 훅이 <html>에 data-theme과 color-scheme을 붙인다.
     토큰이 없으면 서버를 부르지 않고, 설정 API가 실패하면 SYSTEM으로 동작한다.
     아래 이른 return들보다 먼저 불러 훅 순서를 지킨다 */
  const { mode: themeMode, resolved: resolvedTheme, setMode: setThemeMode } = useThemePreference({ accessToken, api });
  const [activeTab, setActiveTab] = useState('accounts');
  const [accountsReloadKey, setAccountsReloadKey] = useState(0);

  if (checking || !isLoggedIn) {
    return <LoginRequired checking={checking} stalled={loginStalled} unverified={loginUnverified} onRetry={retryLogin} onLogin={() => redirectToLogin(AUTH_UI_URL)} />;
  }

  if (!hasRole(accessToken, 'ADMIN')) {
    return (
      <div style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', height: '100vh', flexDirection: 'column', gap: '1rem', color: 'var(--color-text-2)' }}>
        <div style={{ fontSize: '2rem' }}>🔒</div>
        <div style={{ fontSize: '1.1rem', fontWeight: 600 }}>접근 권한이 없습니다</div>
        <div style={{ fontSize: '0.9rem' }}>ADMIN 계정만 이용할 수 있습니다.</div>
        <button style={{ marginTop: '0.5rem', padding: '8px 20px', cursor: 'pointer' }} onClick={() => redirectToLogin(AUTH_UI_URL)}>
          다른 계정으로 로그인
        </button>
      </div>
    );
  }

  /* 로그아웃 후 토큰이 비면 위의 !isLoggedIn 분기가 로그인 화면으로 보낸다 */
  const handleLogout = () => logout();

  const handleBrandClick = () => {
    setActiveTab('accounts');
    setAccountsReloadKey((k) => k + 1);
  };

  const primaryColor = resolveAccentColor(accentColor, resolvedTheme === 'dark');

  return (
    <div
      className="app-layout"
      style={{ '--color-primary': primaryColor, '--color-primary-hover': darkenHex(primaryColor) }}
    >
      <AppHeader
        logo="W"
        serviceName="Admin"
        activeService="admin"
        onBrandClick={handleBrandClick}
        center={
          <ScrollFade as="nav" className="header-nav-tabs" aria-label="관리 메뉴" data-tour="nav-tabs">
            {ADMIN_TABS.map((tab) => (
              <button
                key={tab.key}
                className={`nav-tab${activeTab === tab.key ? ' active' : ''}`}
                onClick={() => setActiveTab(tab.key)}
              >
                {tab.label}
              </button>
            ))}
          </ScrollFade>
        }
        moreActions={[{ key: 'logout', label: '로그아웃', onClick: handleLogout }]}
        moreChildren={
          <div className="admin-more-settings">
            <ThemeModeControl mode={themeMode} onChange={setThemeMode} className="admin-theme-mode" />
            <ThemeColorPicker accentColor={accentColor} onChange={handleChangeAccentColor} />
          </div>
        }
      >
        <OnboardingGuide steps={ADMIN_TOUR_STEPS} />
        <div className="header-badge">Console ACTIVE</div>
      </AppHeader>

      <main className="app-main">
        {activeTab === 'accounts' && <UsersTab key={accountsReloadKey} adminApi={adminApi} />}
        {activeTab === 'services' && <ServicesTab adminApi={adminApi} />}
        {activeTab === 'gateway' && <MonitoringTab adminApi={adminApi} />}
        {activeTab === 'icons' && <IconsTab adminApi={adminApi} accessToken={accessToken} />}
        {activeTab === 'policies' && <PoliciesTab adminApi={adminApi} />}
        {activeTab === 'settings' && <SettingsTab adminApi={adminApi} />}
      </main>

      <footer className="app-footer">
        © 2026 <strong>myworld</strong> Platform · Admin Portal
      </footer>
    </div>
  );
}
