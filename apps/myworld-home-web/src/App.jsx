/**
 * @작성자 : jaemin.shin
 * @파일명 : App
 * @작성일 : 2026-06-29
 * @설명 : zemnnni.com 홈 포털 — 서비스 디렉터리 + 사이트맵.
 *        누구나 로그인 없이 본다. SSO 세션은 조용히 한 번 확인해서, 로그인한 경우에만 더보기에 개발자 센터와 로그아웃을 보인다.
 *        /developer는 개발자 센터(developer/DeveloperPage.jsx)를 그린다.
 */
import React, { useState, useEffect } from 'react';
import { useAuthSession, useThemePreference } from '@myworld/ui-common';
import { API_URL } from './config.js';
import SiteHeader from './SiteHeader.jsx';
import DeveloperPage from './developer/DeveloperPage.jsx';
import { DEVELOPER_PATH, isDeveloperPath } from './developer/apiKeys.js';

const CATEGORY_LABEL = {
  finance: '금융 · 투자',
  career:  '커리어',
  dev:     '개발',
  system:  '시스템',
  life:    '생활',
};

/* 상태 글자색은 index.css의 --status-* 토큰이 라이트·다크마다 4.5:1 이상으로 정한다 */
const STATUS_META = {
  ACTIVE:      { label: '운영 중', tone: 'active' },
  MAINTENANCE: { label: '점검 중', tone: 'maintenance' },
  COMING_SOON: { label: '준비 중', tone: 'soon' },
};

const DEVELOPER_ACTION = { key: 'developer', label: '개발자 센터', onClick: () => window.location.assign(DEVELOPER_PATH) };

export default function App() {
  return isDeveloperPath(window.location.pathname) ? <DeveloperPage /> : <HomePage />;
}

function HomePage() {
  const [services, setServices] = useState([]);
  const [loading, setLoading]   = useState(true);
  const [failed, setFailed]     = useState(false);
  const session = useAuthSession(API_URL);
  /* 화면 테마는 계정 설정 하나를 모든 앱이 함께 쓴다. 로그인 전이나 설정 API가 실패하면 시스템 설정과 마지막 캐시를 따른다 */
  const theme = useThemePreference({ accessToken: session.accessToken, api: session.api });

  /* 실패를 빈 목록처럼 두면 서비스 카드 자리가 아무 말 없이 비어 보였다. 실패는 문구와 다시 시도로 알린다 */
  const loadServices = () => {
    setLoading(true);
    setFailed(false);
    fetch(`${API_URL}/api/v1/portal/services`)
      .then(r => { if (!r.ok) throw new Error(String(r.status)); return r.json(); })
      .then(j => setServices(j.data ?? []))
      .catch(() => setFailed(true))
      .finally(() => setLoading(false));
  };

  useEffect(loadServices, []);

  /* 카테고리별 그룹핑 */
  const grouped = services.reduce((acc, s) => {
    const cat = s.category || 'etc';
    if (!acc[cat]) acc[cat] = [];
    acc[cat].push(s);
    return acc;
  }, {});

  return (
    <div className="home-layout">
      <SiteHeader session={session} theme={theme} actions={[DEVELOPER_ACTION]} />

      <main>
        {/* 히어로 */}
        <section className="home-wrap home-hero">
          <span className="home-chip">zemnnni.com</span>
          <h1 className="home-title">개인 서비스 포털</h1>
          <p className="home-lead">
            투자 관리부터 포트폴리오, 개발 도구까지 — zemnnni.com의 모든 서비스를 한곳에서.
          </p>
        </section>

        {/* 서비스 카드 */}
        <section className="home-wrap home-services">
          {loading ? (
            <div className="home-state">서비스를 불러오는 중...</div>
          ) : failed ? (
            <div role="alert" className="home-state">
              <p>서비스 목록을 불러오지 못했습니다. 잠시 후 다시 시도해 주세요.</p>
              <button type="button" className="home-retry" onClick={loadServices}>다시 시도</button>
            </div>
          ) : (
            Object.entries(grouped).map(([cat, list]) => (
              <div key={cat} className="home-group">
                <h2 className="home-group-title">{CATEGORY_LABEL[cat] ?? cat}</h2>
                <div className="home-grid">
                  {list.map(s => <ServiceCard key={s.id} s={s} />)}
                </div>
              </div>
            ))
          )}
        </section>

        {/* 사이트맵 */}
        <section className="home-sitemap">
          <div className="home-wrap home-sitemap-inner">
            <h2 className="home-sitemap-title">사이트맵</h2>
            <div className="home-sitemap-cols">
              {Object.entries(grouped).map(([cat, list]) => (
                <div key={cat}>
                  <p className="home-sitemap-cat">{CATEGORY_LABEL[cat] ?? cat}</p>
                  <ul className="home-sitemap-list">
                    {list.map(s => (
                      <li key={s.id}>
                        <a href={s.url} target="_blank" rel="noopener noreferrer" className="home-sitemap-link">
                          <span aria-hidden="true">{s.icon}</span>{s.name}
                          {s.status !== 'ACTIVE' && STATUS_META[s.status] && (
                            <span className="home-status-text">
                              {STATUS_META[s.status].label}
                            </span>
                          )}
                        </a>
                      </li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          </div>
        </section>
      </main>

      <footer className="home-footer">
        <p>© 2026 <strong>myworld</strong> · zemnnni.com · jaemin.shin</p>
      </footer>
    </div>
  );
}

function ServiceCard({ s }) {
  const statusInfo = STATUS_META[s.status] ?? STATUS_META.ACTIVE;
  const isActive = s.status === 'ACTIVE';
  return (
    <a href={s.url} target="_blank" rel="noopener noreferrer" className={`home-card${isActive ? '' : ' is-inactive'}`}>
      <div className="home-card-top">
        <span className="home-card-icon" aria-hidden="true">{s.icon}</span>
        <span className={`home-status tone-${statusInfo.tone}`}>{statusInfo.label}</span>
      </div>
      <div>
        <p className="home-card-name">{s.name}</p>
        <p className="home-card-desc">{s.description}</p>
      </div>
      <p className="home-card-url">{s.url.replace('https://', '')}</p>
    </a>
  );
}
