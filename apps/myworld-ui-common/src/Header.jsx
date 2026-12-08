import { useState, useEffect, useRef } from 'react';
import './header.css';

const SERVICES = [
  { key: 'admin',     icon: '🔐', name: 'Admin Portal', desc: '계정 및 권한 관리',    href: 'https://admin.zemnnni.com' },
  { key: 'portfolio', icon: '📁', name: 'Portfolio',    desc: '프로젝트 포트폴리오',  href: 'https://portfolio.zemnnni.com' },
  { key: 'invest',    icon: '📈', name: 'Invest',       desc: '투자 포트폴리오 관리', href: 'https://invest.zemnnni.com' },
  { key: 'plan',      icon: '📅', name: 'Plan',         desc: '공유 캘린더 · TODO',   href: 'https://plan.zemnnni.com' },
  { key: 'blog',      icon: '📝', name: 'Blog',         desc: '개발 블로그 (공개)',   href: 'https://blog.zemnnni.com' },
];

/**
 * @파일명 : Header
 * @설명 : myworld 공통 앱 헤더 컴포넌트
 *
 * Props:
 *   logo             — 브랜드 로고 단일 글자 (예: 'I', 'P', 'W') - logoIconUrl 없거나 로드 실패 시 폴백
 *   logoIconUrl      — 사용자/관리자가 업로드한 커스텀 앱 아이콘 URL (선택). 있으면 로고 자리에
 *                      이 이미지를 대신 표시하고, 로드 실패 시 자동으로 logo 글자로 되돌아간다.
 *   serviceName      — 서비스 태그 텍스트 (예: 'Invest', 'Portfolio', 'Admin')
 *   activeService    — 현재 활성 서비스 키 ('admin' | 'portfolio' | 'invest' | 'plan' | 'blog')
 *   onBrandClick     — 브랜드 클릭 핸들러 (선택)
 *   darkMode         — 다크모드 여부 (선택, 제공 시 "⋯ 더보기" 안에 토글 항목 자동 추가)
 *   onToggleDarkMode — 다크모드 토글 핸들러 (선택)
 *   center           — 헤더 중앙 슬롯 (예: 탭 네비게이션)
 *   children         — 헤더 오른쪽에 항상 노출되는 컨트롤. 온보딩 가이드처럼 화면 크기와
 *                      무관하게 항상 보여야 하는 것, 또는 서비스 핵심 CTA/실시간 상태 배지처럼
 *                      "더보기"에 숨기면 안 되는 것만 여기 둔다.
 *   moreActions      — [{ key?, label, onClick, disabled?, dataTour? }] 형태의 텍스트 버튼 목록.
 *                      dataTour를 주면 버튼에 data-tour 속성으로 그대로 붙어서 OnboardingGuide
 *                      selector('[data-tour="..."]')로 이 안의 항목도 가리킬 수 있음.
 *   moreChildren     — 다크모드 토글/moreActions 외에 추가로 "⋯ 더보기" 드롭다운 안에
 *                      넣고 싶은 커스텀 컨트롤(알림 벨, 테마 컬러피커 등). 화면 폭과 무관하게
 *                      항상 더보기 안에만 존재 - 헤더를 유틸리티성 버튼들로 어지럽히지 않기 위함.
 */
