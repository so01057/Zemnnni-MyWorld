/**
 * @작성자 : jaemin.shin
 * @파일명 : App
 * @작성일 : 2026-06-11
 * @설명 : myworld 개인 포트폴리오 관리 서비스
 */
import React, { useState, useEffect, useLayoutEffect, useCallback, useId, useMemo, useRef } from 'react';
import { AppHeader, DatePicker, LoginRequired, OnboardingGuide, IconUploader, ProgressBar, SegmentedControl, ThemeColorPicker, ThemeModeControl, useThemePreference, useMediaQuery, ApiError, decodeJwtPayload, errorMessage, redirectToLogin, useAccentColor, useAuthSession, WithdrawalDialog, darkenHex, hexToRgba, resolveAccentColor } from '@myworld/ui-common';
import { createPortfolioApi } from './api/portfolioApi.js';
import { createCloseGuard } from './closeGuard.js';
import { logoutThenClear } from './logoutThenClear.js';
import { cardPeriod, clearedDate, createRequest, detailPeriod, formOf, updateRequest } from './portfolioForm.js';
import { createUnansweredSaves } from './unansweredSaves.js';


/* "YYYY-MM-DD" ↔ 로컬 Date. new Date("YYYY-MM-DD")는 UTC로 읽혀 하루가 밀릴 수 있어 직접 조립한다. */
function ymdToDate(s) {
  if (!s) return null;
  const [y, m, d] = s.slice(0, 10).split('-').map(Number);
  return new Date(y, m - 1, d);
}
function dateToYmd(date) {
  if (!date) return '';
  const pad = (n) => String(n).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

/* 고치기 창이 닫힌 뒤 포커스를 둘 곳. 카드는 수정 단추, 간트 줄은 줄 자체 */
function focusPortfolio(id) {
  const item = document.querySelector(`[data-portfolio-id="${id}"]`);
  (item?.querySelector('.btn-edit') ?? item)?.focus({ preventScroll: true });
}

const GATEWAY_URL    = import.meta.env.VITE_GATEWAY_URL    ?? 'http://localhost:8080';
const AUTH_UI_URL    = import.meta.env.VITE_AUTH_UI_URL    ?? 'http://localhost:5173';

/* 온보딩 가이드 — 실제 화면 흐름 순서대로. 대상이 없는 단계(빈 상태 등)는 자동으로 건너뜀 */
const STATUS_FILTER_OPTIONS = [
  { value: 'all', label: '전체' },
  { value: 'active', label: '활성' },
  { value: 'inactive', label: '비활성' },
];
const VIEW_OPTIONS = [
  { value: 'card', label: '카드' },
  { value: 'gantt', label: '간트' },
];

const PORTFOLIO_TOUR_STEPS = [
  {
    selector: '[data-tour="new-portfolio"]',
    title: '새 프로젝트 추가',
    description: '진행했던 프로젝트를 이름·기간·기술 스택과 함께 등록해보세요.',
  },
  {
    selector: '[data-tour="stats-grid"]',
    title: '통계 한눈에 보기',
    description: '전체/활성 프로젝트 수와 지금까지 사용한 기술 스택 종류를 한눈에 볼 수 있어요.',
  },
  {
    selector: '[data-tour="filter-tabs"]',
    title: '상태별 필터',
    description: '전체·활성·비활성 상태로 프로젝트를 필터링해서 볼 수 있어요.',
  },
  {
    selector: '[data-tour="view-toggle"]',
    title: '카드 / 간트 뷰',
    description: '카드형 목록과 일정이 한눈에 보이는 간트 차트 뷰를 전환할 수 있어요.',
  },
];


/* ──────────────────────────────────────────────────── */
/* 링크 편집기                                            */
/* ──────────────────────────────────────────────────── */

function LinkEditor({ links, onChange, linkTypeCodes }) {
  const addLink = () => onChange([...links, { linkType: '', linkLabel: '', linkUrl: '' }]);

  const updateLink = (idx, field, value) => {
    const next = links.map((l, i) => i === idx ? { ...l, [field]: value } : l);
    onChange(next);
  };

  const removeLink = (idx) => onChange(links.filter((_, i) => i !== idx));

  return (
    <div className="link-editor">
      {links.map((link, idx) => {
        const codeObj = linkTypeCodes.find(c => c.code === link.linkType);
        const isEtc = codeObj?.etcYn === 'Y';
        return (
          <div key={idx} className="link-editor-row">
            <select
              value={link.linkType}
              onChange={e => updateLink(idx, 'linkType', e.target.value)}
              className="form-input link-type-select"
            >
              <option value="">— 타입 —</option>
              {linkTypeCodes.map(c => (
                <option key={c.code} value={c.code}>{c.codeName}</option>
              ))}
            </select>
            {isEtc && (
              <input
                type="text"
                value={link.linkLabel}
                onChange={e => updateLink(idx, 'linkLabel', e.target.value)}
                placeholder="레이블 직접 입력"
                className="form-input link-label-input"
              />
            )}
            <input
              type="url"
              value={link.linkUrl}
              onChange={e => updateLink(idx, 'linkUrl', e.target.value)}
              placeholder="https://..."
              className="form-input link-url-input"
            />
            <button type="button" className="btn-icon btn-delete" onClick={() => removeLink(idx)} style={{ flexShrink: 0 }}>✕</button>
          </div>
        );
      })}
      <button type="button" className="btn-secondary btn-add-link" onClick={addLink}>
        + 링크 추가
      </button>
    </div>
  );
}

/* ──────────────────────────────────────────────────── */
/* 기술 스택 피커                                         */
/* ──────────────────────────────────────────────────── */

function TechStackPicker({ selected, onChange, allStacks }) {
  const [search, setSearch] = useState('');
  const [open, setOpen] = useState(false);
  const wrapperRef = useRef(null);

  useEffect(() => {
    const handleClickOutside = (e) => {
      if (wrapperRef.current && !wrapperRef.current.contains(e.target)) setOpen(false);
    };
    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, []);

  const filtered = allStacks.filter(s =>
    s.name.toLowerCase().includes(search.toLowerCase()) && !selected.includes(s.name)
  );
  const grouped = filtered.reduce((acc, s) => {
    if (!acc[s.category]) acc[s.category] = [];
    acc[s.category].push(s);
    return acc;
  }, {});
  const categoryOrder = ['Frontend', 'Backend', 'Database', 'DevOps', 'Mobile', 'Tool'];
  const orderedCategories = [
    ...categoryOrder.filter(c => grouped[c]),
    ...Object.keys(grouped).filter(c => !categoryOrder.includes(c))
  ];

  return (
    <div ref={wrapperRef} style={{ position: 'relative' }}>
      {selected.length > 0 && (
        <div className="stack-selected-wrap">
          {selected.map(name => (
            <span key={name} className="stack-tag-selected">
              {name}
              <button type="button" className="stack-tag-remove" onClick={() => onChange(selected.filter(s => s !== name))} aria-label={`${name} 제거`}>×</button>
            </span>
          ))}
        </div>
      )}
      <div style={{ position: 'relative' }}>
        <span className="search-icon" style={{ position: 'absolute', left: '14px', top: '50%', transform: 'translateY(-50%)', pointerEvents: 'none', fontSize: '0.85rem' }}>🔍</span>
        <input
          type="text"
          value={search}
          onChange={e => { setSearch(e.target.value); setOpen(true); }}
          onFocus={() => setOpen(true)}
          placeholder="기술 스택 검색 후 선택 (예: React, Spring Boot)"
          className="form-input"
          style={{ paddingLeft: 'calc(16px + 1.375rem)' }}
          autoComplete="off"
        />
      </div>
      {open && orderedCategories.length > 0 && (
        <div className="stack-dropdown">
          {orderedCategories.map(category => (
            <div key={category}>
              <div className="stack-category-label">{category}</div>
              <div className="stack-category-items">
                {grouped[category].map(stack => (
                  <button key={stack.id} type="button" className="stack-option-btn" onClick={() => { onChange([...selected, stack.name]); setSearch(''); }}>
                    {stack.name}
                  </button>
                ))}
              </div>
            </div>
          ))}
        </div>
      )}
      {open && search && orderedCategories.length === 0 && (
        <div className="stack-dropdown">
          <div style={{ padding: '12px 16px', color: 'var(--color-text-3)', fontSize: '0.85rem' }}>검색 결과가 없습니다.</div>
        </div>
      )}
    </div>
  );
}

/* ──────────────────────────────────────────────────── */
/* 상태 뱃지                                              */
/* ──────────────────────────────────────────────────── */

function StatusBadge({ useYn }) {
  return (
    <span className={`badge-status ${useYn === 'Y' ? 'active' : 'inactive'}`}>
      <span className="badge-dot" />
      {useYn === 'Y' ? '활성' : '비활성'}
    </span>
  );
}

/* ──────────────────────────────────────────────────── */
/* 포트폴리오 카드                                         */
/* ──────────────────────────────────────────────────── */

function PortfolioCard({ portfolio, onEdit, onToggle, onDelete, onClick }) {
  const stacks = portfolio.techStack
    ? portfolio.techStack.split(',').map(s => s.trim()).filter(Boolean)
    : [];

  return (
    <div className="portfolio-card" data-portfolio-id={portfolio.id} onClick={onClick}>
      {/* 상단: 이름 + 부제 + 기간 + 상태 */}
      <div className="card-top">
        <div className="card-meta">
          <div className="card-title-row">
            <h3 className="card-name">{portfolio.portfolioName}</h3>
            <StatusBadge useYn={portfolio.useYn} />
          </div>
          {portfolio.subtitle && (
            <p className="card-subtitle">{portfolio.subtitle}</p>
          )}
          <p className="card-period">{cardPeriod(portfolio)}</p>
        </div>
      </div>

      {/* 중단: 기술 스택만 표시 */}
      <div className="card-body">
        {stacks.length > 0 && (
          <div className="card-stacks">
            {stacks.map((stack, idx) => (
              <span key={idx} className="stack-badge">{stack}</span>
            ))}
          </div>
        )}
      </div>

      {/* 하단: 링크 + 액션 버튼 */}
      <div className="card-footer" onClick={e => e.stopPropagation()}>
        <div className="card-links">
          {(portfolio.links || []).map((link, i) => (
            <a key={i} href={link.linkUrl} target="_blank" rel="noopener noreferrer" className="btn-link" onClick={e => e.stopPropagation()}>
              {link.linkLabel}
            </a>
          ))}
        </div>
        <div className="card-actions">
          <button className="btn-icon btn-edit" onClick={e => { e.stopPropagation(); onEdit(portfolio); }}>수정</button>
          <button
            className={`btn-icon ${portfolio.useYn === 'Y' ? 'btn-deactivate' : 'btn-activate'}`}
            onClick={e => { e.stopPropagation(); onToggle(portfolio.id); }}
          >
            {portfolio.useYn === 'Y' ? '비활성화' : '활성화'}
          </button>
          <button className="btn-icon btn-delete" onClick={e => { e.stopPropagation(); onDelete(portfolio.id); }}>삭제</button>
        </div>
      </div>
    </div>
  );
}

/* ──────────────────────────────────────────────────── */
/* 포트폴리오 상세 모달                                    */
/* ──────────────────────────────────────────────────── */

function PortfolioDetailModal({ portfolio, onClose, onEdit, onToggle, onDelete }) {
  const stacks = portfolio.techStack
    ? portfolio.techStack.split(',').map(s => s.trim()).filter(Boolean)
    : [];

  return (
    <div className="modal-overlay" onClick={onClose}>
      <div className="modal-card" onClick={e => e.stopPropagation()} style={{ maxWidth: '640px' }}>
        <div className="modal-header">
          <div style={{ flex: 1, minWidth: 0, display: 'flex', alignItems: 'center', gap: '10px', flexWrap: 'wrap' }}>
            <h2 className="modal-title" style={{ fontSize: '1.1rem' }}>{portfolio.portfolioName}</h2>
            <StatusBadge useYn={portfolio.useYn} />
          </div>
          <button className="modal-close" onClick={onClose} style={{ marginLeft: '12px', flexShrink: 0 }}>✕</button>
        </div>

        <div className="detail-body">
          {portfolio.subtitle && (
            <div className="detail-section">
              <div className="detail-section-header">부제</div>
              <div className="detail-value">{portfolio.subtitle}</div>
            </div>
          )}

          <div className="detail-section">
            <div className="detail-section-header">기간</div>
            <div className="detail-value">{detailPeriod(portfolio)}</div>
          </div>

          {portfolio.projectRole && (
            <div className="detail-section">
              <div className="detail-section-header">역할 및 기여도</div>
              <div className="detail-value">{portfolio.projectRole}</div>
            </div>
          )}

          {stacks.length > 0 && (
            <div className="detail-section">
              <div className="detail-section-header">기술 스택</div>
              <div className="card-stacks" style={{ marginTop: '6px' }}>
                {stacks.map((s, i) => <span key={i} className="stack-badge stack-badge-lg">{s}</span>)}
              </div>
            </div>
          )}

          {portfolio.description && (
            <div className="detail-section">
              <div className="detail-section-header">프로젝트 설명</div>
              <div className="detail-value detail-desc">{portfolio.description}</div>
            </div>
          )}

          {(portfolio.links || []).length > 0 && (
            <div className="detail-section">
              <div className="detail-section-header">링크</div>
              <div className="detail-links">
                {(portfolio.links || []).map((link, i) => (
                  <a key={i} href={link.linkUrl} target="_blank" rel="noopener noreferrer" className="detail-link-btn">
                    {link.linkLabel}
                  </a>
                ))}
              </div>
            </div>
          )}
        </div>

        <div className="detail-footer">
          <div style={{ display: 'flex', gap: '8px' }}>
            <button
              className={`btn-icon ${portfolio.useYn === 'Y' ? 'btn-deactivate' : 'btn-activate'}`}
              onClick={() => { onToggle(portfolio.id); onClose(); }}
            >
              {portfolio.useYn === 'Y' ? '비활성화' : '활성화'}
            </button>
            <button className="btn-icon btn-delete" onClick={() => onDelete(portfolio.id, onClose)}>삭제</button>
          </div>
          <div style={{ display: 'flex', gap: '8px' }}>
            <button className="btn-secondary" onClick={onClose}>닫기</button>
            <button className="btn-primary" onClick={() => onEdit(portfolio)}>수정</button>
          </div>
        </div>
      </div>
    </div>
  );
}

/* ──────────────────────────────────────────────────── */
/* 간트 차트                                              */
/* ──────────────────────────────────────────────────── */

const MONTH_NAMES = ['1월','2월','3월','4월','5월','6월','7월','8월','9월','10월','11월','12월'];

function GanttChart({ portfolios, onDetail }) {
  const today = new Date();
  today.setHours(0, 0, 0, 0);

  const withDates = portfolios.filter(p => p.startDt);
  const noDates = portfolios.filter(p => !p.startDt);

  if (portfolios.length === 0) {
    return (
      <div className="empty-state">
        <p className="empty-title">검색 결과가 없습니다.</p>
      </div>
    );
  }

  if (withDates.length === 0) {
    return (
      <div className="gantt-wrapper">
        <div className="gantt-no-date-section">
          <p className="gantt-no-date-title">기간이 설정된 프로젝트가 없습니다.</p>
          <div className="gantt-no-date-list">
            {noDates.map(p => (
              <div key={p.id} className="gantt-no-date-item" data-portfolio-id={p.id} tabIndex={-1} onClick={() => onDetail(p)}>
                <span className="gantt-project-name">{p.portfolioName}</span>
                <StatusBadge useYn={p.useYn} />
              </div>
            ))}
          </div>
        </div>
      </div>
    );
  }

  const parseDate = str => { const d = new Date(str); d.setHours(0, 0, 0, 0); return d; };

  const allStarts = withDates.map(p => parseDate(p.startDt));
  const allEnds = withDates.map(p => p.endDt ? parseDate(p.endDt) : today);

  const rawMin = new Date(Math.min(...allStarts));
  const rawMax = new Date(Math.max(...allEnds));

  const timelineStart = new Date(rawMin.getFullYear(), rawMin.getMonth(), 1);
  const timelineEnd = new Date(rawMax.getFullYear(), rawMax.getMonth() + 1, 0);
  timelineEnd.setHours(0, 0, 0, 0);

  const totalDays = Math.round((timelineEnd - timelineStart) / 86400000) + 1;

  /* 월별 컬럼 계산 */
  const months = [];
  let cur = new Date(timelineStart.getFullYear(), timelineStart.getMonth(), 1);
  while (cur <= timelineEnd) {
    const nextMonth = new Date(cur.getFullYear(), cur.getMonth() + 1, 1);
    const segEnd = nextMonth <= timelineEnd ? new Date(nextMonth - 1) : timelineEnd;
    const days = Math.round((segEnd - cur) / 86400000) + 1;
    months.push({ date: new Date(cur), widthPct: (days / totalDays) * 100 });
    cur = nextMonth;
  }

  /* 월 경계선 위치(누적 %) */
  let cumLeft = 0;
  const monthBoundaries = months.map(m => { const pos = cumLeft; cumLeft += m.widthPct; return pos; });

  /* 오늘 마커 */
  const todayOffset = Math.round((today - timelineStart) / 86400000);
  const todayPct = (todayOffset / totalDays) * 100;
  const showToday = todayOffset >= 0 && todayOffset <= totalDays;

  const sorted = [...withDates].sort((a, b) => parseDate(a.startDt) - parseDate(b.startDt));

  /* 연도별 그룹핑 (2단 헤더용) */
  const yearGroups = months.reduce((acc, m) => {
    const y = m.date.getFullYear();
    if (!acc[y]) acc[y] = { year: y, widthPct: 0 };
    acc[y].widthPct += m.widthPct;
    return acc;
  }, {});
  const yearGroupsArr = Object.values(yearGroups).sort((a, b) => a.year - b.year);

  return (
    <div className="gantt-wrapper">
      <div className="gantt-container">
        {/* 헤더 — 연도 행 + 월 행 2단 구조 */}
        <div className="gantt-header-wrapper">
          {/* 연도 행 */}
          <div className="gantt-header-row gantt-year-row">
            <div className="gantt-label-col gantt-header-label-col">프로젝트</div>
            <div className="gantt-header-timeline-col">
              {yearGroupsArr.map((yg, i) => (
                <div key={i} className="gantt-year-cell" style={{ width: `${yg.widthPct}%` }}>
                  {yg.year}
                </div>
              ))}
            </div>
          </div>
          {/* 월 행 */}
          <div className="gantt-header-row gantt-month-row">
            <div className="gantt-label-col gantt-header-month-label-col" />
            <div className="gantt-header-timeline-col">
              {months.map((m, i) => (
                <div key={i} className="gantt-month-cell" style={{ width: `${m.widthPct}%` }}>
                  <span className="gantt-month-text">{m.date.getMonth() + 1}월</span>
                </div>
              ))}
            </div>
          </div>
        </div>

        {/* 데이터 행 */}
        {sorted.map(p => {
          const pStart = parseDate(p.startDt);
          const pEnd = p.endDt ? parseDate(p.endDt) : today;
          const startOff = Math.max(0, Math.round((pStart - timelineStart) / 86400000));
          const endOff = Math.min(totalDays - 1, Math.round((pEnd - timelineStart) / 86400000));
          const leftPct = (startOff / totalDays) * 100;
          const widthPct = Math.max(0.5, ((endOff - startOff + 1) / totalDays) * 100);

          return (
            <div key={p.id} className="gantt-data-row" data-portfolio-id={p.id} tabIndex={-1} onClick={() => onDetail(p)}>
              <div className="gantt-label-col">
                <span className="gantt-project-name">{p.portfolioName}</span>
                <StatusBadge useYn={p.useYn} />
              </div>
              <div className="gantt-timeline-col">
                {monthBoundaries.slice(1).map((pos, i) => (
                  <div key={i} className="gantt-grid-line" style={{ left: `${pos}%` }} />
                ))}
                {showToday && (
                  <div className="gantt-today-marker" style={{ left: `${todayPct}%` }}>
                    <div className="gantt-today-line" />
                    <div className="gantt-today-dot" />
                  </div>
                )}
                <div
                  className={`gantt-bar ${p.useYn === 'Y' ? 'gantt-bar-active' : 'gantt-bar-inactive'}${!p.endDt ? ' gantt-bar-ongoing' : ''}`}
                  style={{ left: `${leftPct}%`, width: `${widthPct}%` }}
                  title={`${p.startDt} ~ ${p.endDt || '진행 중'}`}
                >
                  <span className="gantt-bar-text">{p.portfolioName}</span>
                </div>
              </div>
            </div>
          );
        })}
      </div>

      {noDates.length > 0 && (
        <div className="gantt-no-date-section">
          <p className="gantt-no-date-title">기간 미설정 ({noDates.length}개)</p>
          <div className="gantt-no-date-list">
            {noDates.map(p => (
              <div key={p.id} className="gantt-no-date-item" data-portfolio-id={p.id} tabIndex={-1} onClick={() => onDetail(p)}>
                <span className="gantt-project-name">{p.portfolioName}</span>
                <StatusBadge useYn={p.useYn} />
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

/* ──────────────────────────────────────────────────── */
/* 포트폴리오 등록/수정 모달                                */
/* ──────────────────────────────────────────────────── */

/* 포트폴리오 등록/수정 모달 전용 온보딩 — 메인 투어와 별개로, 모달을 열었을 때만 필요한 필드 설명 */
const PORTFOLIO_MODAL_TOUR_STEPS = [
  {
    selector: '[data-tour="modal-name"]',
    title: '프로젝트 이름 (필수)',
    description: '프로젝트를 대표하는 이름만 입력하면 나머지 항목은 선택이에요.',
  },
  {
    selector: '[data-tour="modal-stack"]',
    title: '기술 스택',
    description: '검색해서 클릭하면 태그로 추가돼요. 여러 개 선택할 수 있어요.',
  },
  {
    selector: '[data-tour="modal-dates"]',
    title: '시작일 / 종료일',
    description: '종료일을 비워두면 "진행 중"인 프로젝트로 표시돼요.',
  },
  {
    selector: '[data-tour="modal-links"]',
    title: '관련 링크',
    description: 'GitHub, 배포 URL 등 프로젝트와 관련된 링크를 여러 개 추가할 수 있어요.',
  },
];

/* unsureFields()는 서버 값을 모르는 칸의 이름이다. 저장할 때마다 다시 묻는다 */
function PortfolioModal({ mode, initial, unsureFields, onClose, onSave, allStacks, linkTypeCodes }) {
  const startLabelId = useId();
  const endLabelId = useId();
  useEffect(() => {
    const handler = (e) => { if (e.key === 'Escape') onClose(); };
    document.addEventListener('keydown', handler);
    return () => document.removeEventListener('keydown', handler);
  }, [onClose]);

  /* 창을 열 때의 값. 저장할 때 이 값과 견줘 바뀐 칸만 보낸다 */
  const [opened] = useState(() => formOf(initial));
  const [name, setName] = useState(opened.name);
  const [subtitle, setSubtitle] = useState(opened.subtitle);
  const [selectedStacks, setSelectedStacks] = useState(opened.stacks);
  const [startDt, setStartDt] = useState(opened.startDt);
  const [endDt, setEndDt] = useState(opened.endDt);
  const [projectRole, setProjectRole] = useState(opened.projectRole);
  const [description, setDescription] = useState(opened.description);
  const [links, setLinks] = useState(opened.links);

  const clearWhenEmptied = (setDate) => (e) => {
    const segments = e.currentTarget.querySelectorAll('.myworld-segmented-date input');
    if (clearedDate(Array.from(segments, input => input.value))) setDate('');
  };

  const handleSubmit = (e) => {
    e.preventDefault();
    if (!name.trim()) { alert('프로젝트 이름을 입력해 주세요.'); return; }
    const form = { name, subtitle, stacks: selectedStacks, startDt, endDt, projectRole, description, links };
    const body = mode === 'create' ? createRequest(form, linkTypeCodes) : updateRequest(opened, form, linkTypeCodes, unsureFields());
    if (body) onSave(body);
    else onClose();
  };

  return (
    <div className="modal-overlay" onClick={onClose}>
      <div className="modal-card" onClick={e => e.stopPropagation()} style={{ maxWidth: '620px' }}>
        <div className="modal-header">
          <h2 className="modal-title">{mode === 'create' ? '새 포트폴리오 추가' : '포트폴리오 수정'}</h2>
          <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
            <OnboardingGuide steps={PORTFOLIO_MODAL_TOUR_STEPS} />
            <button className="modal-close" onClick={onClose}>✕</button>
          </div>
        </div>
        <form onSubmit={handleSubmit} className="form-stack">
          <div className="form-field" data-tour="modal-name">
            <label className="form-label">프로젝트 이름 *</label>
            <input type="text" value={name} onChange={e => setName(e.target.value)} placeholder="예: myworld MSA 플랫폼 구축" required className="form-input" autoFocus />
          </div>
          <div className="form-field">
            <label className="form-label">부제</label>
            <input type="text" value={subtitle} onChange={e => setSubtitle(e.target.value)} placeholder="예: Spring Boot 기반 멀티 서비스 아키텍처" className="form-input" />
          </div>
          <div className="form-field" data-tour="modal-stack">
            <label className="form-label">기술 스택</label>
            <TechStackPicker selected={selectedStacks} onChange={setSelectedStacks} allStacks={allStacks} />
          </div>
          <div className="modal-dates" data-tour="modal-dates">
            <div className="form-field" onChange={clearWhenEmptied(setStartDt)}>
              <label className="form-label" id={startLabelId}>시작일</label>
              <DatePicker mode="date" aria-labelledby={startLabelId} selected={ymdToDate(startDt)} onChange={d => setStartDt(dateToYmd(d))} />
            </div>
            <div className="form-field" onChange={clearWhenEmptied(setEndDt)}>
              <label className="form-label" id={endLabelId}>종료일 (미입력 시 진행 중)</label>
              <DatePicker mode="date" aria-labelledby={endLabelId} selected={ymdToDate(endDt)} onChange={d => setEndDt(dateToYmd(d))} />
              {endDt && (
                <button type="button" className="btn-link btn-clear-date" onClick={() => setEndDt('')}>
                  종료일 지우기 (진행 중)
                </button>
              )}
            </div>
          </div>
          <div className="form-field">
            <label className="form-label">담당 역할 및 기여도</label>
            <input type="text" value={projectRole} onChange={e => setProjectRole(e.target.value)} placeholder="예: 백엔드 API 설계 및 보안 필터 구현 (기여도 50%)" className="form-input" />
          </div>
          <div className="form-field">
            <label className="form-label">프로젝트 상세 설명</label>
            <textarea value={description} onChange={e => setDescription(e.target.value)} placeholder="프로젝트 수행 내용, 해결한 기술적 이슈 등을 적어주세요." className="form-input" style={{ minHeight: '120px', resize: 'vertical' }} />
          </div>
          <div className="form-field" data-tour="modal-links">
            <label className="form-label">링크</label>
            <LinkEditor links={links} onChange={setLinks} linkTypeCodes={linkTypeCodes} />
          </div>
          <div className="modal-footer" style={{ marginTop: '24px' }}>
            <button type="button" className="btn-secondary" onClick={onClose}>취소</button>
            <button type="submit" className="btn-primary">{mode === 'create' ? '추가하기' : '저장하기'}</button>
          </div>
        </form>
      </div>
    </div>
  );
}

/* ──────────────────────────────────────────────────── */
/* 메인 앱                                               */
/* ──────────────────────────────────────────────────── */

export default function App() {
  const [portfolios, setPortfolios] = useState([]);
  const [allStacks, setAllStacks] = useState([]);
  const [linkTypeCodes, setLinkTypeCodes] = useState([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(null);
  const [filter, setFilter] = useState('all');
  const [view, setView] = useState('card');
  const [modal, setModal] = useState(null);
  const [unanswered] = useState(createUnansweredSaves);
  const [closeGuard] = useState(() => createCloseGuard());
  const lastModal = useRef(null);
  const [showIconUploader, setShowIconUploader] = useState(false);
  const [logoIconUrl, setLogoIconUrl] = useState(null);
  const [detailPortfolio, setDetailPortfolio] = useState(null);
  const [search, setSearch] = useState('');
  /* 480px 이하에서는 상태 필터와 보기 전환을 한 줄에 폭을 채워 놓는다(.pf-view-controls) */
  const narrow = useMediaQuery('(max-width: 480px)');

  /* 액세스 토큰은 메모리(state)에만 둔다. URL 파라미터 → SSO 자동 로그인(silent) 순으로 채우고,
     만료·로그아웃 처리는 4개 앱 공용 세션 훅이 맡는다 */
  const { accessToken, checking: ssoChecking, isLoggedIn: isAuthenticated, loginStalled, loginUnverified, retryLogin, api, logout, expire: expireSession } = useAuthSession(GATEWAY_URL);
  const [showWithdrawal, setShowWithdrawal] = useState(false);
  const portfolioApi = useMemo(() => createPortfolioApi(api), [api]);
  /* 화면 테마(시스템/라이트/다크)는 계정 단위 설정이다. 훅이 <html>에 data-theme와 color-scheme을 붙이고,
     설정 API가 없거나 실패하면 SYSTEM으로 동작한다 */
  const { mode: themeMode, resolved: resolvedTheme, setMode: setThemeMode } = useThemePreference({ accessToken, api });
  const [accentColor, handleChangeAccentColor] = useAccentColor(GATEWAY_URL, accessToken, 'portfolioAccentColor');

  useEffect(() => {
    if (!isAuthenticated) return;
    portfolioApi.listTechStacks()
      .then(data => { if (Array.isArray(data)) setAllStacks(data); })
      .catch(() => {});
    portfolioApi.listCodes('LINK_TYPE')
      .then(data => { if (Array.isArray(data)) setLinkTypeCodes(data); })
      .catch(() => {});
  }, [isAuthenticated, portfolioApi]);

  /* 커스텀 아이콘이 반영되도록 manifest link를 사용자별 동적 엔드포인트로 교체.
     blob: URL은 Android WebAPK 백그라운드 갱신이 원래 manifest URL을 재조회하는 방식이라 반드시 실 네트워크 URL이어야 함 */
  useEffect(() => {
    if (!accessToken) return;
    const userId = decodeJwtPayload(accessToken)?.sub;
    if (!userId) return; /* 토큰 파싱 실패 시 정적 manifest.json 폴백 유지 */

    const manifestLink = document.querySelector('link[rel="manifest"]');
    if (manifestLink) {
      manifestLink.href = `${GATEWAY_URL}/api/v1/users/${userId}/icon/manifest?app=portfolio`;
    }

    /* apple-touch-icon(iOS)은 manifest를 안 보므로 업로드된 아이콘이 있으면 별도로 PNG URL 교체 */
    portfolioApi.getMyIcon('portfolio')
      .then(icon => {
        if (icon?.uploaded) {
          const touchIcon = document.querySelector('link[rel="apple-touch-icon"]');
          if (touchIcon) touchIcon.href = icon.iconUrl180;
          setLogoIconUrl(icon.iconUrl192);
        }
      })
      .catch(() => {});
  }, [accessToken, portfolioApi]);

  useEffect(() => closeGuard.listen(window), [closeGuard]);
  useLayoutEffect(() => {
    const closed = modal ? null : lastModal.current;
    lastModal.current = modal;
    if (!closed) return;
    closeGuard.closed();
    if (closed.mode === 'edit') focusPortfolio(closed.data.id);
  }, [modal, closeGuard]);

  const fetchPortfolios = useCallback(async () => {
    setLoading(true);
    setError(null);
    const readDone = unanswered.beginRead();
    try {
      const data = await portfolioApi.listPortfolios();
      setPortfolios(Array.isArray(data) ? data : []);
      readDone(lastModal.current?.data?.id);
    } catch (err) {
      setError(err instanceof ApiError && err.status === 403
        ? '서비스 접근 권한이 없습니다. 잠시 후 다시 시도해 주세요.'
        : errorMessage(err, '포트폴리오 서버에 연결할 수 없습니다.'));
    } finally {
      setLoading(false);
    }
  }, [portfolioApi, unanswered]);

  useEffect(() => {
    if (!isAuthenticated) return;
    /* 포트폴리오 서비스 정회원 자동 가입 — 이미 가입된 경우(409) 무시 후 목록 로드 */
    portfolioApi.joinMembership().catch(() => {}).finally(() => fetchPortfolios());
  }, [isAuthenticated, portfolioApi, fetchPortfolios]);

  const handleCreate = async (data) => {
    try {
      await portfolioApi.createPortfolio(data);
      setModal(null);
      fetchPortfolios();
    } catch (err) {
      alert(errorMessage(err, '포트폴리오 생성에 실패했습니다.'));
    }
  };

  const handleUpdate = async (data) => {
    const { id } = modal.data;
    const save = unanswered.begin(id, data);
    try {
      await portfolioApi.updatePortfolio(id, data);
      unanswered.succeeded(save);
      setModal(null);
      fetchPortfolios();
    } catch (err) {
      unanswered.failed(save, err);
      alert(errorMessage(err, '포트폴리오 수정에 실패했습니다.'));
    }
  };

  const handleToggle = async (id) => {
    try {
      await portfolioApi.togglePortfolio(id);
      fetchPortfolios();
    } catch (err) {
      alert(errorMessage(err, '상태 변경에 실패했습니다.'));
    }
  };

  const handleDelete = async (id, onSuccessCallback) => {
    if (!window.confirm('이 포트폴리오를 삭제하시겠습니까?')) return;
    try {
      await portfolioApi.deletePortfolio(id);
      onSuccessCallback?.();
      fetchPortfolios();
    } catch (err) {
      alert(errorMessage(err, '삭제에 실패했습니다.'));
    }
  };

  /* 로그아웃 후 토큰이 비면 아래 !isAuthenticated 분기가 로그인 화면으로 보낸다 */
  const handleLogout = () => logoutThenClear(logout, () => setPortfolios([]));

  if (ssoChecking || !isAuthenticated) {
    const goLogin = () => redirectToLogin(AUTH_UI_URL, window.location.origin + window.location.pathname);
    return <LoginRequired checking={ssoChecking} stalled={loginStalled} unverified={loginUnverified} onRetry={retryLogin} onLogin={goLogin} />;
  }

  const filtered = portfolios
    .filter(p => filter === 'all' || (filter === 'active' ? p.useYn === 'Y' : p.useYn === 'N'))
    .filter(p => search === '' || p.portfolioName.toLowerCase().includes(search.toLowerCase()));

  const initialLoading = loading && portfolios.length === 0;
  const totalCount = portfolios.length;
  const activeCount = portfolios.filter(p => p.useYn === 'Y').length;
  const uniqueStacksCount = portfolios
    .filter(p => p.useYn === 'Y' && p.techStack)
    .flatMap(p => p.techStack.split(',').map(s => s.trim().toLowerCase()))
    .filter((v, i, a) => v && a.indexOf(v) === i)
    .length;

  const primaryColor = resolveAccentColor(accentColor, resolvedTheme === 'dark');

  return (
    <div
      className="app-layout"
      style={{ '--color-primary': primaryColor, '--color-primary-hover': darkenHex(primaryColor), '--color-primary-light': hexToRgba(primaryColor) }}
    >
      {/* 헤더 */}
      <AppHeader
        logo="P"
        logoIconUrl={logoIconUrl}
        serviceName="Portfolio"
        activeService="portfolio"
        moreActions={[
          { key: 'logout', label: '로그아웃', onClick: handleLogout },
          { key: 'withdraw', label: '회원 탈퇴', onClick: () => setShowWithdrawal(true) },
        ]}
        moreChildren={
          /* 설정(테마, 포인트 색, 앱 아이콘)은 위, 계정 동작(moreActions)은 구분선 아래에 그려진다 */
          <div className="pf-more-settings">
            <ThemeModeControl mode={themeMode} onChange={setThemeMode} className="pf-theme-mode" />
            <div className="pf-more-icons">
              <ThemeColorPicker accentColor={accentColor} onChange={handleChangeAccentColor} />
              <button type="button" className="pf-more-item" onClick={() => setShowIconUploader(true)}>앱 아이콘</button>
            </div>
          </div>
        }
      >
        <OnboardingGuide steps={PORTFOLIO_TOUR_STEPS} />
        <button className="btn-primary btn-create" data-tour="new-portfolio" aria-label="새 포트폴리오" title="새 포트폴리오" onClick={() => setModal({ mode: 'create' })}>
          +<span className="btn-create-text"> 새 포트폴리오</span>
        </button>
      </AppHeader>
      {showWithdrawal && (
        <WithdrawalDialog api={api} onClose={() => setShowWithdrawal(false)}
                          onWithdrawn={() => { setShowWithdrawal(false); expireSession(); }} />
      )}

      <main className="app-main">
        {/* 통계 카드 */}
        <section className="stats-grid" data-tour="stats-grid">
          <div className="stat-card stat-blue">
            <p className="stat-label">전체 프로젝트</p>
            <div className="stat-row">
              <span className="stat-value stat-color-blue">{initialLoading ? '—' : totalCount}</span>
              <span className="stat-unit">개</span>
            </div>
          </div>
          <div className="stat-card stat-green">
            <p className="stat-label">활성 프로젝트</p>
            <div className="stat-row">
              <span className="stat-value stat-color-green">{initialLoading ? '—' : activeCount}</span>
              <span className="stat-unit">개</span>
            </div>
          </div>
          <div className="stat-card stat-purple">
            <p className="stat-label">사용 기술 스택</p>
            <div className="stat-row">
              <span className="stat-value stat-color-purple">{initialLoading ? '—' : uniqueStacksCount}</span>
              <span className="stat-unit">개</span>
            </div>
          </div>
        </section>

        {/* 필터 + 뷰 전환 + 검색 */}
        <div className="toolbar">
          <div className="pf-view-controls">
            <div data-tour="filter-tabs">
              <SegmentedControl label="프로젝트 상태" options={STATUS_FILTER_OPTIONS} value={filter} onChange={setFilter} stretch={narrow} />
            </div>
            <div data-tour="view-toggle">
              <SegmentedControl label="보기" options={VIEW_OPTIONS} value={view} onChange={setView} stretch={narrow} />
            </div>
          </div>
          <div className="search-wrap">
            <span className="search-icon">🔍</span>
            <input
              type="text"
              value={search}
              onChange={e => setSearch(e.target.value)}
              placeholder="프로젝트 이름 검색..."
              className="search-input"
            />
          </div>
        </div>

        {/* 에러 배너 */}
        {error && (
          <div className="error-banner">
            <span>오류 발생: {error}</span>
            <button className="btn-retry" onClick={fetchPortfolios}>다시 시도</button>
          </div>
        )}

        {/* 콘텐츠. 다시 불러오는 동안에는 지금 목록을 그대로 두고 위에 진행 막대만 보인다 */}
        <section className="pf-content" aria-busy={loading}>
        {loading && <ProgressBar label="포트폴리오 불러오는 중" />}
        {initialLoading ? (
          <div className="empty-state">
            <p className="empty-title">불러오는 중...</p>
          </div>
        ) : view === 'gantt' ? (
          <GanttChart portfolios={filtered} onDetail={setDetailPortfolio} />
        ) : filtered.length === 0 && error ? null : filtered.length === 0 ? (
          <div className="empty-state">
            <p className="empty-title">
              {portfolios.length === 0 ? '등록된 포트폴리오가 없습니다.' : '검색 결과가 없습니다.'}
            </p>
            {portfolios.length === 0 && (
              <button className="btn-primary" style={{ marginTop: '16px' }} onClick={() => setModal({ mode: 'create' })}>
                첫 포트폴리오 추가하기
              </button>
            )}
          </div>
        ) : (
          <div className="portfolio-grid">
            {filtered.map(p => (
              <PortfolioCard
                key={p.id}
                portfolio={p}
                onClick={() => setDetailPortfolio(p)}
                onEdit={data => setModal({ mode: 'edit', data })}
                onToggle={handleToggle}
                onDelete={handleDelete}
              />
            ))}
          </div>
        )}
        </section>
      </main>

      <footer className="app-footer">© 2026 <strong>myworld</strong> · Portfolio</footer>

      {/* 상세 모달 */}
      {detailPortfolio && (
        <PortfolioDetailModal
          portfolio={detailPortfolio}
          onClose={() => setDetailPortfolio(null)}
          onEdit={(data) => {
            setDetailPortfolio(null);
            setModal({ mode: 'edit', data });
          }}
          onToggle={handleToggle}
          onDelete={handleDelete}
        />
      )}

      {showIconUploader && (
        <IconUploader
          gatewayUrl={GATEWAY_URL}
          accessToken={accessToken}
          appKey="portfolio"
          onClose={() => setShowIconUploader(false)}
          onUploaded={(data) => setLogoIconUrl(data?.uploaded ? data.iconUrl192 : null)}
        />
      )}

      {/* 등록/수정 모달 */}
      {modal && (
        <PortfolioModal
          mode={modal.mode}
          initial={modal.data}
          unsureFields={() => unanswered.fieldsOf(modal.data?.id)}
          onClose={() => setModal(null)}
          onSave={modal.mode === 'create' ? handleCreate : handleUpdate}
          allStacks={allStacks}
          linkTypeCodes={linkTypeCodes}
        />
      )}
    </div>
  );
}
