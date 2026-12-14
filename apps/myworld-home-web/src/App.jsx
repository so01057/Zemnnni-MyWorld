/**
 * @작성자 : jaemin.shin
 * @파일명 : App
 * @작성일 : 2026-06-29
 * @설명 : zemnnni.com 홈 포털 — 서비스 디렉터리 + 사이트맵
 */
import React, { useState, useEffect } from 'react';

const API_URL = import.meta.env.VITE_API_URL ?? 'https://api.zemnnni.com';

const CATEGORY_LABEL = {
  finance: '금융 · 투자',
  career:  '커리어',
  dev:     '개발',
  system:  '시스템',
};

const STATUS_META = {
  ACTIVE:       { label: '운영 중',    color: '#12B76A' },
  MAINTENANCE:  { label: '점검 중',    color: '#F79009' },
  COMING_SOON:  { label: '준비 중',    color: '#6941C6' },
};

export default function App() {
  const [services, setServices] = useState([]);
  const [loading, setLoading]   = useState(true);
  const [failed, setFailed]     = useState(false);
  const [darkMode, setDarkMode] = useState(() => window.matchMedia('(prefers-color-scheme: dark)').matches);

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

  const theme = darkMode ? dark : light;

  return (
    <div style={{ ...theme.bg, minHeight: '100vh', fontFamily: "'Pretendard', -apple-system, sans-serif" }}>
      {/* 헤더 */}
      <header style={{ ...theme.header, position: 'sticky', top: 0, zIndex: 100 }}>
        <div style={{ ...wrap, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, padding: '0 24px', height: 60 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
            <span style={logo}>W</span>
            <span style={{ ...theme.text, fontWeight: 800, fontSize: '1.1rem', letterSpacing: '-0.03em' }}>myworld</span>
          </div>
          <button onClick={() => setDarkMode(d => !d)} style={{ ...theme.btn, minHeight: 36, padding: '6px 12px', fontSize: '0.85rem', cursor: 'pointer' }}>
            {darkMode ? '☀ 라이트' : '☾ 다크'}
          </button>
        </div>
      </header>

      {/* 히어로 */}
      <section style={{ ...wrap, padding: '72px 24px 56px', textAlign: 'center' }}>
        <div style={{ display: 'inline-block', background: darkMode ? '#1e2a3a' : '#EFF8FF', color: '#3182F6', border: '1px solid rgba(49,130,246,0.2)', borderRadius: 20, padding: '5px 16px', fontSize: '0.78rem', fontWeight: 600, marginBottom: 20 }}>
          zemnnni.com
        </div>
        <h1 style={{ ...theme.text, fontSize: 'clamp(2rem, 5vw, 3rem)', fontWeight: 800, letterSpacing: '-0.04em', lineHeight: 1.2, marginBottom: 16 }}>
          개인 서비스 포털
        </h1>
        <p style={{ ...theme.sub, fontSize: '1.05rem', lineHeight: 1.7, maxWidth: 560, margin: '0 auto' }}>
          투자 관리부터 포트폴리오, 개발 도구까지 — zemnnni.com의 모든 서비스를 한곳에서.
        </p>
      </section>

      {/* 서비스 카드 */}
      <section style={{ ...wrap, padding: '0 24px 64px' }}>
        {loading ? (
          <div style={{ textAlign: 'center', ...theme.sub, padding: '48px 0' }}>서비스를 불러오는 중...</div>
        ) : failed ? (
          <div role="alert" style={{ textAlign: 'center', ...theme.sub, padding: '48px 0' }}>
            <p style={{ marginBottom: 16 }}>서비스 목록을 불러오지 못했습니다. 잠시 후 다시 시도해 주세요.</p>
            <button onClick={loadServices} style={{ ...theme.btn, minHeight: 40, padding: '8px 18px', fontSize: '0.9rem', fontWeight: 600, cursor: 'pointer' }}>다시 시도</button>
          </div>
        ) : (
          Object.entries(grouped).map(([cat, list]) => (
            <div key={cat} style={{ marginBottom: 48 }}>
              <h2 style={{ ...theme.text, fontSize: '0.78rem', fontWeight: 700, letterSpacing: '0.08em', textTransform: 'uppercase', marginBottom: 20, opacity: 0.5 }}>
                {CATEGORY_LABEL[cat] ?? cat}
              </h2>
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(280px, 1fr))', gap: 16 }}>
                {list.map(s => <ServiceCard key={s.id} s={s} theme={theme} darkMode={darkMode} />)}
              </div>
            </div>
          ))
        )}
      </section>

      {/* 사이트맵 */}
      <section style={{ ...theme.sitemap, borderTop: `1px solid ${theme.border}` }}>
        <div style={{ ...wrap, padding: '48px 24px' }}>
          <h2 style={{ ...theme.text, fontSize: '0.9rem', fontWeight: 700, marginBottom: 24, opacity: 0.6 }}>사이트맵</h2>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: '32px 64px' }}>
            {Object.entries(grouped).map(([cat, list]) => (
              <div key={cat}>
                <p style={{ ...theme.sub, fontSize: '0.75rem', fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.06em', marginBottom: 10 }}>
                  {CATEGORY_LABEL[cat] ?? cat}
                </p>
                {list.map(s => (
                  <div key={s.id} style={{ marginBottom: 6 }}>
                    <a href={s.url} target="_blank" rel="noopener noreferrer"
                      style={{ ...theme.link, fontSize: '0.88rem', display: 'flex', alignItems: 'center', gap: 6, textDecoration: 'none' }}>
                      <span>{s.icon}</span>{s.name}
                      {s.status !== 'ACTIVE' && (
                        <span style={{ fontSize: '0.7rem', color: STATUS_META[s.status]?.color, fontWeight: 600 }}>
                          {STATUS_META[s.status]?.label}
                        </span>
                      )}
                    </a>
                  </div>
                ))}
              </div>
            ))}
          </div>
        </div>
      </section>

      <footer style={{ borderTop: `1px solid ${theme.border}`, padding: '20px 24px', textAlign: 'center' }}>
        <p style={{ ...theme.sub, fontSize: '0.8rem' }}>© 2026 <strong style={theme.text}>myworld</strong> · zemnnni.com · jaemin.shin</p>
      </footer>
    </div>
  );
}

function ServiceCard({ s, theme, darkMode }) {
  const statusInfo = STATUS_META[s.status] ?? STATUS_META.ACTIVE;
  const isActive = s.status === 'ACTIVE';
  return (
    <a href={s.url} target="_blank" rel="noopener noreferrer" style={{ textDecoration: 'none' }}>
      <div style={{
        ...theme.card,
        padding: '24px',
        borderRadius: 16,
        border: `1px solid ${theme.border}`,
        display: 'flex',
        flexDirection: 'column',
        gap: 12,
        transition: 'transform 0.15s, box-shadow 0.15s',
        cursor: isActive ? 'pointer' : 'default',
        opacity: isActive ? 1 : 0.6,
      }}
        onMouseEnter={e => { if (isActive) { e.currentTarget.style.transform = 'translateY(-2px)'; e.currentTarget.style.boxShadow = darkMode ? '0 8px 24px rgba(0,0,0,0.4)' : '0 8px 24px rgba(0,0,0,0.08)'; } }}
        onMouseLeave={e => { e.currentTarget.style.transform = ''; e.currentTarget.style.boxShadow = ''; }}
      >
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
          <span style={{ fontSize: '2rem', lineHeight: 1 }}>{s.icon}</span>
          <span style={{ fontSize: '0.72rem', fontWeight: 600, color: statusInfo.color, background: darkMode ? 'rgba(255,255,255,0.06)' : 'rgba(0,0,0,0.04)', padding: '3px 8px', borderRadius: 20 }}>
            {statusInfo.label}
          </span>
        </div>
        <div>
          <p style={{ ...theme.text, fontWeight: 700, fontSize: '1rem', marginBottom: 4 }}>{s.name}</p>
          <p style={{ ...theme.sub, fontSize: '0.85rem', lineHeight: 1.6 }}>{s.description}</p>
        </div>
        <p style={{ ...theme.link, fontSize: '0.78rem', marginTop: 'auto' }}>{s.url.replace('https://', '')}</p>
      </div>
    </a>
  );
}

/* ── 테마 ── */
const wrap = { maxWidth: 1100, margin: '0 auto' };
const logo = { width: 28, height: 28, borderRadius: 7, background: 'linear-gradient(135deg,#3182F6,#7C3AED)', display: 'inline-flex', alignItems: 'center', justifyContent: 'center', color: '#fff', fontWeight: 800, fontSize: '0.85rem' };

const light = {
  bg:      { background: '#FAFAFA', color: '#191F28' },
  header:  { background: 'rgba(250,250,250,0.85)', backdropFilter: 'blur(12px)', borderBottom: '1px solid #E5E8EB' },
  card:    { background: '#fff' },
  sitemap: { background: '#F3F4F6' },
  text:    { color: '#191F28' },
  sub:     { color: '#4E5968' },
  link:    { color: '#3182F6' },
  btn:     { background: '#F2F4F6', border: 'none', borderRadius: 8, color: '#4E5968' },
  border:  '#E5E8EB',
};

const dark = {
  bg:      { background: '#0D1117', color: '#E5E8EB' },
  header:  { background: 'rgba(13,17,23,0.85)', backdropFilter: 'blur(12px)', borderBottom: '1px solid #21262D' },
  card:    { background: '#161B22' },
  sitemap: { background: '#0D1117' },
  text:    { color: '#E5E8EB' },
  sub:     { color: '#8B95A1' },
  link:    { color: '#58A6FF' },
  btn:     { background: '#21262D', border: 'none', borderRadius: 8, color: '#8B95A1' },
  border:  '#21262D',
};