export default function AppHeader({
  logo, logoIconUrl, serviceName, activeService, onBrandClick,
  darkMode, onToggleDarkMode,
  center, children, moreActions = [], moreChildren,
}) {
  const [menuOpen, setMenuOpen] = useState(false);
  const menuRef = useRef(null);

  /* logoIconUrl이 바뀌면(예: 방금 새 아이콘을 업로드) 이전 URL에서의 로드 실패 여부를 초기화 */
  const [iconFailed, setIconFailed] = useState(false);
  useEffect(() => { setIconFailed(false); }, [logoIconUrl]);

  const [moreOpen, setMoreOpen] = useState(false);
  const [moreClosing, setMoreClosing] = useState(false);
  const moreRef = useRef(null);

  useEffect(() => {
    const handler = (e) => {
      if (menuRef.current && !menuRef.current.contains(e.target)) setMenuOpen(false);
    };
    document.addEventListener('mousedown', handler);
    return () => document.removeEventListener('mousedown', handler);
  }, []);

  const closeMore = () => {
    setMoreClosing(true);
    setTimeout(() => { setMoreOpen(false); setMoreClosing(false); }, 140);
  };

  useEffect(() => {
    if (!moreOpen) return;
    const handler = (e) => {
      if (moreRef.current && !moreRef.current.contains(e.target)) closeMore();
    };
    document.addEventListener('mousedown', handler);
    return () => document.removeEventListener('mousedown', handler);
  }, [moreOpen]);

  return (
    <header className="app-header">
      <div className="header-inner">

        {/* 왼쪽: 서비스 전환 + 브랜드 */}
        <div className="header-left">
          <div className="svc-menu-wrap" ref={menuRef}>
            <button
              className={`svc-menu-btn${menuOpen ? ' open' : ''}`}
              onClick={() => setMenuOpen(v => !v)}
              title="서비스 전환"
            >⊞</button>
            {menuOpen && (
              <div className="svc-menu-dropdown">
                <p className="svc-menu-label">ZEMNNNI SERVICES</p>
                {SERVICES.map(svc => (
                  <a
                    key={svc.key}
                    href={svc.href}
                    className={`svc-menu-item${activeService === svc.key ? ' svc-active' : ''}`}
                    onClick={() => setMenuOpen(false)}
                  >
                    <span className="svc-menu-icon">{svc.icon}</span>
                    <div className="svc-menu-info">
                      <p className="svc-menu-name">{svc.name}</p>
                      <p className="svc-menu-desc">{svc.desc}</p>
                    </div>
                    {activeService === svc.key && <span className="svc-menu-current">현재</span>}
                  </a>
                ))}
              </div>
            )}
          </div>

          <div
            className="brand"
            onClick={onBrandClick}
            style={onBrandClick ? { cursor: 'pointer' } : undefined}
          >
            <span className="brand-logo">
              {logoIconUrl && !iconFailed
                ? <img src={logoIconUrl} alt={serviceName} className="brand-logo-img" onError={() => setIconFailed(true)} />
                : logo}
            </span>
            <div>
              <span className="brand-name">myworld</span>
              <span className="brand-tag">{serviceName}</span>
            </div>
          </div>
        </div>

        {/* 중앙: 탭 네비게이션 등 */}
        {center}

        {/* 오른쪽: 항상 노출되는 컨트롤 + 유틸리티는 전부 "더보기"로 모음 */}
        <div className="header-controls">
          {children}

          {(onToggleDarkMode || moreActions.length > 0 || moreChildren) && (
            <div className="header-more-wrap" ref={moreRef}>
              <button
                className="app-header-icon-btn header-more-btn"
                onClick={() => (moreOpen ? closeMore() : setMoreOpen(true))}
                aria-label="더보기"
                title="더보기"
              >⋯</button>
              {moreOpen && (
                <div className={`header-more-dropdown${moreClosing ? ' closing' : ''}`}>
                  {onToggleDarkMode && (
                    <button onClick={() => { onToggleDarkMode(); closeMore(); }}>
                      {darkMode ? '☀ 라이트 모드' : '☾ 다크 모드'}
                    </button>
                  )}
                  {moreActions.map((action) => (
                    <button
                      key={action.key ?? action.label}
                      data-tour={action.dataTour}
                      onClick={() => { action.onClick?.(); closeMore(); }}
                      disabled={action.disabled}
                    >
                      {action.label}
                    </button>
                  ))}
                  {moreChildren && <div className="header-more-children">{moreChildren}</div>}
                </div>
              )}
            </div>
          )}
        </div>

      </div>
    </header>
  );
}
