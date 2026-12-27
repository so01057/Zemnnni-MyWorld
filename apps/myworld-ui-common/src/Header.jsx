import { useState, useEffect, useId, useRef } from 'react';
import { focusLeft, rovingIndex } from './rovingIndex.js';
import { handleMoreMenuKey, isDangerAction, isOutsidePress, moreMenuSections, pendingLabelOf } from './moreMenu.js';
import PendingStatus from './PendingStatus.jsx';
import { placeToast } from './toastElement.js';
import { usePendingActions } from './usePendingActions.js';
import './themeTokens.css';
import './header.css';

const SERVICES = [
  { key: 'admin',     mark: 'A', name: 'Admin',     href: 'https://admin.zemnnni.com' },
  { key: 'portfolio', mark: 'P', name: 'Portfolio', href: 'https://portfolio.zemnnni.com' },
  { key: 'invest',    mark: 'I', name: 'Invest',    href: 'https://invest.zemnnni.com' },
  { key: 'plan',      mark: 'P', name: 'Plan',      href: 'https://plan.zemnnni.com' },
  { key: 'blog',      mark: 'B', name: 'Blog',      href: 'https://blog.zemnnni.com' },
  { key: 'notify',    mark: 'N', name: '알림',      href: 'https://notify.zemnnni.com' },
];

function GridIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" aria-hidden="true">
      <rect x="2" y="2" width="5" height="5" rx="1" />
      <rect x="9" y="2" width="5" height="5" rx="1" />
      <rect x="2" y="9" width="5" height="5" rx="1" />
      <rect x="9" y="9" width="5" height="5" rx="1" />
    </svg>
  );
}

function CheckIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.75" aria-hidden="true">
      <path d="M3.5 8.5l3 3 6-7" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}

/**
 * @파일명 : Header
 * @설명 : myworld 공통 앱 헤더 컴포넌트
 *
 * Props:
 *   logo             — 브랜드 로고 단일 글자 (예: 'I', 'P', 'W') - logoIconUrl 없거나 로드 실패 시 폴백
 *   logoIconUrl      — 사용자/관리자가 업로드한 커스텀 앱 아이콘 URL (선택). 있으면 로고 자리에
 *                      이 이미지를 대신 표시하고, 로드 실패 시 자동으로 logo 글자로 되돌아간다.
 *   serviceName      — 서비스 태그 텍스트 (예: 'Invest', 'Portfolio', 'Admin')
 *   activeService    — 현재 활성 서비스 키 ('admin' | 'portfolio' | 'invest' | 'plan' | 'blog' | 'notify')
 *   onBrandClick     — 브랜드 클릭 핸들러 (선택)
 *   darkMode         — 다크모드 여부 (선택, 제공 시 "⋯ 더보기" 안에 토글 항목 자동 추가)
 *   onToggleDarkMode — 다크모드 토글 핸들러 (선택)
 *   center           — 헤더 중앙 슬롯 (예: 탭 네비게이션)
 *   children         — 헤더 오른쪽에 항상 노출되는 컨트롤. 온보딩 가이드처럼 화면 크기와
 *                      무관하게 항상 보여야 하는 것, 또는 서비스 핵심 CTA/실시간 상태 배지처럼
 *                      "더보기"에 숨기면 안 되는 것만 여기 둔다.
 *   moreActions      — [{ key?, label, onClick, disabled?, dataTour?, danger?, pendingLabel? }] 형태의 텍스트 버튼 목록.
 *                      더보기 메뉴 맨 아래, 구분선 밑에 그린다(로그아웃, 회원 탈퇴 같은 계정 동작).
 *                      dataTour를 주면 버튼에 data-tour 속성으로 그대로 붙어서 OnboardingGuide
 *                      selector('[data-tour="..."]')로 이 안의 항목도 가리킬 수 있음.
 *                      danger(선택)를 주면 오류색 글자로 그린다. 주지 않으면 key 'withdraw'만 오류색이다.
 *                      onClick이 Promise를 돌려주면(로그아웃처럼 서버 요청을 기다리는 동작) 메뉴를 연 채로 두고, 끝날 때까지
 *                      그 버튼을 pendingLabel(로그아웃은 "로그아웃하는 중…")로 바꿔 다시 눌리지 않게 한다(aria-disabled라 포커스는 남는다).
 *                      false로 끝나거나 실패하면 메뉴와 포커스를 그대로 두고, 그 밖에는 메뉴를 닫는다.
 *   moreChildren     — 다크모드 토글과 함께 moreActions 위(설정 묶음)에 그린다. "⋯ 더보기" 드롭다운 안에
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
  const menuBtnRef = useRef(null);
  const menuId = useId();

  /* logoIconUrl이 바뀌면(예: 방금 새 아이콘을 업로드) 이전 URL에서의 로드 실패 여부를 초기화 */
  const [iconFailed, setIconFailed] = useState(false);
  useEffect(() => { setIconFailed(false); }, [logoIconUrl]);

  const [moreOpen, setMoreOpen] = useState(false);
  const [moreClosing, setMoreClosing] = useState(false);
  const moreRef = useRef(null);
  const moreBtnRef = useRef(null);
  const moreMenuRef = useRef(null);
  const moreMenuId = useId();

  const actionKey = (action) => action.key ?? action.label;
  const { pendingKeys, isRunning, run } = usePendingActions();
  const pendingAction = moreActions.find((action) => pendingKeys.includes(actionKey(action)));
  const runAction = (action) => {
    const key = actionKey(action);
    if (isRunning(key)) return;
    const running = run(key, action.onClick);
    if (!running) { closeMore(); return; }
    running.then((ok) => { if (ok && moreMenuRef.current) closeMore({ fromLostFocus: true }); });
  };

  useEffect(() => {
    const handler = (e) => {
      if (isOutsidePress(menuRef.current, e.target)) setMenuOpen(false);
    };
    document.addEventListener('mousedown', handler);
    return () => document.removeEventListener('mousedown', handler);
  }, []);

  /* Escape로 닫으면 포커스를 메뉴 버튼으로 돌려 키보드 사용자가 위치를 잃지 않게 한다 */
  useEffect(() => {
    if (!menuOpen) return;
    const onKey = (e) => {
      if (e.key !== 'Escape') return;
      setMenuOpen(false);
      menuBtnRef.current?.focus();
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [menuOpen]);

  /* 위아래 화살표·Home·End로 항목 사이를 옮긴다. 메뉴가 열린 채 버튼에서 ArrowDown이면 첫 항목으로 들어간다 */
  const onMenuKeyDown = (e) => {
    if (!menuOpen || !menuRef.current) return;
    const items = Array.from(menuRef.current.querySelectorAll('.svc-menu-item'));
    const next = rovingIndex(e.key, items.indexOf(document.activeElement), items.length, 'vertical');
    if (next === null) return;
    e.preventDefault();
    items[next]?.focus();
  };

  /* Tab으로 메뉴 밖(다음 헤더 컨트롤 등)으로 나가면 닫는다 */
  const onMenuBlur = (e) => {
    if (menuOpen && focusLeft(menuRef.current, e.relatedTarget)) setMenuOpen(false);
  };

  const closeMore = ({ fromLostFocus = false } = {}) => {
    setMoreClosing(true);
    setTimeout(() => {
      /* 메뉴와 함께 사라질 항목에 포커스가 있으면 더보기 버튼으로 옮긴다. 누른 항목이 먼저 사라져(로그아웃 뒤의 홈) body로 빠진 것도 옮긴다.
         바깥을 눌러 body로 간 포커스는 그대로 둔다 */
      const active = document.activeElement;
      if (moreMenuRef.current?.contains(active) || (fromLostFocus && active === document.body)) moreBtnRef.current?.focus();
      setMoreOpen(false);
      setMoreClosing(false);
    }, 140);
  };

  useEffect(() => {
    if (!moreOpen) return;
    const handler = (e) => {
      if (isOutsidePress(moreRef.current, e.target)) closeMore();
    };
    document.addEventListener('mousedown', handler);
    return () => document.removeEventListener('mousedown', handler);
  }, [moreOpen]);

  /* 폰 폭에서 떠 있는 toast가 메뉴를 가리지 않게 자리를 다시 잡는다 */
  useEffect(() => { placeToast(); }, [moreOpen]);

  /* 더보기 메뉴도 Escape로 닫고 포커스를 더보기 버튼으로 돌린다 */
  useEffect(() => {
    if (!moreOpen) return;
    const onKey = (e) => {
      handleMoreMenuKey(e, { close: closeMore, focusButton: () => moreBtnRef.current?.focus() });
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [moreOpen]);

  return (
    <header className="app-header">
      <div className="header-inner">

        {/* 왼쪽: 서비스 전환 + 브랜드 */}
        <div className="header-left">
          <div className="svc-menu-wrap" ref={menuRef} onKeyDown={onMenuKeyDown} onBlur={onMenuBlur}>
            <button
              ref={menuBtnRef}
              type="button"
              className="svc-menu-btn"
              onClick={() => setMenuOpen(v => !v)}
              aria-label="서비스 전환"
              aria-haspopup="true"
              aria-expanded={menuOpen}
              aria-controls={menuId}
              title="서비스 전환"
            ><GridIcon /></button>
            {menuOpen && (
              <nav id={menuId} className="svc-menu-dropdown" aria-label="서비스">
                <ul className="svc-menu-list">
                  {SERVICES.map(svc => {
                    const current = activeService === svc.key;
                    return (
                      <li key={svc.key}>
                        <a
                          href={svc.href}
                          className={`svc-menu-item${current ? ' svc-active' : ''}`}
                          aria-current={current ? 'page' : undefined}
                          onClick={() => setMenuOpen(false)}
                        >
                          <span className="svc-menu-mark" aria-hidden="true">{svc.mark}</span>
                          <span className="svc-menu-name">{svc.name}</span>
                          {current && <span className="svc-menu-check"><CheckIcon /></span>}
                        </a>
                      </li>
                    );
                  })}
                </ul>
              </nav>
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
        {center && <div className="header-center">{center}</div>}

        {/* 오른쪽: 항상 노출되는 컨트롤 + 유틸리티는 전부 "더보기"로 모음 */}
        <div className="header-controls">
          {children}

          {(onToggleDarkMode || moreActions.length > 0 || moreChildren) && (
            <div className="header-more-wrap" ref={moreRef} data-menu-root>
              <button
                ref={moreBtnRef}
                type="button"
                className="app-header-icon-btn header-more-btn"
                onClick={() => (moreOpen ? closeMore() : setMoreOpen(true))}
                aria-label="더보기"
                aria-expanded={moreOpen}
                aria-controls={moreOpen ? moreMenuId : undefined}
                title="더보기"
              >⋯</button>
              {moreOpen && (
                <div id={moreMenuId} className={`header-more-dropdown${moreClosing ? ' closing' : ''}`} ref={moreMenuRef}>
                  {moreMenuSections({
                    hasDarkToggle: Boolean(onToggleDarkMode),
                    hasChildren: Boolean(moreChildren),
                    actionCount: moreActions.length,
                  }).map((section) => {
                    if (section === 'darkToggle') return (
                      <button key="darkToggle" type="button" onClick={() => { onToggleDarkMode(); closeMore(); }}>
                        {darkMode ? '☀ 라이트 모드' : '☾ 다크 모드'}
                      </button>
                    );
                    if (section === 'children') return (
                      <div key="children" className="header-more-children">{moreChildren}</div>
                    );
                    if (section === 'divider') return (
                      <div key="divider" className="header-more-divider" role="separator" />
                    );
                    return moreActions.map((action) => {
                      const pending = pendingKeys.includes(actionKey(action));
                      return (
                        <button
                          key={actionKey(action)}
                          type="button"
                          className={isDangerAction(action) ? 'header-more-danger' : undefined}
                          data-tour={action.dataTour}
                          onClick={() => runAction(action)}
                          disabled={action.disabled}
                          aria-disabled={pending || undefined}
                          aria-busy={pending || undefined}
                        >
                          {pending ? pendingLabelOf(action) : action.label}
                        </button>
                      );
                    });
                  })}
                </div>
              )}
            </div>
          )}
        </div>

      </div>
      <PendingStatus label={pendingAction ? pendingLabelOf(pendingAction) : ''} />
    </header>
  );
}
