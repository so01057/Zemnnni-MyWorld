/**
 * @작성자 : jaemin.shin
 * @파일명 : App
 * @작성일 : 2026-06-15
 * @설명 : myworld 투자 관리 대시보드 — SSE 실시간 스트림 + 애니메이션
 */
import React, { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import { AppHeader, LoginRequired, OnboardingGuide, IconUploader, ThemeColorPicker, ThemeModeControl, decodeJwtPayload, errorMessage, redirectToLogin, useAccentColor, useAuthSession, useThemePreference, WithdrawalDialog, darkenHex, resolveAccentColor } from '@myworld/ui-common';
import { DASHBOARD_STREAM_PATH, createInvestApi } from './api/investApi.js';
import { openDashboardStream } from './dashboard/dashboardStream.js';
import { STREAM_STATUS, nextStreamAnnouncement, streamIdleTimeoutMs } from './dashboard/streamStatus.js';
import { REASON_DECRYPT_FAILED, errorNoticeLayout, failedBrokersOf, parseStreamError } from './dashboard/streamEvents.js';

const GATEWAY_URL    = import.meta.env.VITE_GATEWAY_URL  ?? 'http://localhost:8080';
const AUTH_UI_URL    = import.meta.env.VITE_AUTH_UI_URL  ?? 'http://localhost:5173';
const TOSS_DEV_URL    = 'https://developers.tossinvest.com';

/* 온보딩 가이드 — 실제 화면 흐름 순서대로. 대상이 없는 단계(증권사 미연결 등)는 자동으로 건너뜀 */
const INVEST_TOUR_STEPS = [
  {
    selector: '[data-tour="kpi-row"]',
    title: '내 자산 한눈에 보기',
    description: '총 자산, 평가손익, 수익률을 국내·해외 통합으로 한눈에 확인할 수 있어요.',
  },
  {
    selector: '[data-tour="broker-keys"]',
    openSelector: '.header-more-btn',
    title: '증권사 계좌 연결',
    description: '토스증권·키움증권 등 API 키를 등록하면 실시간 잔고·시세가 자동으로 연동돼요.',
  },
  {
    selector: '[data-tour="stock-search"]',
    title: '종목 검색',
    description: '종목을 검색해서 상세 차트와 시세를 바로 볼 수 있어요.',
  },
  {
    selector: '[data-tour="filter-bar"]',
    title: '국내/해외·계좌별 필터',
    description: '시장(국내/해외)이나 특정 증권사 계좌만 골라서 자산을 볼 수 있어요.',
  },
  {
    selector: '[data-tour="notif-btn"]',
    openSelector: '.header-more-btn',
    title: '알림 받기',
    description: '매일 아침 모닝 브리핑이나 관심 종목 가격 알림을 카카오톡·이메일로 받아볼 수 있어요.',
  },
];

/* 증권사 API 키 등록 모달 전용 온보딩 — 메인 투어와 별개로, 모달을 열었을 때만 필요한 필드 설명 */
const BROKER_KEY_MODAL_TOUR_STEPS = [
  {
    selector: '[data-tour="key-nickname"]',
    title: '계좌 명칭',
    description: '같은 증권사에 여러 계좌가 있을 때 구분할 수 있게 별명을 붙여주세요 (예: 토스 ISA, 토스 연금저축).',
  },
  {
    selector: '[data-tour="key-broker"]',
    title: '증권사 선택',
    description: '연동할 증권사를 고르세요. 토스증권은 실시간 시세·차트까지 함께 지원해요.',
  },
  {
    selector: '[data-tour="key-appkey"]',
    title: 'App Key / App Secret',
    description: '증권사 Open API 사이트에서 발급받은 키를 그대로 입력하면 잔고·시세가 자동으로 연동돼요.',
  },
];

const BROKER_LABELS = { TOSS: '토스증권', KIS: '한국투자증권', KIWOOM: '키움증권', EBEST: '이베스트' };
const BROKER_COLORS = { TOSS: '#3172E0', KIS: '#E03131', KIWOOM: '#2F9E44', EBEST: '#E67700' };
const CHART_COLORS  = ['#3172E0','#2F9E44','#E03131','#6741D9','#E67700','#0CA678','#F06595','#74C0FC','#A9E34B','#FFD43B'];

const FREQ_OPTIONS = [
    { value: 'ANNUAL',    label: '연 1회',    factor: 1  },
    { value: 'SEMI',      label: '연 2회',    factor: 2  },
    { value: 'QUARTERLY', label: '분기(4회)', factor: 4  },
    { value: 'MONTHLY',   label: '월배당',    factor: 12 },
];

/* ── 숫자 포매터 (축약 없이 전체 표기) ── */
const fmt    = (n) => Math.round(n ?? 0).toLocaleString('ko-KR');
const fmtDec = (n, d = 2) => (n ?? 0).toLocaleString('en-US', { minimumFractionDigits: d, maximumFractionDigits: d });
const fmtPct = (n) => `${(n ?? 0) >= 0 ? '+' : ''}${(n ?? 0).toFixed(2)}%`;
const colorPnl = (n) => n > 0 ? 'var(--color-up)' : n < 0 ? 'var(--color-down)' : 'var(--color-text-2)';

/* 조 / 억 단위로 축약 (시가총액 등) */
const formatLargeKRW = (n) => {
    const v = Math.round(n ?? 0);
    if (v >= 1_000_000_000_000) return `${(v / 1_000_000_000_000).toFixed(2)}조`;
    if (v >= 100_000_000)       return `${(v / 100_000_000).toFixed(0)}억`;
    return `${v.toLocaleString('ko-KR')}원`;
};

/* ── 숫자 카운트업 애니메이션 훅 ── */
function useAnimatedNumber(target, duration = 650) {
    const [value, setValue] = useState(target);
    const animRef = useRef({ raf: null, current: target });

    useEffect(() => {
        const startVal = animRef.current.current;
        const endVal   = typeof target === 'number' && isFinite(target) ? target : 0;
        if (Math.abs(startVal - endVal) < 0.001) return;

        if (animRef.current.raf) cancelAnimationFrame(animRef.current.raf);
        const t0 = performance.now();

        const tick = (now) => {
            const p    = Math.min((now - t0) / duration, 1);
            const ease = 1 - Math.pow(1 - p, 3); /* ease-out cubic */
            const cur  = startVal + (endVal - startVal) * ease;
            animRef.current.current = cur;
            setValue(cur);
            if (p < 1) animRef.current.raf = requestAnimationFrame(tick);
            else { animRef.current.current = endVal; setValue(endVal); }
        };
        animRef.current.raf = requestAnimationFrame(tick);

        return () => { if (animRef.current.raf) cancelAnimationFrame(animRef.current.raf); };
    }, [target]);

    return value;
}

/* ── SVG 도넛 차트 ── */
function DonutChart({ data, size = 180, animKey }) {
    const cx = size / 2, cy = size / 2, r = size * 0.38, innerR = size * 0.22;
    const filtered = data.filter(d => d.pct > 0.1);
    let cumPct = 0;
    const slices = filtered.map((d, i) => {
        const start = cumPct / 100 * Math.PI * 2 - Math.PI / 2;
        cumPct += d.pct;
        const end   = cumPct / 100 * Math.PI * 2 - Math.PI / 2;
        const x1 = cx + r * Math.cos(start), y1 = cy + r * Math.sin(start);
        const x2 = cx + r * Math.cos(end),   y2 = cy + r * Math.sin(end);
        const ix1 = cx + innerR * Math.cos(start), iy1 = cy + innerR * Math.sin(start);
        const ix2 = cx + innerR * Math.cos(end),   iy2 = cy + innerR * Math.sin(end);
        const large = (end - start) > Math.PI ? 1 : 0;
        const path = `M ${x1} ${y1} A ${r} ${r} 0 ${large} 1 ${x2} ${y2} L ${ix2} ${iy2} A ${innerR} ${innerR} 0 ${large} 0 ${ix1} ${iy1} Z`;
        return <path key={i} d={path} fill={d.color ?? CHART_COLORS[i % CHART_COLORS.length]} stroke="var(--color-bg-surface)" strokeWidth="2" />;
    });
    return (
        <svg key={animKey} className="chart-refresh" width={size} height={size} viewBox={`0 0 ${size} ${size}`}>
            {filtered.length === 0
                ? <circle cx={cx} cy={cy} r={r} fill="var(--color-bg-alt)" />
                : slices}
            <circle cx={cx} cy={cy} r={innerR - 1} fill="var(--color-bg-surface)" />
        </svg>
    );
}

/* ── 수평 막대 ── */
function HBar({ pct, color }) {
    return (
        <div style={{ background: 'var(--color-bg-alt)', borderRadius: 4, height: 6, overflow: 'hidden', flex: 1 }}>
            <div style={{ width: `${Math.max(0, Math.min(100, pct))}%`, height: '100%', background: color, borderRadius: 4, transition: 'width 0.6s ease' }} />
        </div>
    );
}

/* ── 필터 바 ── */
function FilterBar({ filterMarket, filterAccount, onMarketChange, onAccountChange, keys, filteredKpi }) {
    const accounts = (keys ?? []).map(k => ({
        id: k.id,
        label: k.nickname || (BROKER_LABELS[k.brokerCode] ?? k.brokerCode),
        brokerCode: k.brokerCode,
    }));
    const isFiltered = filterMarket !== 'ALL' || filterAccount !== 'ALL';

    return (
        <div className="filter-bar">
            <div className="filter-bar-row">
                <div className="filter-chips">
                    {[
                        { value: 'ALL', label: '전체' },
                        { value: 'KR',  label: '🇰🇷 국내' },
                        { value: 'US',  label: '🇺🇸 해외' },
                    ].map(m => (
                        <button
                            key={m.value}
                            className={`filter-chip${filterMarket === m.value ? ' active' : ''}`}
                            onClick={() => onMarketChange(m.value)}
                        >{m.label}</button>
                    ))}
                </div>
                {accounts.length > 1 && (
                    <select
                        className="filter-select"
                        value={filterAccount}
                        onChange={e => onAccountChange(e.target.value)}
                    >
                        <option value="ALL">전체 계좌</option>
                        {accounts.map(a => (
                            <option key={a.id} value={a.id}>
                                {BROKER_LABELS[a.brokerCode] ?? a.brokerCode} — {a.label}
                            </option>
                        ))}
                    </select>
                )}
                {isFiltered && (
                    <button className="filter-clear-btn" onClick={() => { onMarketChange('ALL'); onAccountChange('ALL'); }}>
                        필터 초기화
                    </button>
                )}
            </div>
            {filteredKpi && (
                <div className="filter-summary">
                    <span className="filter-summary-item">
                        <span className="filter-summary-label">종목</span>
                        <span className="filter-summary-value">{filteredKpi.count}개</span>
                    </span>
                    <span className="filter-summary-divider" />
                    <span className="filter-summary-item">
                        <span className="filter-summary-label">평가금액</span>
                        <span className="filter-summary-value">{fmt(filteredKpi.evalKrw)}원</span>
                    </span>
                    <span className="filter-summary-divider" />
                    <span className="filter-summary-item">
                        <span className="filter-summary-label">평가손익</span>
                        <span className="filter-summary-value" style={{ color: colorPnl(filteredKpi.profitKrw) }}>
                            {filteredKpi.profitKrw >= 0 ? '+' : ''}{fmt(filteredKpi.profitKrw)}원
                        </span>
                    </span>
                    <span className="filter-summary-divider" />
                    <span className="filter-summary-item">
                        <span className="filter-summary-label">수익률</span>
                        <span className="filter-summary-value" style={{ color: colorPnl(filteredKpi.profitRate) }}>
                            {fmtPct(filteredKpi.profitRate)}
                        </span>
                    </span>
                </div>
            )}
        </div>
    );
}

/* ── KPI 카드 (숫자 카운트업 애니메이션) ── */
function KpiCard({ label, amount, suffix = '원', prefix = '', decimals = 0, sign = false, sub, subColor }) {
    const num      = typeof amount === 'number' && isFinite(amount) ? amount : 0;
    const animated = useAnimatedNumber(num);
    const abs      = Math.abs(animated);
    const formatted = decimals > 0
        ? abs.toLocaleString('ko-KR', { minimumFractionDigits: decimals, maximumFractionDigits: decimals })
        : Math.round(abs).toLocaleString('ko-KR');
    const signStr = sign ? (animated >= 0 ? '+' : '-') : (animated < 0 ? '-' : '');

    return (
        <div className="kpi-card">
            <div className="kpi-label">{label}</div>
            <div className="kpi-value">{prefix}{signStr}{formatted}{suffix}</div>
            {sub && <div className="kpi-sub" style={{ color: subColor }}>{sub}</div>}
        </div>
    );
}

/* ── 대시보드에서 빠진 계좌 ──
   문구는 서버가 만든 message를 그대로 쓴다. 키를 읽지 못한 계좌는 다시 등록해야 하므로 키 관리로 가는 버튼을 둔다 */
function ErrorNoticeIcon() {
    return <span className="error-notice-icon" aria-hidden="true">!</span>;
}

/* title이 오면 스트림 오류 문구를 제목으로 올려 상자 하나로 합친다. 개수는 제목 뒤에 남긴다 */
function FailedBrokersNotice({ failedBrokers, title, onManageKeys }) {
    if (failedBrokers.length === 0) return null;
    const count = `불러오지 못한 계좌 ${failedBrokers.length}개`;
    return (
        <section className="failed-brokers" role="alert" aria-label="불러오지 못한 계좌">
            <div className="failed-brokers-title">
                <ErrorNoticeIcon />
                {title ? <span>{title} <span className="failed-brokers-count">({count})</span></span> : <span>{count}</span>}
            </div>
            <ul className="failed-brokers-list">
                {failedBrokers.map((f) => (
                    <li key={f.keyId} className="failed-brokers-item">
                        <div className="failed-brokers-text">
                            <div className="failed-brokers-name">
                                <span className="broker-badge-sm" style={{ background: BROKER_COLORS[f.brokerCode] ?? '#868E96' }}>
                                    {BROKER_LABELS[f.brokerCode] ?? f.brokerCode}
                                </span>
                                <strong>{f.accountNickname}</strong>
                            </div>
                            <p className="failed-brokers-message">{f.message}</p>
                        </div>
                        {f.reason === REASON_DECRYPT_FAILED && (
                            <button className="btn-secondary failed-brokers-action" onClick={onManageKeys}>API 키 관리</button>
                        )}
                    </li>
                ))}
            </ul>
        </section>
    );
}

/* ── 빈 상태 ── */
function EmptyState({ onAddKey }) {
    return (
        <div className="empty-state">
            <div className="empty-icon">📊</div>
            <h2><strong>토스증권 API 키</strong>를 등록해주세요</h2>
            <p>토스증권 Open API 키를 연결하면 보유 종목·수익률·거래내역은 물론<br/><strong>실시간 시세와 차트</strong>까지 토스 데이터로 불러옵니다.</p>
            <button className="btn-primary btn-large" onClick={onAddKey}>토스 API 키 등록하기</button>
            <a className="empty-help-link" href={TOSS_DEV_URL} target="_blank" rel="noopener noreferrer">
                토스 API 키 발급 방법 보기 ↗
            </a>
        </div>
    );
}

/* ── 증권사 키 등록 모달 ── */
const EMPTY_FORM = { brokerCode: 'TOSS', appKey: '', appSecret: '', accountNo: '', nickname: '' };

function BrokerKeyModal({ keys, onClose, onSave, onDelete, onNicknameUpdate, investApi }) {
    const [form, setForm]         = useState(EMPTY_FORM);
    const [editId, setEditId]     = useState(null);   /* null = 신규, string = 수정 대상 keyId */
    const [saving, setSaving]     = useState(false);
    const [error, setError]       = useState('');
    const [nicknameEdit, setNicknameEdit] = useState({}); /* { [id]: string } 인라인 편집 값 */
    const [nicknameEditing, setNicknameEditing] = useState(null); /* 현재 편집 중인 keyId */

    /* 기존 키 불러와서 수정 폼으로 채우기 */
    const startEdit = (k) => {
        setEditId(k.id);
        setForm({ brokerCode: k.brokerCode, appKey: '', appSecret: '', accountNo: k.accountNo ?? '', nickname: k.nickname ?? '' });
        setError('');
    };

    const cancelEdit = () => { setEditId(null); setForm(EMPTY_FORM); setError(''); };

    const handleSave = async () => {
        if (!editId && (!form.appKey || !form.appSecret)) { setError('App Key와 App Secret은 필수입니다.'); return; }
        setSaving(true); setError('');
        try {
            if (editId) await investApi.updateBrokerKey(editId, form);
            else await investApi.createBrokerKey(form);
            cancelEdit();
            onSave();
        } catch (err) { setError(errorMessage(err, '저장 실패')); } finally { setSaving(false); }
    };

    const saveNickname = async (id) => {
        const nickname = nicknameEdit[id] ?? '';
        try {
            await investApi.updateBrokerKeyNickname(id, nickname);
            onNicknameUpdate();
        } catch { /* ignore */ }
        setNicknameEditing(null);
    };

    const groupedKeys = keys.reduce((acc, k) => {
        (acc[k.brokerCode] = acc[k.brokerCode] || []).push(k);
        return acc;
    }, {});

    return (
        <div className="modal-backdrop" onClick={onClose}>
            <div className="modal" style={{ maxWidth: 520 }} onClick={e => e.stopPropagation()}>
                <div className="modal-header">
                    <h3>증권사 API 키 관리</h3>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                        <OnboardingGuide steps={BROKER_KEY_MODAL_TOUR_STEPS} />
                        <button className="btn-icon" onClick={onClose}>✕</button>
                    </div>
                </div>
                <div className="modal-body">

                    {/* 등록된 키 목록 */}
                    {keys.length > 0 && (
                        <div className="key-list">
                            {Object.entries(groupedKeys).map(([broker, bkeys]) => (
                                <div key={broker} className="broker-key-group">
                                    <div className="broker-key-group-title">
                                        <span className="broker-badge" style={{ background: BROKER_COLORS[broker] ?? '#868E96' }}>{BROKER_LABELS[broker] ?? broker}</span>
                                        <span style={{ fontSize: '0.75rem', color: 'var(--color-text-3)' }}>{bkeys.length}개 계좌</span>
                                    </div>
                                    {bkeys.map(k => (
                                        <div key={k.id} className="key-item">
                                            <div className="key-item-body">
                                                {/* 인라인 명칭 편집 */}
                                                {nicknameEditing === k.id ? (
                                                    <div className="nickname-edit-row">
                                                        <input
                                                            autoFocus
                                                            type="text"
                                                            placeholder="계좌 명칭 입력"
                                                            value={nicknameEdit[k.id] ?? k.nickname ?? ''}
                                                            onChange={e => setNicknameEdit(v => ({ ...v, [k.id]: e.target.value }))}
                                                            onKeyDown={e => { if (e.key === 'Enter') saveNickname(k.id); if (e.key === 'Escape') setNicknameEditing(null); }}
                                                        />
                                                        <button className="btn-primary btn-sm" onClick={() => saveNickname(k.id)}>저장</button>
                                                        <button className="btn-secondary btn-sm" onClick={() => setNicknameEditing(null)}>취소</button>
                                                    </div>
                                                ) : (
                                                    <div className="key-nickname-row" onClick={() => { setNicknameEditing(k.id); setNicknameEdit(v => ({ ...v, [k.id]: k.nickname ?? '' })); }}>
                                                        <span className="key-nickname">{k.nickname || <span className="key-nickname-empty">명칭 없음 (클릭하여 설정)</span>}</span>
                                                        <span className="edit-hint">✎</span>
                                                    </div>
                                                )}
                                                <span className="key-masked">{k.appKeyMasked}</span>
                                            </div>
                                            <div className="key-item-actions">
                                                <button className="btn-secondary btn-sm" onClick={() => startEdit(k)}>수정</button>
                                                <button className="btn-danger-sm" onClick={() => onDelete(k.id)}>삭제</button>
                                            </div>
                                        </div>
                                    ))}
                                </div>
                            ))}
                        </div>
                    )}

                    {/* 등록 / 수정 폼 */}
                    <div className="form-section">
                        <h4>{editId ? '계좌 수정' : '새 계좌 등록'}</h4>
                        {editId && <div style={{ fontSize: '0.78rem', color: 'var(--color-text-2)', marginBottom: 12 }}>앱키/시크릿 비워두면 기존 값 유지</div>}
                        <div className="form-row" data-tour="key-nickname">
                            <label>계좌 명칭</label>
                            <input type="text" placeholder="예: 토스 ISA 계좌, 토스 연금저축" value={form.nickname} onChange={e => setForm(f => ({ ...f, nickname: e.target.value }))} />
                        </div>
                        {!editId && (
                            <div className="form-row" data-tour="key-broker">
                                <label>증권사</label>
                                <select value={form.brokerCode} onChange={e => setForm(f => ({ ...f, brokerCode: e.target.value }))}>
                                    <option value="TOSS">토스증권 (시세·차트 권장)</option>
                                    <option value="KIS">한국투자증권</option>
                                    <option value="KIWOOM">키움증권</option>
                                    <option value="EBEST">이베스트투자증권</option>
                                </select>
                            </div>
                        )}
                        {!editId && form.brokerCode === 'TOSS' && (
                            <div className="form-hint">
                                실시간 시세·차트는 <strong>토스증권 Open API</strong>로 조회합니다.
                                <a href={TOSS_DEV_URL} target="_blank" rel="noopener noreferrer"> 키 발급 방법 ↗</a>
                            </div>
                        )}
                        <div data-tour="key-appkey">
                            <div className="form-row"><label>App Key</label><input type="text" placeholder={editId ? '변경 시에만 입력' : '발급받은 App Key 입력'} value={form.appKey} onChange={e => setForm(f => ({ ...f, appKey: e.target.value }))} /></div>
                            <div className="form-row"><label>App Secret</label><input type="password" placeholder={editId ? '변경 시에만 입력' : '발급받은 App Secret 입력'} value={form.appSecret} onChange={e => setForm(f => ({ ...f, appSecret: e.target.value }))} /></div>
                        </div>
                        {(form.brokerCode === 'KIS' || editId) && (
                            <div className="form-row"><label>계좌번호</label><input type="text" placeholder="계좌번호 10자리" value={form.accountNo} onChange={e => setForm(f => ({ ...f, accountNo: e.target.value }))} /></div>
                        )}
                        {error && <div className="form-error">{error}</div>}
                        <div style={{ display: 'flex', gap: 8 }}>
                            <button className="btn-primary" onClick={handleSave} disabled={saving}>{saving ? '저장 중...' : editId ? '수정 저장' : '등록'}</button>
                            {editId && <button className="btn-secondary" onClick={cancelEdit}>취소</button>}
                        </div>
                    </div>
                </div>
            </div>
        </div>
    );
}

/* ── 보유 종목 테이블 ── */
function PositionsTable({ positions, onRowClick }) {
    const [sort, setSort] = useState({ key: 'evaluationAmountKrw', dir: -1 });
    const sorted = useMemo(() => [...positions].sort((a, b) =>
        (parseFloat(a[sort.key]) - parseFloat(b[sort.key])) * sort.dir
    ), [positions, sort]);
    const toggleSort = key => setSort(s => ({ key, dir: s.key === key ? -s.dir : -1 }));
    const arrow = key => sort.key === key ? (sort.dir === -1 ? ' ↓' : ' ↑') : '';

    if (positions.length === 0) return <div className="empty-table">보유 종목이 없습니다.</div>;
    return (
        <div className="table-wrap">
            <table className="data-table">
                <thead>
                    <tr>
                        <th>종목명</th>
                        <th onClick={() => toggleSort('quantity')} style={{ cursor: 'pointer' }}>수량{arrow('quantity')}</th>
                        <th onClick={() => toggleSort('avgPrice')} style={{ cursor: 'pointer' }}>평균단가{arrow('avgPrice')}</th>
                        <th onClick={() => toggleSort('currentPrice')} style={{ cursor: 'pointer' }}>현재가{arrow('currentPrice')}</th>
                        <th onClick={() => toggleSort('evaluationAmountKrw')} style={{ cursor: 'pointer' }}>평가금액{arrow('evaluationAmountKrw')}</th>
                        <th onClick={() => toggleSort('profitAmount')} style={{ cursor: 'pointer' }}>평가손익{arrow('profitAmount')}</th>
                        <th onClick={() => toggleSort('profitRate')} style={{ cursor: 'pointer' }}>수익률{arrow('profitRate')}</th>
                        <th>비중</th>
                        <th>계좌</th>
                    </tr>
                </thead>
                <tbody>
                    {sorted.map((p, i) => {
                        const isUs = p.currency === 'USD';
                        return (
                            <tr key={i}
                                className={onRowClick ? 'clickable-row' : ''}
                                onClick={onRowClick ? () => onRowClick(p) : undefined}
                            >
                                <td>
                                    <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                                        <span style={{ fontSize: '0.65rem', fontWeight: 600, padding: '1px 5px', borderRadius: 3, background: isUs ? '#1971C2' : '#2F9E44', color: '#fff', flexShrink: 0 }}>
                                            {isUs ? '해외' : '국내'}
                                        </span>
                                        <div>
                                            <div className="stock-name">{p.stockName || p.stockCode}</div>
                                            <div className="stock-code">{p.stockCode}</div>
                                        </div>
                                    </div>
                                </td>
                                <td>{fmt(p.quantity)}</td>
                                <td style={{ fontFamily: 'monospace' }}>{isUs ? `$${fmtDec(p.avgPrice)}` : `${fmt(p.avgPrice)}원`}</td>
                                <td style={{ fontFamily: 'monospace' }}>{isUs ? `$${fmtDec(p.currentPrice)}` : `${fmt(p.currentPrice)}원`}</td>
                                <td>
                                    <div style={{ fontFamily: 'monospace' }}>{isUs ? `$${fmtDec(p.evaluationAmount)}` : `${fmt(p.evaluationAmount)}원`}</div>
                                    {isUs && <div style={{ fontSize: '0.72rem', color: 'var(--color-text-2)', marginTop: 2 }}>≈ {fmt(p.evaluationAmountKrw)}원</div>}
                                </td>
                                <td style={{ color: colorPnl(p.profitAmount), fontFamily: 'monospace' }}>
                                    {isUs ? `${p.profitAmount >= 0 ? '+' : ''}$${fmtDec(Math.abs(p.profitAmount))}` : `${p.profitAmount >= 0 ? '+' : ''}${fmt(p.profitAmount)}원`}
                                </td>
                                <td style={{ color: colorPnl(p.profitRate) }}>{fmtPct(p.profitRate)}</td>
                                <td>
                                    <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                                        <HBar pct={parseFloat(p.weight)} color={CHART_COLORS[i % CHART_COLORS.length]} />
                                        <span style={{ fontSize: '0.75rem', minWidth: 38 }}>{parseFloat(p.weight).toFixed(1)}%</span>
                                    </div>
                                </td>
                                <td>
                                    <div className="broker-cell">
                                        <span className="broker-badge-sm" style={{ background: BROKER_COLORS[p.brokerCode] ?? '#868E96' }}>{BROKER_LABELS[p.brokerCode] ?? p.brokerCode}</span>
                                        <span className="broker-cell-name">{p.accountNickname}</span>
                                    </div>
                                </td>
                            </tr>
                        );
                    })}
                </tbody>
            </table>
        </div>
    );
}

/* ── 포지션 카드 그리드 뷰 ── */
function PositionCards({ positions, onCardClick }) {
    if (positions.length === 0) return <div className="empty-table">보유 종목이 없습니다.</div>;
    return (
        <div className="position-cards">
            {positions.map((p, i) => {
                const isUs    = p.currency === 'USD';
                const pnlColor = colorPnl(p.profitRate);
                return (
                    <div
                        key={i}
                        className="position-card"
                        onClick={() => onCardClick?.(p)}
                        style={{ cursor: onCardClick ? 'pointer' : 'default' }}
                    >
                        <div className="position-card-top">
                            <div className="position-card-name-wrap">
                                <span className={`pos-mkt-badge ${isUs ? 'us' : 'kr'}`}>{isUs ? '해외' : '국내'}</span>
                                <div className="position-card-name">{p.stockName || p.stockCode}</div>
                                <div className="position-card-code">{p.stockCode}</div>
                            </div>
                            <div className="position-card-rate" style={{ color: pnlColor }}>{fmtPct(p.profitRate)}</div>
                        </div>
                        <div className="position-card-price-row">
                            <span className="position-card-price">
                                {isUs ? `$${fmtDec(p.currentPrice)}` : `${fmt(p.currentPrice)}원`}
                            </span>
                            <span className="position-card-pnl" style={{ color: pnlColor }}>
                                {p.profitAmount >= 0 ? '+' : ''}{isUs ? `$${fmtDec(Math.abs(p.profitAmount))}` : `${fmt(p.profitAmount)}원`}
                            </span>
                        </div>
                        <div className="position-card-eval">
                            <span>평가</span>
                            <span style={{ fontWeight: 600 }}>
                                {isUs ? `$${fmtDec(p.evaluationAmount)}` : `${fmt(p.evaluationAmount)}원`}
                            </span>
                            {isUs && <span className="position-card-krw">≈{fmt(p.evaluationAmountKrw)}원</span>}
                        </div>
                        <div className="position-card-weight-row">
                            <HBar pct={parseFloat(p.weight)} color={CHART_COLORS[i % CHART_COLORS.length]} />
                            <span className="position-card-weight-label">{parseFloat(p.weight).toFixed(1)}%</span>
                        </div>
                        <div className="position-card-footer">
                            <span className="broker-badge-sm" style={{ background: BROKER_COLORS[p.brokerCode] ?? '#868E96' }}>
                                {BROKER_LABELS[p.brokerCode] ?? p.brokerCode}
                            </span>
                            {p.accountNickname && (
                                <span className="position-card-account">{p.accountNickname}</span>
                            )}
                        </div>
                    </div>
                );
            })}
        </div>
    );
}

/* ── 거래내역 ── */
function TransactionList({ transactions }) {
    if (transactions.length === 0) return <div className="empty-table">최근 거래내역이 없습니다.</div>;
    return (
        <div className="table-wrap">
            <table className="data-table">
                <thead>
                    <tr><th>날짜</th><th>종목</th><th>구분</th><th>수량</th><th>단가</th><th>금액</th><th>증권사</th></tr>
                </thead>
                <tbody>
                    {transactions.map((t, i) => {
                        const isUs = t.currency === 'USD';
                        return (
                            <tr key={i}>
                                <td>{t.tradeDate}</td>
                                <td>
                                    <div style={{ display: 'flex', alignItems: 'center', gap: 5 }}>
                                        <span style={{ fontSize: '0.62rem', fontWeight: 600, padding: '1px 4px', borderRadius: 3, background: isUs ? '#1971C2' : '#2F9E44', color: '#fff', flexShrink: 0 }}>
                                            {isUs ? '해외' : '국내'}
                                        </span>
                                        {t.stockName || t.stockCode}
                                    </div>
                                </td>
                                <td><span className={`trade-badge ${t.tradeType === 'BUY' ? 'buy' : 'sell'}`}>{t.tradeType === 'BUY' ? '매수' : '매도'}</span></td>
                                <td>{fmt(t.quantity)}</td>
                                <td style={{ fontFamily: 'monospace' }}>{isUs ? `$${fmtDec(t.price)}` : `${fmt(t.price)}원`}</td>
                                <td style={{ fontFamily: 'monospace' }}>{isUs ? `$${fmtDec(t.amount)}` : `${fmt(t.amount)}원`}</td>
                                <td>
                                    <div className="broker-cell">
                                        <span className="broker-badge-sm" style={{ background: BROKER_COLORS[t.brokerCode] ?? '#868E96' }}>{BROKER_LABELS[t.brokerCode] ?? t.brokerCode}</span>
                                        <span className="broker-cell-name">{t.accountNickname}</span>
                                    </div>
                                </td>
                            </tr>
                        );
                    })}
                </tbody>
            </table>
        </div>
    );
}

/* ── 배당 계산기 ── */
function DividendCalculator({ positions, dividendData, onDividendChange, usdKrwRate }) {
    const rows = positions.filter(p => parseFloat(p.quantity) > 0);

    const totals = rows.reduce((acc, p) => {
        const key    = `${p.stockCode}_${p.keyId}`;
        const d      = dividendData[key];
        const dpsVal = parseFloat(d?.dps);
        if (!dpsVal || dpsVal <= 0) return acc;
        const freq   = FREQ_OPTIONS.find(f => f.value === (d.frequency ?? 'QUARTERLY'))?.factor ?? 4;
        const native = dpsVal * freq * parseFloat(p.quantity);
        const krw    = p.currency === 'USD' ? native * parseFloat(usdKrwRate ?? 1300) : native;
        return { annual: acc.annual + krw, count: acc.count + 1 };
    }, { annual: 0, count: 0 });

    const handleChange = (key, field, value) => {
        const next = { ...dividendData, [key]: { ...(dividendData[key] ?? { dps: '', frequency: 'QUARTERLY' }), [field]: value } };
        onDividendChange(next);
        localStorage.setItem('investDividend', JSON.stringify(next));
    };

    if (rows.length === 0) return <div className="empty-table">보유 종목이 없습니다.</div>;

    return (
        <div className="dividend-wrap">
            {totals.annual > 0 && (
                <div className="dividend-summary">
                    <div className="dividend-summary-item">
                        <div className="dividend-summary-label">예상 연간 배당</div>
                        <div className="dividend-summary-value">{fmt(totals.annual)}원</div>
                    </div>
                    <div className="dividend-summary-divider" />
                    <div className="dividend-summary-item">
                        <div className="dividend-summary-label">월평균 환산</div>
                        <div className="dividend-summary-value">{fmt(totals.annual / 12)}원 / 월</div>
                    </div>
                    <div className="dividend-summary-divider" />
                    <div className="dividend-summary-item">
                        <div className="dividend-summary-label">배당 설정 종목</div>
                        <div className="dividend-summary-value">{totals.count}개</div>
                    </div>
                </div>
            )}
            <div className="dividend-table-wrap">
                <table className="data-table">
                    <thead>
                        <tr>
                            <th style={{ textAlign: 'left' }}>종목</th>
                            <th>수량</th>
                            <th style={{ textAlign: 'left', paddingLeft: 12 }}>주당 배당금 (DPS)</th>
                            <th style={{ textAlign: 'left', paddingLeft: 8 }}>지급 주기</th>
                            <th>예상 연간 배당</th>
                        </tr>
                    </thead>
                    <tbody>
                        {rows.map((p, i) => {
                            const key    = `${p.stockCode}_${p.keyId}`;
                            const d      = dividendData[key] ?? { dps: '', frequency: 'QUARTERLY' };
                            const isUs   = p.currency === 'USD';
                            const dpsVal = parseFloat(d.dps);
                            const freq   = FREQ_OPTIONS.find(f => f.value === (d.frequency ?? 'QUARTERLY'))?.factor ?? 4;
                            const annualNative = dpsVal > 0 ? dpsVal * freq * parseFloat(p.quantity) : 0;
                            const annualKrw    = isUs ? annualNative * parseFloat(usdKrwRate ?? 1300) : annualNative;
                            return (
                                <tr key={i}>
                                    <td>
                                        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                                            <span className={`pos-mkt-badge ${isUs ? 'us' : 'kr'}`}>{isUs ? '해외' : '국내'}</span>
                                            <div>
                                                <div className="stock-name">{p.stockName || p.stockCode}</div>
                                                <div className="stock-code">{p.stockCode}</div>
                                            </div>
                                        </div>
                                    </td>
                                    <td>{fmt(p.quantity)}주</td>
                                    <td style={{ textAlign: 'left', paddingLeft: 12 }}>
                                        <div className="dividend-input-wrap">
                                            <span className="dividend-currency">{isUs ? '$' : '₩'}</span>
                                            <input
                                                type="number"
                                                className="dividend-input"
                                                min="0"
                                                step={isUs ? '0.01' : '1'}
                                                placeholder="0"
                                                value={d.dps}
                                                onChange={e => handleChange(key, 'dps', e.target.value)}
                                            />
                                        </div>
                                    </td>
                                    <td style={{ textAlign: 'left', paddingLeft: 8 }}>
                                        <select
                                            className="dividend-freq-select"
                                            value={d.frequency ?? 'QUARTERLY'}
                                            onChange={e => handleChange(key, 'frequency', e.target.value)}
                                        >
                                            {FREQ_OPTIONS.map(f => (
                                                <option key={f.value} value={f.value}>{f.label}</option>
                                            ))}
                                        </select>
                                    </td>
                                    <td style={{ fontFamily: 'monospace', color: annualNative > 0 ? 'var(--color-text-1)' : 'var(--color-text-3)' }}>
                                        {annualNative > 0 ? (
                                            <div>
                                                <div>{isUs ? `$${fmtDec(annualNative)}` : `${fmt(annualNative)}원`}</div>
                                                {isUs && <div style={{ fontSize: '0.72rem', color: 'var(--color-text-3)' }}>≈{fmt(annualKrw)}원</div>}
                                            </div>
                                        ) : '—'}
                                    </td>
                                </tr>
                            );
                        })}
                    </tbody>
                </table>
            </div>
            <div className="dividend-notice">주당 배당금(DPS)은 직접 입력이 필요합니다. 입력값은 브라우저에 저장됩니다.</div>
        </div>
    );
}

/* ── 포트폴리오 파이차트 패널 ── */
function PiePanel({ positions, chartKey }) {
    const krPct = positions.filter(p => p.currency !== 'USD').reduce((s, p) => s + parseFloat(p.weight), 0);
    const usPct = positions.filter(p => p.currency === 'USD').reduce((s, p)  => s + parseFloat(p.weight), 0);
    const regionData = [
        ...(krPct > 0.1 ? [{ label: '국내', pct: krPct, color: '#2F9E44' }] : []),
        ...(usPct > 0.1 ? [{ label: '해외', pct: usPct, color: '#1971C2' }] : []),
    ];

    const top5     = positions.filter(p => parseFloat(p.weight) > 0.1).slice(0, 5);
    const restPct  = positions.filter(p => parseFloat(p.weight) > 0.1).slice(5).reduce((s, p) => s + parseFloat(p.weight), 0);
    const stockData = [...top5.map(p => ({ label: p.stockName || p.stockCode, pct: parseFloat(p.weight) })),
        ...(restPct > 0 ? [{ label: '기타', pct: restPct }] : [])];

    return (
        <div style={{ display: 'flex', gap: 24, flexWrap: 'wrap' }}>
            {regionData.length > 0 && (
                <div className="pie-panel">
                    <div style={{ fontSize: '0.75rem', color: 'var(--color-text-2)', marginBottom: 8, textAlign: 'center' }}>국내 / 해외</div>
                    <DonutChart data={regionData} size={140} animKey={chartKey} />
                    <div className="pie-legend">
                        {regionData.map((d, i) => (
                            <div key={i} className="legend-row">
                                <span className="legend-dot" style={{ background: d.color }} />
                                <span className="legend-name">{d.label}</span>
                                <span className="legend-pct">{d.pct.toFixed(1)}%</span>
                            </div>
                        ))}
                    </div>
                </div>
            )}
            {stockData.length > 0 && (
                <div className="pie-panel">
                    <div style={{ fontSize: '0.75rem', color: 'var(--color-text-2)', marginBottom: 8, textAlign: 'center' }}>종목별</div>
                    <DonutChart data={stockData} size={140} animKey={chartKey} />
                    <div className="pie-legend">
                        {stockData.map((d, i) => (
                            <div key={i} className="legend-row">
                                <span className="legend-dot" style={{ background: CHART_COLORS[i % CHART_COLORS.length] }} />
                                <span className="legend-name">{d.label}</span>
                                <span className="legend-pct">{d.pct.toFixed(1)}%</span>
                            </div>
                        ))}
                    </div>
                </div>
            )}
        </div>
    );
}

/* ── 설정 모달 ── */
const INTERVAL_OPTIONS = [
    { label: '5초',  value: 5 },
    { label: '10초', value: 10 },
    { label: '30초', value: 30 },
    { label: '60초', value: 60 },
    { label: '직접입력', value: 0 },
];

function SettingsModal({ interval, themeMode, onIntervalChange, onThemeModeChange, onClose }) {
    useEffect(() => {
        const handler = (e) => { if (e.key === 'Escape') onClose(); };
        document.addEventListener('keydown', handler);
        return () => document.removeEventListener('keydown', handler);
    }, [onClose]);

    const isCustom = !INTERVAL_OPTIONS.slice(0, -1).some(o => o.value === interval);
    const [customVal, setCustomVal] = useState(isCustom ? String(interval) : '');
    const [activeVal, setActiveVal] = useState(isCustom ? 0 : interval);

    const apply = (val) => {
        const n = Math.max(5, Math.min(300, val));
        onIntervalChange(n);
    };

    const handleOptionClick = (v) => {
        setActiveVal(v);
        if (v !== 0) apply(v);
    };

    const handleCustomApply = () => {
        const n = parseInt(customVal, 10);
        if (!isNaN(n)) apply(n);
    };

    return (
        <div className="modal-backdrop" onClick={onClose}>
            <div className="modal settings-modal" onClick={e => e.stopPropagation()}>
                <div className="modal-header">
                    <h3>대시보드 설정</h3>
                    <button className="btn-icon" onClick={onClose}>✕</button>
                </div>
                <div className="modal-body">
                    <div className="settings-section">
                        <div className="settings-label">데이터 갱신 주기</div>
                        <div className="settings-desc">서버에서 포트폴리오 데이터를 가져오는 간격입니다. 짧을수록 최신 데이터를 반영하지만 API 호출이 증가합니다.</div>
                        <div className="interval-grid">
                            {INTERVAL_OPTIONS.map(o => (
                                <button
                                    key={o.value}
                                    className={`interval-btn ${activeVal === o.value ? 'active' : ''}`}
                                    onClick={() => handleOptionClick(o.value)}
                                >
                                    {o.label}
                                </button>
                            ))}
                        </div>
                        {activeVal === 0 && (
                            <div className="custom-interval">
                                <input
                                    type="number"
                                    min="5"
                                    max="300"
                                    placeholder="초 단위 (5~300)"
                                    value={customVal}
                                    onChange={e => setCustomVal(e.target.value)}
                                    onKeyDown={e => e.key === 'Enter' && handleCustomApply()}
                                    style={{ width: 120 }}
                                />
                                <button className="btn-primary" onClick={handleCustomApply}>적용</button>
                            </div>
                        )}
                        <div className="settings-current">현재 설정: <strong>{interval}초</strong>마다 갱신</div>
                    </div>

                    <div className="settings-section">
                        <div className="settings-label">화면 테마</div>
                        <div className="settings-desc">계정에 저장되어 모든 서비스에 함께 적용됩니다. 시스템은 기기 설정을 따릅니다.</div>
                        <ThemeModeControl mode={themeMode} onChange={onThemeModeChange} />
                    </div>
                </div>
            </div>
        </div>
    );
}

/* ── 계좌별 자산 패널 ── */
function BrokerPanel({ brokerAssets }) {
    return (
        <div className="broker-panel">
            {brokerAssets.map((b, i) => (
                <div key={b.keyId ?? i} className="broker-row">
                    <div style={{ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0, flexShrink: 0, width: 130 }}>
                        <span className="broker-badge" style={{ background: BROKER_COLORS[b.brokerCode] ?? '#868E96', alignSelf: 'flex-start' }}>
                            {BROKER_LABELS[b.brokerCode] ?? b.brokerCode}
                        </span>
                        <span style={{ fontSize: '0.76rem', color: 'var(--color-text-2)', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis', paddingLeft: 2 }}>
                            {b.accountNickname}
                        </span>
                    </div>
                    <div style={{ flex: 1, display: 'flex', flexDirection: 'column', gap: 4 }}>
                        <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: '0.8rem', color: 'var(--color-text-2)' }}>
                            <span>평가 {fmt(b.evaluationAmount)}원</span>
                            <span>{parseFloat(b.weight).toFixed(1)}%</span>
                        </div>
                        <HBar pct={parseFloat(b.weight)} color={BROKER_COLORS[b.brokerCode] ?? '#868E96'} />
                    </div>
                </div>
            ))}
        </div>
    );
}

/* ── 날짜 라벨: 인트라데이("yyyy-MM-dd HH:mm")는 시:분, 일봉은 월-일 ── */
const xAxisLabel = (d) => !d ? '' : (d.length > 10 ? d.slice(11) : d.slice(5));

/* ── Catmull-Rom → Cubic Bezier smooth path ── */
function catmullRomPath(pts) {
    if (pts.length < 2) return '';
    const out = [`M ${pts[0][0].toFixed(2)} ${pts[0][1].toFixed(2)}`];
    for (let i = 0; i < pts.length - 1; i++) {
        const p0 = pts[Math.max(i - 1, 0)];
        const p1 = pts[i];
        const p2 = pts[i + 1];
        const p3 = pts[Math.min(i + 2, pts.length - 1)];
        const cp1x = p1[0] + (p2[0] - p0[0]) / 6;
        const cp1y = p1[1] + (p2[1] - p0[1]) / 6;
        const cp2x = p2[0] - (p3[0] - p1[0]) / 6;
        const cp2y = p2[1] - (p3[1] - p1[1]) / 6;
        out.push(`C ${cp1x.toFixed(2)} ${cp1y.toFixed(2)} ${cp2x.toFixed(2)} ${cp2y.toFixed(2)} ${p2[0].toFixed(2)} ${p2[1].toFixed(2)}`);
    }
    return out.join(' ');
}

/* ── 종목 차트 라인 SVG ──
   prevClose: 당일 차트일 때 전일 종가 수평 기준선
   avgPrice:  보유 종목의 평균 단가 수평 기준선
── */
function LineChart({ candles, live = false, prevClose = null, avgPrice = null }) {
    const [hoverIdx, setHoverIdx] = useState(null);
    if (!candles || candles.length < 2) return <div className="empty-table">데이터가 없습니다.</div>;

    const W = 560, H = 180, PAD = { t: 12, r: 24, b: 32, l: 56 };
    const iW = W - PAD.l - PAD.r, iH = H - PAD.t - PAD.b;

    const closes = candles.map(c => c.close);
    const rawMin = Math.min(...closes), rawMax = Math.max(...closes);
    const rawRange = rawMax - rawMin || rawMin * 0.02 || 1;

    /* y 범위: 캔들 가격만 기준 (8% 패딩). 레퍼런스 라인은 범위 안에 자연히 들어올 때만 표시 */
    const minC = rawMin - rawRange * 0.08;
    const maxC = rawMax + rawRange * 0.08;
    const range = maxC - minC || 1;

    const px = (i) => PAD.l + (i / (candles.length - 1)) * iW;
    const py = (v) => PAD.t + iH - ((v - minC) / range) * iH;

    const pointsArr = candles.map((c, i) => [px(i), py(c.close)]);
    const linePath  = catmullRomPath(pointsArr);
    const fillPath  = `${linePath} L ${px(candles.length - 1)} ${PAD.t + iH} L ${PAD.l} ${PAD.t + iH} Z`;

    const firstClose = closes[0], lastClose = closes[closes.length - 1];
    const isUp  = lastClose >= firstClose;
    const color = isUp ? '#2F9E44' : '#E03131';

    const yTicks = [minC, minC + range / 2, maxC];
    const xIdxs  = [0, Math.floor((candles.length - 1) / 2), candles.length - 1];
    const hovered = hoverIdx !== null ? candles[hoverIdx] : null;

    /* 시간외(extended) 연속 구간 */
    const step = iW / (candles.length - 1);
    const extRegions = [];
    for (let i = 0; i < candles.length; i++) {
        if (!candles[i].extended) continue;
        const start = i;
        while (i + 1 < candles.length && candles[i + 1].extended) i++;
        const left  = Math.max(PAD.l, px(start) - step / 2);
        const right = Math.min(PAD.l + iW, px(i) + step / 2);
        extRegions.push({ left, width: Math.max(0, right - left) });
    }
    const hasExtended = extRegions.length > 0;

    const prevCloseN = prevClose != null ? Number(prevClose) : null;
    const avgPriceN  = avgPrice  != null ? Number(avgPrice)  : null;
    const showPrev   = prevCloseN != null && prevCloseN >= minC && prevCloseN <= maxC;
    const showAvg    = avgPriceN  != null && avgPriceN  >= minC && avgPriceN  <= maxC;

    return (
        <div style={{ position: 'relative', width: '100%' }}>
            <svg viewBox={`0 0 ${W} ${H}`} style={{ width: '100%', overflow: 'visible' }}
                onMouseLeave={() => setHoverIdx(null)}>

                {/* 시간외 구간 음영 */}
                {extRegions.map((r, i) => (
                    <rect key={`ext${i}`} x={r.left} y={PAD.t} width={r.width} height={iH}
                        fill="var(--color-text-3)" fillOpacity="0.07" />
                ))}

                {/* Y축 눈금선 */}
                {yTicks.map((v, i) => (
                    <g key={i}>
                        <line x1={PAD.l} y1={py(v)} x2={PAD.l + iW} y2={py(v)}
                            stroke="var(--color-border)" strokeWidth="0.5" strokeDasharray="3,3" />
                        <text x={PAD.l - 4} y={py(v) + 4} textAnchor="end"
                            fontSize="9" fill="var(--color-text-3)">
                            {Math.round(v).toLocaleString('ko-KR')}
                        </text>
                    </g>
                ))}

                {/* X축 눈금 */}
                {xIdxs.map(i => (
                    <text key={i} x={px(i)} y={H - 4} textAnchor="middle"
                        fontSize="9" fill="var(--color-text-3)">
                        {xAxisLabel(candles[i].date)}
                    </text>
                ))}

                {/* 전일 종가 기준선 */}
                {showPrev && (
                    <g>
                        <line x1={PAD.l} y1={py(prevCloseN)} x2={PAD.l + iW} y2={py(prevCloseN)}
                            stroke="#868E96" strokeWidth="1" strokeDasharray="4,3" opacity="0.75" />
                        <text x={PAD.l + iW + 3} y={py(prevCloseN) + 3.5} fontSize="8"
                            fill="#868E96" opacity="0.95">전일</text>
                    </g>
                )}

                {/* 평단가 기준선 */}
                {showAvg && (
                    <g>
                        <line x1={PAD.l} y1={py(avgPriceN)} x2={PAD.l + iW} y2={py(avgPriceN)}
                            stroke="#F59F00" strokeWidth="1.2" strokeDasharray="5,3" opacity="0.9" />
                        <text x={PAD.l + iW + 3} y={py(avgPriceN) + 3.5} fontSize="8"
                            fill="#F59F00" opacity="1">평단</text>
                    </g>
                )}

                {/* 채우기 (smooth) */}
                <path d={fillPath} fill={color} fillOpacity="0.08" />

                {/* 라인 (smooth) */}
                <path d={linePath} fill="none" stroke={color} strokeWidth="1.8"
                    strokeLinejoin="round" strokeLinecap="round" />

                {/* 호버 감지 투명 레이어 */}
                {candles.map((c, i) => (
                    <rect key={i} x={px(i) - iW / candles.length / 2} y={PAD.t}
                        width={iW / candles.length} height={iH}
                        fill="transparent"
                        onMouseEnter={() => setHoverIdx(i)} />
                ))}

                {/* 호버 마커 */}
                {hoverIdx !== null && (
                    <>
                        <line x1={px(hoverIdx)} y1={PAD.t} x2={px(hoverIdx)} y2={PAD.t + iH}
                            stroke={color} strokeWidth="1" strokeDasharray="3,2" opacity="0.6" />
                        <circle cx={px(hoverIdx)} cy={py(candles[hoverIdx].close)} r="4"
                            fill={color} stroke="var(--color-bg-surface)" strokeWidth="2" />
                    </>
                )}

                {/* 실시간 라이브 마커 (마지막 점에서 깜빡임) */}
                {live && hoverIdx === null && (
                    <>
                        <line x1={PAD.l} y1={py(lastClose)} x2={PAD.l + iW} y2={py(lastClose)}
                            stroke={color} strokeWidth="0.7" strokeDasharray="2,3" opacity="0.5" />
                        <circle cx={px(candles.length - 1)} cy={py(lastClose)} r="4.5"
                            fill={color} opacity="0.25">
                            <animate attributeName="r" values="4.5;9;4.5" dur="1.4s" repeatCount="indefinite" />
                            <animate attributeName="opacity" values="0.35;0;0.35" dur="1.4s" repeatCount="indefinite" />
                        </circle>
                        <circle cx={px(candles.length - 1)} cy={py(lastClose)} r="3.2"
                            fill={color} stroke="var(--color-bg-surface)" strokeWidth="1.5" />
                    </>
                )}
            </svg>

            {/* 호버 툴팁 */}
            {hovered && (
                <div style={{
                    position: 'absolute', top: 8,
                    left: hoverIdx > candles.length * 0.6 ? 8 : undefined,
                    right: hoverIdx <= candles.length * 0.6 ? 8 : undefined,
                    background: 'var(--color-bg-surface)',
                    border: '1px solid var(--color-border)',
                    borderRadius: 8, padding: '6px 10px', fontSize: '0.78rem',
                    boxShadow: '0 2px 8px rgba(0,0,0,0.12)', pointerEvents: 'none'
                }}>
                    <div style={{ color: 'var(--color-text-2)', marginBottom: 2 }}>
                        {hovered.date}
                        {hovered.extended && <span className="chart-ext-tag">시간외</span>}
                    </div>
                    <div style={{ fontWeight: 700, color }}>{hovered.close.toLocaleString('ko-KR')}</div>
                    <div style={{ fontSize: '0.72rem', color: 'var(--color-text-3)', marginTop: 2 }}>
                        고 {hovered.high.toLocaleString('ko-KR')} · 저 {hovered.low.toLocaleString('ko-KR')}
                    </div>
                    <div style={{ fontSize: '0.72rem', color: 'var(--color-text-3)' }}>
                        거래량 {hovered.volume.toLocaleString('ko-KR')}
                    </div>
                </div>
            )}

            {hasExtended && (
                <div className="chart-ext-legend">
                    <span className="chart-ext-swatch" /> 시간외(프리·애프터마켓)
                </div>
            )}
        </div>
    );
}

/* ── 종목 차트/검색 공통 상수 ── */
const PERIODS = [
    { label: '당일',   value: '1D' },
    { label: '1주',    value: '1W' },
    { label: '1개월', value: '1M' },
    { label: '3개월', value: '3M' },
    { label: '1년',   value: '1Y' },
];
const INTRADAY_PERIODS = ['1D', '1W'];

function mktBadgeClass(mkt) {
    if (!mkt) return 'mkt-default';
    const m = mkt.toUpperCase();
    if (m === 'NASDAQ')    return 'mkt-nasdaq';
    if (m === 'NYSE')      return 'mkt-nyse';
    if (m === 'AMEX')      return 'mkt-amex';
    if (m === 'NYSE ARCA') return 'mkt-nysearca';
    if (m === 'KOSPI')     return 'mkt-kospi';
    if (m === 'KOSDAQ')    return 'mkt-kosdaq';
    return 'mkt-default';
}

/* ── 종목 검색 모달 (검색 → 선택 → 상세 페이지로 이동) ── */
function StockSearchModal({ investApi, onClose, onNavigate }) {
    const [query, setQuery]             = useState('');
    const [suggestions, setSuggestions] = useState([]);
    const [sugLoading, setSugLoading]   = useState(false);
    const [showSug, setShowSug]         = useState(false);
    const debounceRef                   = useRef(null);
    const wrapRef                       = useRef(null);

    const handleQueryChange = (val) => {
        setQuery(val);
        clearTimeout(debounceRef.current);
        if (!val.trim()) { setSuggestions([]); setShowSug(false); return; }
        setSugLoading(true);
        debounceRef.current = setTimeout(async () => {
            try {
                setSuggestions((await investApi.searchStocks(val.trim())) ?? []);
                setShowSug(true);
            } catch { setSuggestions([]); setShowSug(true); } finally { setSugLoading(false); }
        }, 300);
    };

    useEffect(() => {
        const handler = (e) => { if (wrapRef.current && !wrapRef.current.contains(e.target)) setShowSug(false); };
        document.addEventListener('mousedown', handler);
        return () => document.removeEventListener('mousedown', handler);
    }, []);

    useEffect(() => {
        const handler = (e) => { if (e.key === 'Escape') onClose(); };
        document.addEventListener('keydown', handler);
        return () => document.removeEventListener('keydown', handler);
    }, [onClose]);

    return (
        <div className="modal-backdrop" onClick={onClose}>
            <div className="modal stock-search-modal" onClick={e => e.stopPropagation()}>

                <div className="stock-search-header">
                    <div ref={wrapRef} className="stock-search-input-wrap">
                        <svg className="stock-search-icon" width="15" height="15" viewBox="0 0 24 24" fill="none"
                             stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                            <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
                        </svg>
                        <input
                            type="text"
                            className="stock-search-input"
                            placeholder="종목명 또는 코드 (삼성전자 · NVDA · 005930)"
                            value={query}
                            onChange={e => handleQueryChange(e.target.value)}
                            onFocus={() => suggestions.length > 0 && setShowSug(true)}
                            autoFocus
                        />
                        {sugLoading && <div className="stock-search-spinner" />}

                        {showSug && suggestions.length > 0 && (
                            <ul className="stock-dropdown">
                                {suggestions.map(item => (
                                    <li key={item.stockCode} className="stock-dropdown-item"
                                        onClick={() => onNavigate(item)}>
                                        <span className="stock-dropdown-flag">{item.country === 'KR' ? '🇰🇷' : '🇺🇸'}</span>
                                        <div className="stock-dropdown-names">
                                            <div className="stock-dropdown-primary">{item.nameKr || item.nameEn}</div>
                                            {item.nameKr && item.nameEn && (
                                                <div className="stock-dropdown-secondary">{item.nameEn}</div>
                                            )}
                                        </div>
                                        <div className="stock-dropdown-right">
                                            <div className="stock-dropdown-code">{item.stockCode}</div>
                                            <span className={`stock-mkt-badge ${mktBadgeClass(item.market)}`}>{item.market}</span>
                                        </div>
                                    </li>
                                ))}
                            </ul>
                        )}
                        {showSug && !sugLoading && suggestions.length === 0 && query.trim() && (
                            <div className="stock-dropdown">
                                <div className="stock-dropdown-empty">검색 결과가 없습니다</div>
                            </div>
                        )}
                    </div>
                    <button className="btn-icon" onClick={onClose} style={{ flexShrink: 0, fontSize: '0.9rem' }}>✕</button>
                </div>

                {!query.trim() && (
                    <div className="stock-search-body">
                        <div className="stock-search-empty">
                            <span className="stock-search-empty-icon">📈</span>
                            종목명이나 코드를 검색하세요.<br />
                            <span style={{ fontSize: '0.76rem' }}>예: 삼성전자 · 테슬라 · NVDA · 005930</span>
                        </div>
                    </div>
                )}
            </div>
        </div>
    );
}

/* ── 종목 상세 페이지 (풀페이지) ── */
function StockDetailPage({ stockCode, stockItem, position, investApi, hasTossKey, onRegisterKey, onBack }) {
    const [period, setPeriod]               = useState('1D');
    const [chartData, setChartData]         = useState(null);
    const [chartLoading, setChartLoading]   = useState(false);
    const [chartError, setChartError]       = useState('');
    const [detail, setDetail]               = useState(null);
    const [detailLoading, setDetailLoading] = useState(false);
    const [livePrice, setLivePrice]         = useState(null);
    const [orderModal, setOrderModal]       = useState(null);

    const country    = detail?.country ?? stockItem?.country ?? (position?.currency === 'USD' ? 'US' : 'KR');
    const isUs       = country !== 'KR';
    const isIntraday = INTRADAY_PERIODS.includes(period);

    const fetchChart = async (per, silent = false) => {
        if (!silent) { setChartLoading(true); setChartError(''); setChartData(null); }
        try {
            const data = await investApi.getStockChart(stockCode, per);
            if (!data?.candles?.length) { if (!silent) setChartError('차트 데이터가 없습니다.'); return; }
            setChartData(data);
        } catch (err) { if (!silent) setChartError(errorMessage(err, '조회 실패')); }
        finally { if (!silent) setChartLoading(false); }
    };

    const fetchQuote = async () => {
        try {
            const data = await investApi.getStockPrice(stockCode);
            if (data?.currentPrice != null) setLivePrice(data);
        } catch { /* ignore */ }
    };

    const fetchDetail = async () => {
        setDetailLoading(true);
        try {
            setDetail(await investApi.getStockDetail(stockCode));
        } catch { /* ignore */ } finally { setDetailLoading(false); }
    };

    useEffect(() => { setPeriod('1D'); setLivePrice(null); fetchChart('1D'); fetchDetail(); }, [stockCode]);

    const handlePeriod = (p) => { setPeriod(p); setLivePrice(null); fetchChart(p); };

    /* 실시간 폴링: 인트라데이일 때 현재가 6초·캔들 60초 갱신 (탭 비활성 시 중단) */
    useEffect(() => {
        if (!INTRADAY_PERIODS.includes(period)) { setLivePrice(null); return; }
        fetchQuote();
        const priceTimer = setInterval(() => { if (!document.hidden) fetchQuote(); }, 6000);
        const candleTimer = setInterval(() => { if (!document.hidden) fetchChart(period, true); }, 60000);
        return () => { clearInterval(priceTimer); clearInterval(candleTimer); };
    }, [stockCode, period]);

    useEffect(() => {
        const handler = (e) => { if (e.key === 'Escape') onBack(); };
        document.addEventListener('keydown', handler);
        return () => document.removeEventListener('keydown', handler);
    }, [onBack]);

    /* liveOn: 폴링된 현재가 보유 여부(히어로·뱃지용)
       tipLive: 차트 끝점을 라이브 값으로 덮을지 — 마지막 캔들이 시간외면 그 가격을
                정규장 현재가로 덮으면 어긋나므로 정규장 캔들일 때만 덮음 */
    const baseCandles = chartData?.candles ?? [];
    const lastIsExtended = baseCandles.at(-1)?.extended === true;
    const liveOn  = isIntraday && livePrice?.currentPrice != null;
    const tipLive = liveOn && !lastIsExtended;
    const displayCandles = (tipLive && baseCandles.length > 0)
        ? baseCandles.map((c, i) => i === baseCandles.length - 1 ? { ...c, close: Number(livePrice.currentPrice) } : c)
        : baseCandles;

    const firstClose = displayCandles[0]?.close ?? 0;
    const lastClose  = displayCandles.at(-1)?.close ?? 0;
    /* 인트라데이는 전일 종가 대비(라이브), 그 외는 구간 시작 대비 */
    const chartChange    = liveOn ? Number(livePrice.priceChange ?? 0)         : lastClose - firstClose;
    const chartChangePct = liveOn ? Number(livePrice.priceChangeRate ?? 0)     : (firstClose > 0 ? (chartChange / firstClose) * 100 : 0);
    const chartIsUp      = chartChange >= 0;

    const stockName = detail?.stockName || position?.stockName || stockItem?.nameKr || stockItem?.nameEn || stockCode;
    const market    = detail?.market || stockItem?.market;
    const curPrice  = (liveOn ? Number(livePrice.currentPrice) : null) ?? detail?.currentPrice ?? position?.currentPrice;
    const heroChange = liveOn ? Number(livePrice.priceChange ?? 0) : (detail?.priceChange ?? 0);
    const heroChangeRate = liveOn ? Number(livePrice.priceChangeRate ?? 0) : detail?.priceChangeRate;
    const dailyUp   = heroChange >= 0;
    const marketStateLabel = { REGULAR: null, PRE: '장전', POST: '장후', CLOSED: '장마감' }[livePrice?.marketState] ?? null;

    const priceStr = (p) => isUs ? `$${fmtDec(p)}` : `${fmt(p)}원`;

    return (
        <div className="stock-page">

            {/* 뒤로가기 브레드크럼 */}
            <div className="stock-page-breadcrumb">
                <button className="stock-page-back-btn" onClick={onBack}>← 뒤로</button>
                <span className="stock-page-breadcrumb-sep">/</span>
                <span className="stock-page-breadcrumb-name">{stockName}</span>
            </div>

            {/* 히어로 */}
            <div className="stock-page-hero">
                <div className="stock-page-hero-left">
                    <span className="stock-page-flag">{isUs ? '🇺🇸' : '🇰🇷'}</span>
                    <div>
                        <div className="stock-page-stock-name">{stockName}</div>
                        <div className="stock-page-stock-meta">
                            <span className="stock-chart-code-label">{stockCode}</span>
                            {market && <span className={`stock-mkt-badge ${mktBadgeClass(market)}`}>{market}</span>}
                            {position && (
                                <span className="broker-tag" style={{ '--broker-color': BROKER_COLORS[position.brokerCode] ?? '#868E96' }}>
                                    <span className="broker-tag-dot" />
                                    {BROKER_LABELS[position.brokerCode] ?? position.brokerCode}
                                    {position.accountNickname && <span className="broker-tag-account">· {position.accountNickname}</span>}
                                </span>
                            )}
                        </div>
                    </div>
                </div>
                <div className="stock-page-hero-price">
                    {detailLoading && !detail && <div className="spinner-sm" />}
                    {curPrice != null && (
                        <>
                            <div className="stock-page-price" style={{ color: dailyUp ? 'var(--color-up)' : 'var(--color-down)' }}>
                                {priceStr(curPrice)}
                                {liveOn && marketStateLabel == null && <span className="live-dot" title="실시간" />}
                            </div>
                            {(heroChange != null && (liveOn || detail?.priceChange != null)) && (
                                <div className="stock-page-price-change" style={{ color: dailyUp ? 'var(--color-up)' : 'var(--color-down)' }}>
                                    {dailyUp ? '▲' : '▼'} {priceStr(Math.abs(heroChange))}
                                    {heroChangeRate != null && <>{' '}({heroChangeRate >= 0 ? '+' : ''}{fmtDec(heroChangeRate)}%)</>}
                                </div>
                            )}
                        </>
                    )}
                </div>
            </div>

            {/* 바디: 차트(좌) + 사이드바(우) */}
            <div className="stock-page-body">

                {/* 차트 */}
                <div className="stock-page-chart-col">
                    <div className="card stock-page-chart-card">
                        {hasTossKey === false && (
                            <div className="toss-key-notice">
                                <span>📈 <strong>토스증권 API 키</strong>를 등록하면 토스 실시세로 차트가 표시됩니다. <span className="toss-key-notice-sub">(현재는 Yahoo 데이터)</span></span>
                                <button className="toss-key-notice-btn" onClick={onRegisterKey}>토스 키 등록</button>
                            </div>
                        )}
                        <div className="stock-page-chart-toolbar">
                            <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8, fontSize: '0.88rem', fontWeight: 600, color: chartIsUp ? 'var(--color-up)' : 'var(--color-down)' }}>
                                {chartData && !chartLoading
                                    ? `${chartIsUp ? '▲' : '▼'} ${Math.abs(chartChange).toLocaleString('ko-KR')} (${chartIsUp ? '+' : ''}${chartChangePct.toFixed(2)}%)`
                                    : ''}
                                {isIntraday && (liveOn
                                    ? (marketStateLabel
                                        ? <span className="live-badge live-badge--off">{marketStateLabel}</span>
                                        : <span className="live-badge"><span className="live-dot" />LIVE</span>)
                                    : null)}
                            </span>
                            <div className="period-pills">
                                {PERIODS.map(p => (
                                    <button key={p.value} className={`period-pill ${period === p.value ? 'active' : ''}`}
                                        onClick={() => handlePeriod(p.value)}>{p.label}</button>
                                ))}
                            </div>
                        </div>
                        {chartLoading && <div style={{ display: 'flex', justifyContent: 'center', padding: '60px 0' }}><div className="spinner" /></div>}
                        {chartError && <div className="form-error">{chartError}</div>}
                        {chartData && !chartLoading && displayCandles.length > 0 && (
                            <>
                                <LineChart
                                    candles={displayCandles}
                                    live={tipLive}
                                    prevClose={period === '1D' ? (livePrice?.prevClosePrice ?? detail?.prevClosePrice ?? null) : null}
                                    avgPrice={period !== '1D' && position ? Number(position.avgPrice) : null}
                                />
                                <div className="stock-chart-footer" style={{ marginTop: 6 }}>
                                    <span>{displayCandles[0]?.date} ~ {displayCandles.at(-1)?.date}{isIntraday && isUs ? ' (ET)' : ''}</span>
                                    <span>
                                        {isIntraday ? (period === '1D' ? '1분봉' : '15분봉') : '일봉'} · {displayCandles.length}개
                                        {isIntraday && isUs && ' · 미동부시간 기준'}
                                        {isIntraday && displayCandles.some(c => c.extended) && ' · 시간외 포함'}
                                    </span>
                                </div>
                            </>
                        )}
                    </div>

                </div>

                {/* 사이드바 */}
                <div className="stock-page-info-col">

                    {/* 시세 지표 */}
                    <div className="card">
                        <div className="card-title">시세 정보</div>
                        {detailLoading && !detail && <div style={{ display:'flex', justifyContent:'center', padding:'20px' }}><div className="spinner-sm" /></div>}
                        {detail && (
                            <div className="stock-fundamental" style={{ margin: 0 }}>
                                <div className="fundamental-row">
                                    {detail.openPrice     != null && <div className="fundamental-item"><span className="fundamental-label">시가</span><span className="fundamental-value">{priceStr(detail.openPrice)}</span></div>}
                                    {detail.highPrice     != null && <div className="fundamental-item"><span className="fundamental-label">고가</span><span className="fundamental-value" style={{ color:'var(--color-up)' }}>{priceStr(detail.highPrice)}</span></div>}
                                    {detail.lowPrice      != null && <div className="fundamental-item"><span className="fundamental-label">저가</span><span className="fundamental-value" style={{ color:'var(--color-down)' }}>{priceStr(detail.lowPrice)}</span></div>}
                                    {detail.prevClosePrice != null && <div className="fundamental-item"><span className="fundamental-label">전일종가</span><span className="fundamental-value">{priceStr(detail.prevClosePrice)}</span></div>}
                                    {detail.volume        != null && <div className="fundamental-item"><span className="fundamental-label">거래량</span><span className="fundamental-value">{Number(detail.volume).toLocaleString('ko-KR')}</span></div>}
                                    {detail.tradingAmount != null && <div className="fundamental-item"><span className="fundamental-label">거래대금</span><span className="fundamental-value">{formatLargeKRW(detail.tradingAmount)}</span></div>}
                                </div>
                                {(detail.weekHigh52 != null || detail.weekLow52 != null) && (
                                    <div className="fundamental-52w">
                                        <span className="fundamental-label">52주 고저</span>
                                        <div className="fundamental-52w-bar-wrap">
                                            {detail.weekLow52  != null && <span className="fundamental-52w-low">{priceStr(detail.weekLow52)}</span>}
                                            <div className="fundamental-52w-bar">
                                                {detail.weekLow52 != null && detail.weekHigh52 != null && detail.currentPrice != null && (() => {
                                                    const lo = parseFloat(detail.weekLow52), hi = parseFloat(detail.weekHigh52), cur = parseFloat(detail.currentPrice);
                                                    const pct = hi > lo ? Math.max(0, Math.min(100, (cur - lo) / (hi - lo) * 100)) : 50;
                                                    return (<><div className="fundamental-52w-fill" style={{ width:`${pct}%` }} /><div className="fundamental-52w-marker" style={{ left:`${pct}%` }} /></>);
                                                })()}
                                            </div>
                                            {detail.weekHigh52 != null && <span className="fundamental-52w-high">{priceStr(detail.weekHigh52)}</span>}
                                        </div>
                                    </div>
                                )}
                                {!isUs && (detail.per != null || detail.pbr != null || detail.eps != null || detail.marketCap != null) && (
                                    <div className="fundamental-row">
                                        {detail.per  != null && <div className="fundamental-item"><span className="fundamental-label">PER</span><span className="fundamental-value">{fmtDec(detail.per)}배</span></div>}
                                        {detail.pbr  != null && <div className="fundamental-item"><span className="fundamental-label">PBR</span><span className="fundamental-value">{fmtDec(detail.pbr)}배</span></div>}
                                        {detail.eps  != null && <div className="fundamental-item"><span className="fundamental-label">EPS</span><span className="fundamental-value">{fmt(detail.eps)}원</span></div>}
                                        {detail.bps  != null && <div className="fundamental-item"><span className="fundamental-label">BPS</span><span className="fundamental-value">{fmt(detail.bps)}원</span></div>}
                                        {detail.dividendYield != null && <div className="fundamental-item"><span className="fundamental-label">배당수익률</span><span className="fundamental-value">{fmtDec(detail.dividendYield)}%</span></div>}
                                        {detail.marketCap     != null && <div className="fundamental-item"><span className="fundamental-label">시가총액</span><span className="fundamental-value">{formatLargeKRW(detail.marketCap)}</span></div>}
                                    </div>
                                )}
                            </div>
                        )}
                    </div>

                    {/* 내 보유 현황 (포지션에서 진입한 경우) */}
                    {position && (
                        <div className="card">
                            <div className="card-title">내 보유 현황</div>
                            <div className="stock-pos-grid">
                                <div className="stock-pos-item"><span className="stock-pos-label">보유 수량</span><span className="stock-pos-value">{fmt(position.quantity)}주</span></div>
                                <div className="stock-pos-item"><span className="stock-pos-label">평균 단가</span><span className="stock-pos-value">{priceStr(position.avgPrice)}</span></div>
                                <div className="stock-pos-item"><span className="stock-pos-label">현재가</span><span className="stock-pos-value">{priceStr(position.currentPrice)}</span></div>
                                <div className="stock-pos-item">
                                    <span className="stock-pos-label">평가금액</span>
                                    <span className="stock-pos-value">
                                        {priceStr(position.evaluationAmount)}
                                        {isUs && <div style={{ fontSize:'0.72rem', color:'var(--color-text-2)' }}>≈ {fmt(position.evaluationAmountKrw)}원</div>}
                                    </span>
                                </div>
                                <div className="stock-pos-item">
                                    <span className="stock-pos-label">평가손익</span>
                                    <span className="stock-pos-value" style={{ color: colorPnl(position.profitAmount) }}>
                                        {position.profitAmount >= 0 ? '+' : ''}{priceStr(Math.abs(position.profitAmount))}
                                        <div style={{ fontSize:'0.8rem' }}>{fmtPct(position.profitRate)}</div>
                                    </span>
                                </div>
                                <div className="stock-pos-item"><span className="stock-pos-label">포트 비중</span><span className="stock-pos-value">{parseFloat(position.weight).toFixed(1)}%</span></div>
                            </div>
                            <div className="stock-page-order-bar">
                                <button className="order-bar-btn buy"  onClick={() => setOrderModal('BUY')}>매수</button>
                                <button className="order-bar-btn sell" onClick={() => setOrderModal('SELL')}>매도</button>
                            </div>
                        </div>
                    )}
                </div>
            </div>

            {orderModal && position && (
                <OrderModal
                    position={position}
                    initialOrderType={orderModal}
                    investApi={investApi}
                    onClose={() => setOrderModal(null)}
                />
            )}
        </div>
    );
}

/* ── 주문 모달 ── */
function OrderModal({ position, initialOrderType = 'BUY', investApi, onClose }) {
    const [orderType, setOrderType] = useState(initialOrderType);
    const [priceType, setPriceType] = useState('LIMIT');
    const [quantity,  setQuantity]  = useState('');
    const [price,     setPrice]     = useState(position.currentPrice ? String(Math.round(position.currentPrice)) : '');
    const [submitting, setSubmitting] = useState(false);
    const [result,    setResult]    = useState(null); /* { status, orderId, message } */

    const isUs     = position.currency === 'USD';
    const total    = (parseFloat(quantity) || 0) * (parseFloat(price) || 0);
    const isBuy    = orderType === 'BUY';

    useEffect(() => {
        const handler = (e) => { if (e.key === 'Escape') onClose(); };
        document.addEventListener('keydown', handler);
        return () => document.removeEventListener('keydown', handler);
    }, [onClose]);

    const handleSubmit = async () => {
        if (!quantity || parseFloat(quantity) <= 0) return;
        if (priceType === 'LIMIT' && (!price || parseFloat(price) <= 0)) return;
        setSubmitting(true);
        setResult(null);
        try {
            setResult(await investApi.placeOrder({
                brokerKeyId: position.keyId,
                stockCode:   position.stockCode,
                orderType,
                priceType,
                quantity:    parseInt(quantity, 10),
                price:       priceType === 'MARKET' ? 0 : parseFloat(price),
            }));
        } catch (err) {
            setResult({ status: 'FAILED', message: errorMessage(err, '주문 실패') });
        } finally {
            setSubmitting(false);
        }
    };

    return (
        <div className="modal-backdrop" onClick={onClose}>
            <div className="modal order-modal" onClick={e => e.stopPropagation()}>

                <div className="modal-header">
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                        <span style={{ fontSize: '1.1rem' }}>{isUs ? '🇺🇸' : '🇰🇷'}</span>
                        <div>
                            <div style={{ fontWeight: 700 }}>{position.stockName || position.stockCode}</div>
                            <div style={{ fontSize: '0.78rem', color: 'var(--color-text-3)', marginTop: 2 }}>
                                {position.stockCode}
                                {position.currentPrice > 0 && (
                                    <span style={{ marginLeft: 8 }}>
                                        현재가 {isUs ? `$${fmtDec(position.currentPrice)}` : `${fmt(position.currentPrice)}원`}
                                    </span>
                                )}
                            </div>
                        </div>
                    </div>
                    <button className="btn-icon" onClick={onClose}>✕</button>
                </div>

                <div className="modal-body">
                    {/* 매수/매도 탭 */}
                    <div className="order-type-tabs">
                        <button
                            className={`order-type-tab buy ${orderType === 'BUY' ? 'active' : ''}`}
                            onClick={() => { setOrderType('BUY'); setResult(null); }}
                        >매수</button>
                        <button
                            className={`order-type-tab sell ${orderType === 'SELL' ? 'active' : ''}`}
                            onClick={() => { setOrderType('SELL'); setResult(null); }}
                        >매도</button>
                    </div>

                    {/* 가격 유형 */}
                    <div className="form-group">
                        <label className="form-label">주문 유형</label>
                        <div className="order-price-type-row">
                            {['LIMIT', 'MARKET'].map(t => (
                                <button
                                    key={t}
                                    className={`order-price-type-btn ${priceType === t ? 'active' : ''}`}
                                    onClick={() => setPriceType(t)}
                                >
                                    {t === 'LIMIT' ? '지정가' : '시장가'}
                                </button>
                            ))}
                        </div>
                    </div>

                    {/* 가격 입력 (지정가만) */}
                    {priceType === 'LIMIT' && (
                        <div className="form-group">
                            <label className="form-label">주문 가격 {isUs ? '(USD)' : '(원)'}</label>
                            <input
                                className="form-input"
                                type="number"
                                min="0"
                                step={isUs ? '0.01' : '1'}
                                value={price}
                                onChange={e => setPrice(e.target.value)}
                                placeholder={isUs ? '0.00' : '0'}
                            />
                        </div>
                    )}

                    {/* 수량 입력 */}
                    <div className="form-group">
                        <label className="form-label">수량 (주)</label>
                        <input
                            className="form-input"
                            type="number"
                            min="1"
                            step="1"
                            value={quantity}
                            onChange={e => setQuantity(e.target.value)}
                            placeholder="0"
                        />
                    </div>

                    {/* 주문 총액 */}
                    {priceType === 'LIMIT' && parseFloat(quantity) > 0 && parseFloat(price) > 0 && (
                        <div className="order-total-row">
                            <span className="order-total-label">주문 총액</span>
                            <span className="order-total-value">
                                {isUs ? `$${fmtDec(total)}` : `${fmt(total)}원`}
                            </span>
                        </div>
                    )}

                    {/* 결과 */}
                    {result && (
                        <div className={`order-result ${result.status === 'FAILED' ? 'error' : 'success'}`}
                             role={result.status === 'FAILED' ? 'alert' : 'status'}>
                            <p className="order-result-msg">
                                {result.status === 'FAILED' && <ErrorNoticeIcon />}
                                {result.status === 'MOCK' && <span className="order-mock-badge">모의</span>}
                                <span>{result.message}</span>
                            </p>
                            {result.orderId && (
                                <div className="order-result-id">주문번호: {result.orderId}</div>
                            )}
                        </div>
                    )}
                </div>

                <div className="modal-footer">
                    <button className="btn-secondary" onClick={onClose}>닫기</button>
                    <button
                        className={`order-submit-btn ${isBuy ? 'buy' : 'sell'}`}
                        onClick={handleSubmit}
                        disabled={submitting || !quantity || parseFloat(quantity) <= 0 || (priceType === 'LIMIT' && (!price || parseFloat(price) <= 0))}
                    >
                        {submitting ? '처리 중...' : isBuy ? '매수 주문' : '매도 주문'}
                    </button>
                </div>
            </div>
        </div>
    );
}

/* ── 스텔스(몰컴) 모드 — 엑셀 위장 뷰 ── */
function StealthView({ dashboard, stealthTab, onTabChange, onExit }) {
    const d            = dashboard;
    const positions    = d?.positions    ?? [];
    const transactions = d?.transactions ?? [];

    const assetCols = ['A','B','C','D','E','F','G','H','I'];
    const assetHdrs = ['품목코드','품목명','수량(단위)','매입단가','현재단가','평가금액','손익차이','수익률','구성비(%)'];
    const txCols    = ['A','B','C','D','E','F','G'];
    const txHdrs    = ['거래일자','품목명','구분','수량','단가(원)','금액(원)','담당계좌'];

    const cols = stealthTab === 'assets' ? assetCols : txCols;

    const cs = (right = false, fg = null) => ({
        border: '1px solid #D0D7DE', padding: '1px 7px',
        textAlign: right ? 'right' : 'left',
        color: fg ?? '#1a1a1a', whiteSpace: 'nowrap',
        maxWidth: 180, overflow: 'hidden', textOverflow: 'ellipsis',
        height: 18, fontSize: '11px'
    });
    const rn = { background: '#F2F2F2', border: '1px solid #D0D7DE', textAlign: 'center', color: '#666', padding: '1px 5px', fontSize: '10px', minWidth: 28, userSelect: 'none' };
    const ch = { background: '#F2F2F2', border: '1px solid #D0D7DE', padding: '2px 14px', textAlign: 'center', color: '#666', fontWeight: 'normal', fontSize: '11px', userSelect: 'none' };

    const formula = stealthTab === 'assets'
        ? '=VLOOKUP(A3,자산기준표!$A:$I,6,FALSE)'
        : '=IFERROR(INDEX(원장!$F:$F,MATCH(A3&B3,원장!$A:$A&원장!$B:$B,0)),"")';

    const totalAsset  = d?.totalEvaluation ?? 0;
    const totalProfit = d?.totalProfit ?? 0;
    const profitRate  = d?.totalProfitRate ?? 0;
    const dataRows    = stealthTab === 'assets' ? positions : transactions;

    return (
        <div style={{ fontFamily: "'맑은 고딕', Calibri, Arial, sans-serif", fontSize: '12px', background: '#fff', height: '100vh', display: 'flex', flexDirection: 'column', userSelect: 'none' }}>

            {/* 타이틀 바 */}
            <div style={{ background: '#217346', color: '#fff', padding: '3px 10px', display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexShrink: 0 }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: '12px' }}>
                    <span>🗎</span>
                    <span>2026년도 예산집행 현황 분석.xlsx - Microsoft Excel</span>
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: 2, fontSize: '11px' }}>
                    <button onClick={onExit} style={{ background: 'rgba(255,255,255,0.15)', border: 'none', color: '#fff', padding: '2px 8px', cursor: 'pointer', borderRadius: 2, fontSize: '10px' }}>
                        일반 보기 (Alt+Z)
                    </button>
                    <span style={{ padding: '2px 7px', opacity: 0.6 }}>━</span>
                    <span style={{ padding: '2px 7px', opacity: 0.6 }}>□</span>
                    <span style={{ padding: '2px 7px', opacity: 0.6 }}>✕</span>
                </div>
            </div>

            {/* 리본 탭 */}
            <div style={{ background: '#EDEDED', borderBottom: '1px solid #BDBDBD', flexShrink: 0 }}>
                <div style={{ display: 'flex', padding: '0 6px', fontSize: '11px' }}>
                    {['파일','홈','삽입','페이지 레이아웃','수식','데이터','검토','보기'].map((t, i) => (
                        <span key={t} style={{
                            padding: '5px 10px', cursor: 'default', color: '#333',
                            background: i === 1 ? '#fff' : 'transparent',
                            borderTop: i === 1 ? '2px solid #217346' : '2px solid transparent'
                        }}>{t}</span>
                    ))}
                </div>
                <div style={{ background: '#fff', borderTop: '1px solid #BDBDBD', padding: '3px 12px', display: 'flex', gap: 14, alignItems: 'center', fontSize: '11px' }}>
                    <div style={{ display: 'flex', gap: 5, alignItems: 'center', borderRight: '1px solid #D0D0D0', paddingRight: 12 }}>
                        <span style={{ color: '#444' }}>맑은 고딕</span>
                        <span style={{ color: '#888', fontSize: '9px' }}>▾</span>
                        <span style={{ color: '#444', marginLeft: 4 }}>11</span>
                        <span style={{ color: '#888', fontSize: '9px' }}>▾</span>
                    </div>
                    <div style={{ display: 'flex', gap: 5, alignItems: 'center', borderRight: '1px solid #D0D0D0', paddingRight: 12 }}>
                        <span style={{ fontWeight: 'bold', padding: '0 3px', border: '1px solid #ccc', background: '#f5f5f5', cursor: 'default' }}>B</span>
                        <span style={{ fontStyle: 'italic', padding: '0 3px', border: '1px solid #ccc', background: '#f5f5f5', cursor: 'default' }}>I</span>
                        <span style={{ textDecoration: 'underline', padding: '0 3px', border: '1px solid #ccc', background: '#f5f5f5', cursor: 'default' }}>U</span>
                    </div>
                    <div style={{ display: 'flex', gap: 8, alignItems: 'center', borderRight: '1px solid #D0D0D0', paddingRight: 12 }}>
                        <span style={{ color: '#555' }}>≡</span><span style={{ color: '#555' }}>☰</span><span style={{ color: '#555' }}>≡</span>
                    </div>
                    <div style={{ display: 'flex', gap: 6, alignItems: 'center', color: '#555' }}>
                        <span>일반 ▾</span><span>%</span><span>,</span><span>.0</span>
                    </div>
                </div>
            </div>

            {/* 수식 입력줄 */}
            <div style={{ background: '#F5F5F5', borderBottom: '1px solid #BDBDBD', padding: '2px 8px', display: 'flex', alignItems: 'center', gap: 8, flexShrink: 0 }}>
                <div style={{ border: '1px solid #BDBDBD', padding: '1px 8px', minWidth: 52, textAlign: 'center', background: '#fff', fontSize: '11px' }}>B3</div>
                <span style={{ color: '#666', fontStyle: 'italic', fontSize: '12px' }}>fx</span>
                <div style={{ flex: 1, background: '#fff', border: '1px solid #BDBDBD', padding: '1px 6px', fontFamily: 'monospace', fontSize: '11px' }}>{formula}</div>
            </div>

            {/* 셀 그리드 */}
            <div style={{ flex: 1, overflow: 'auto', background: '#fff' }}>
                <table style={{ borderCollapse: 'collapse', fontSize: '11px' }}>
                    <thead>
                        <tr>
                            <th style={rn}></th>
                            {cols.map(c => <th key={c} style={ch}>{c}</th>)}
                        </tr>
                        <tr>
                            <td style={rn}>1</td>
                            {(stealthTab === 'assets' ? assetHdrs : txHdrs).map((h, i) => (
                                <td key={i} style={{ ...cs(false), background: '#E2EFDA', border: '1px solid #BDBDBD', fontWeight: 'bold', padding: '2px 8px' }}>{h}</td>
                            ))}
                        </tr>
                    </thead>
                    <tbody>
                        {stealthTab === 'assets' && positions.map((p, i) => {
                            const pnlFg  = p.profitAmount > 0 ? '#C00000' : p.profitAmount < 0 ? '#0563C1' : '#1a1a1a';
                            const rateFg = p.profitRate  > 0 ? '#C00000' : p.profitRate  < 0 ? '#0563C1' : '#1a1a1a';
                            return (
                                <tr key={i} style={{ background: i % 2 === 0 ? '#fff' : '#F9F9F9' }}>
                                    <td style={rn}>{i + 2}</td>
                                    <td style={cs()}>{p.stockCode}</td>
                                    <td style={cs()}>{p.stockName || p.stockCode}</td>
                                    <td style={cs(true)}>{fmt(p.quantity)}</td>
                                    <td style={cs(true)}>{fmt(p.avgPrice)}</td>
                                    <td style={cs(true)}>{fmt(p.currentPrice)}</td>
                                    <td style={cs(true)}>{fmt(p.evaluationAmountKrw)}</td>
                                    <td style={cs(true, pnlFg)}>{p.profitAmount >= 0 ? '+' : ''}{fmt(p.profitAmount)}</td>
                                    <td style={cs(true, rateFg)}>{fmtPct(p.profitRate)}</td>
                                    <td style={cs(true)}>{parseFloat(p.weight).toFixed(1)}%</td>
                                </tr>
                            );
                        })}
                        {stealthTab === 'transactions' && transactions.map((t, i) => {
                            const isBuy = t.tradeType === 'BUY';
                            return (
                                <tr key={i} style={{ background: i % 2 === 0 ? '#fff' : '#F9F9F9' }}>
                                    <td style={rn}>{i + 2}</td>
                                    <td style={cs()}>{t.tradeDate}</td>
                                    <td style={cs()}>{t.stockName || t.stockCode}</td>
                                    <td style={cs(false, isBuy ? '#C00000' : '#0563C1')}>{isBuy ? '취득' : '처분'}</td>
                                    <td style={cs(true)}>{fmt(t.quantity)}</td>
                                    <td style={cs(true)}>{fmt(t.price)}</td>
                                    <td style={cs(true)}>{fmt(t.amount)}</td>
                                    <td style={cs()}>{t.accountNickname || (BROKER_LABELS[t.brokerCode] ?? t.brokerCode)}</td>
                                </tr>
                            );
                        })}
                        {Array.from({ length: Math.max(4, 18 - dataRows.length) }).map((_, i) => {
                            const rNum = dataRows.length + i + 2;
                            return (
                                <tr key={`e${i}`} style={{ background: rNum % 2 === 0 ? '#fff' : '#F9F9F9' }}>
                                    <td style={rn}>{rNum}</td>
                                    {cols.map(c => <td key={c} style={{ border: '1px solid #E8E8E8', minWidth: 80, height: 17 }}></td>)}
                                </tr>
                            );
                        })}
                    </tbody>
                </table>
            </div>

            {/* 시트 탭 + 상태 바 */}
            <div style={{ flexShrink: 0 }}>
                <div style={{ background: '#F0F0F0', borderTop: '1px solid #BDBDBD', display: 'flex', alignItems: 'flex-end', padding: '0 4px', gap: 1 }}>
                    {[{ key: 'assets', label: '자산현황' }, { key: 'transactions', label: '거래내역' }, { key: '_dummy', label: '요약' }].map(tab => (
                        <button key={tab.key} onClick={() => tab.key !== '_dummy' && onTabChange(tab.key)} style={{
                            padding: '3px 14px', fontSize: '11px',
                            background: stealthTab === tab.key ? '#fff' : '#E4E4E4',
                            border: '1px solid #BDBDBD',
                            borderBottom: stealthTab === tab.key ? '1px solid #fff' : '1px solid #BDBDBD',
                            cursor: 'pointer', color: stealthTab === tab.key ? '#217346' : '#555',
                            fontWeight: stealthTab === tab.key ? 600 : 400,
                            borderRadius: '3px 3px 0 0'
                        }}>{tab.label}</button>
                    ))}
                </div>
                <div style={{ background: '#217346', color: '#fff', padding: '2px 12px', fontSize: '11px', display: 'flex', gap: 24 }}>
                    <span>준비</span>
                    <span>합계: {fmt(totalAsset)}원</span>
                    <span>손익: {totalProfit >= 0 ? '+' : ''}{fmt(totalProfit)}원 ({fmtPct(profitRate)})</span>
                    <span style={{ marginLeft: 'auto' }}>보기: 100%</span>
                </div>
            </div>
        </div>
    );
}

/* ── 알림 설정 모달 (여러 알림 리스트 + 알림별 편집) ── */
const EMPTY_NOTIF_FORM = { label: '', notifyTime: '08:00', active: true, emailEnabled: false, emailAddress: '', kakaoEnabled: false };

/* 알림 설정 모달 전용 온보딩 — 목록 화면과 편집 화면이 서로 달라 두 세트로 분리 */
const NOTIF_LIST_TOUR_STEPS = [
  {
    selector: '[data-tour="notif-add"]',
    title: '새 알림 추가',
    description: '아침 브리핑이나 관심 종목 알림을 원하는 만큼 여러 개 만들 수 있어요.',
  },
];

const NOTIF_EDITOR_TOUR_STEPS = [
  {
    selector: '[data-tour="notif-basic"]',
    title: '기본 설정',
    description: '알림 이름과 발송 시간을 정하고, 켜고 끌 수 있어요.',
  },
  {
    selector: '[data-tour="notif-gmail"]',
    title: 'Gmail 알림',
    description: '이메일로 받고 싶다면 켜고 받을 주소를 입력하세요.',
  },
  {
    selector: '[data-tour="notif-kakao"]',
    title: '카카오톡 알림',
    description: '카카오 계정을 연결하면 매일 아침 카카오톡으로 브리핑을 받을 수 있어요.',
  },
  {
    selector: '[data-tour="notif-watchlist"]',
    title: '브리핑 종목 선택',
    description: '한 번 저장한 뒤, 보유 종목에서 바로 추가하거나 직접 검색해서 관심 종목을 담을 수 있어요.',
  },
];

function NotificationSettingModal({ investApi, positions, onClose }) {
    const [loadingData, setLoadingData] = useState(true);
    const [settings, setSettings]       = useState([]);
    const [editingId, setEditingId]     = useState(null); /* null = 목록, 'new' = 신규 생성, 그 외 = 해당 id 편집 */
    const [toast, setToast]             = useState('');

    const showToast = (msg) => { setToast(msg); setTimeout(() => setToast(''), 2800); };

    const loadSettings = async () => {
        try {
            setSettings((await investApi.listNotificationSettings()) ?? []);
        } catch { /* ignore */ }
    };

    useEffect(() => {
        (async () => { await loadSettings(); setLoadingData(false); })();
    }, []);

    useEffect(() => {
        const handler = (e) => { if (e.key === 'Escape') (editingId ? setEditingId(null) : onClose()); };
        document.addEventListener('keydown', handler);
        return () => document.removeEventListener('keydown', handler);
    }, [onClose, editingId]);

    const kakaoConnected = settings[0]?.kakaoConnected ?? false;

    const handleDeleteSetting = async (id) => {
        if (!window.confirm('이 알림을 삭제할까요?')) return;
        try {
            await investApi.deleteNotificationSetting(id);
            setSettings(list => list.filter(s => s.id !== id));
            showToast('알림이 삭제되었습니다.');
        } catch (err) { showToast(errorMessage(err, '삭제에 실패했습니다.')); }
    };

    const editingSetting = editingId && editingId !== 'new' ? settings.find(s => s.id === editingId) : null;

    return (
        <div className="modal-backdrop" onClick={onClose}>
            <div className="modal notif-modal" onClick={e => e.stopPropagation()}>
                <div className="modal-header">
                    <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                        {editingId && <button className="btn-icon" onClick={() => setEditingId(null)}>←</button>}
                        <span className="modal-title">
                            {editingId ? (editingSetting ? '알림 편집' : '새 알림') : '🔔 모닝 브리핑 알림'}
                        </span>
                    </div>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                        <OnboardingGuide steps={editingId ? NOTIF_EDITOR_TOUR_STEPS : NOTIF_LIST_TOUR_STEPS} />
                        <button className="btn-icon" onClick={onClose}>✕</button>
                    </div>
                </div>

                {loadingData ? (
                    <div style={{ textAlign: 'center', padding: '48px 0' }}><div className="spinner" /></div>
                ) : editingId ? (
                    <NotificationSettingEditor
                        key={editingId}
                        investApi={investApi}
                        positions={positions}
                        setting={editingSetting}
                        kakaoConnected={kakaoConnected}
                        onSaved={async () => { await loadSettings(); }}
                        onCreated={(newSetting) => {
                            setSettings(list => [...list, newSetting]);
                            setEditingId(newSetting.id);
                        }}
                        showToast={showToast}
                    />
                ) : (
                    <div className="notif-body">
                        {settings.length === 0 && (
                            <div className="notif-empty-watch">등록된 알림이 없습니다. 새 알림을 추가해보세요.</div>
                        )}
                        <div className="notif-list">
                            {settings.map(s => (
                                <div key={s.id} className="notif-card" onClick={() => setEditingId(s.id)}>
                                    <div className="notif-card-main">
                                        <div className="notif-card-title-row">
                                            <span className="notif-card-label">{s.label || '브리핑'}</span>
                                            <span className={`notif-card-status${s.active ? ' on' : ''}`}>{s.active ? '활성' : '비활성'}</span>
                                        </div>
                                        <div className="notif-card-meta">
                                            <span>{s.notifyTime}</span>
                                            {s.emailEnabled && <span className="notif-card-chip">Gmail</span>}
                                            {s.kakaoEnabled && <span className="notif-card-chip">카카오톡</span>}
                                            <span className="notif-card-chip">종목 {s.stocks?.length ?? 0}개</span>
                                        </div>
                                    </div>
                                    <button className="notif-card-del" onClick={(e) => { e.stopPropagation(); handleDeleteSetting(s.id); }}>✕</button>
                                </div>
                            ))}
                        </div>
                        <button className="notif-add-btn" data-tour="notif-add" onClick={() => setEditingId('new')}>+ 새 알림 추가</button>
                    </div>
                )}

                {toast && <div className="notif-toast">{toast}</div>}
            </div>
        </div>
    );
}

/* ── 알림 1건 편집 (기본 설정 · Gmail · 카카오톡 · 알림별 종목 선택) ── */
function NotificationSettingEditor({ investApi, positions, setting, kakaoConnected, onSaved, onCreated, showToast }) {
    const [saving, setSaving]   = useState(false);
    const [testing, setTesting] = useState(false);
    const [settingId, setSettingId] = useState(setting?.id ?? null);
    const [watchList, setWatchList] = useState(setting?.stocks ?? []);
    const [form, setForm] = useState(setting ? {
        label: setting.label || '', notifyTime: setting.notifyTime || '08:00', active: setting.active,
        emailEnabled: setting.emailEnabled, emailAddress: setting.emailAddress || '', kakaoEnabled: setting.kakaoEnabled,
    } : EMPTY_NOTIF_FORM);
    const [addQuery, setAddQuery]             = useState('');
    const [addSuggestions, setAddSuggestions] = useState([]);
    const [sugLoading, setSugLoading]         = useState(false);
    const addWrapRef = useRef(null);

    /* 외부 클릭 시 검색 드롭다운 닫기 */
    useEffect(() => {
        const h = (e) => { if (addWrapRef.current && !addWrapRef.current.contains(e.target)) setAddSuggestions([]); };
        document.addEventListener('mousedown', h);
        return () => document.removeEventListener('mousedown', h);
    }, []);

    const handleSave = async () => {
        setSaving(true);
        try {
            if (settingId) {
                await investApi.updateNotificationSetting(settingId, form);
                showToast('저장되었습니다.');
                await onSaved();
            } else {
                const created = await investApi.createNotificationSetting(form);
                setSettingId(created.id);
                showToast('알림이 생성되었습니다. 이제 종목을 선택해주세요.');
                onCreated(created);
            }
        } catch (err) { showToast(errorMessage(err, settingId ? '저장에 실패했습니다.' : '생성에 실패했습니다.')); }
        setSaving(false);
    };

    const handleTest = async () => {
        setTesting(true);
        try {
            /* 현재 화면 상태로 먼저 저장 */
            let currentId = settingId;
            try {
                if (currentId) {
                    await investApi.updateNotificationSetting(currentId, form);
                    await onSaved();
                } else {
                    const created = await investApi.createNotificationSetting(form);
                    currentId = created.id;
                    setSettingId(currentId);
                    onCreated(created);
                }
            } catch {
                showToast('저장 실패로 테스트를 중단했습니다.');
                return;
            }
            /* 테스트 발송 */
            const sent = await investApi.sendTestNotification(currentId);
            showToast(sent?.message ?? '테스트 발송 완료');
        } catch (err) { showToast(errorMessage(err, '발송 실패')); } finally { setTesting(false); }
    };

    const handleKakaoConnect = async () => {
        try {
            const { url } = await investApi.getKakaoAuthUrl();
            const popup = window.open(
                url,
                'kakao_oauth',
                'width=520,height=680,left=300,top=100,scrollbars=yes,resizable=yes'
            );
            if (!popup) { window.location.href = url; return; }
            const timer = setInterval(async () => {
                if (popup.closed) { clearInterval(timer); await onSaved(); }
            }, 500);
        } catch { showToast('카카오 연결 URL을 가져올 수 없습니다.'); }
    };

    const handleKakaoDisconnect = async () => {
        try {
            await investApi.disconnectKakao();
            showToast('카카오톡 연결이 해제되었습니다.');
            await onSaved();
        } catch (err) { showToast(errorMessage(err, '연결 해제에 실패했습니다.')); }
    };

    const handleToggleInclude = async (item) => {
        const next = !item.include;
        try {
            await investApi.upsertWatch(settingId, { stockCode: item.stockCode, stockName: item.stockName, country: item.country, include: next });
            setWatchList(wl => wl.map(w => w.id === item.id ? { ...w, include: next } : w));
            onSaved();
        } catch { /* ignore */ }
    };

    const handleDeleteWatch = async (id) => {
        try {
            await investApi.deleteWatch(settingId, id);
            setWatchList(wl => wl.filter(w => w.id !== id));
            onSaved();
        } catch (err) { showToast(errorMessage(err, '삭제에 실패했습니다.')); }
    };

    const addToWatch = async (stockCode, stockName, country) => {
        if (watchList.some(w => w.stockCode === stockCode)) { showToast('이미 추가된 종목입니다.'); return; }
        try {
            const added = await investApi.upsertWatch(settingId, { stockCode, stockName, country, include: true });
            setWatchList(wl => [...wl, added]);
            showToast(`${stockName} 추가되었습니다.`);
            onSaved();
        } catch (err) { showToast(errorMessage(err, '종목 추가에 실패했습니다.')); }
    };

    const handleQueryChange = async (q) => {
        setAddQuery(q);
        if (q.trim().length < 1) { setAddSuggestions([]); return; }
        setSugLoading(true);
        try {
            setAddSuggestions((await investApi.searchStocks(q, 5)) ?? []);
        } catch { /* ignore */ }
        setSugLoading(false);
    };

    const positionsNotInWatch = (positions ?? []).filter(p => !watchList.some(w => w.stockCode === p.stockCode));

    return (
        <div className="notif-body">
            {/* 기본 설정 */}
            <div className="notif-section" data-tour="notif-basic">
                <div className="notif-section-title">기본 설정</div>
                <div className="notif-row">
                    <span className="notif-label">알림 이름</span>
                    <input type="text" className="notif-input" placeholder="예: 국내 아침 브리핑"
                        value={form.label} onChange={e => setForm(f => ({ ...f, label: e.target.value }))} />
                </div>
                <div className="notif-row">
                    <span className="notif-label">알림 시간</span>
                    <input type="time" className="notif-time-input" value={form.notifyTime}
                        onChange={e => setForm(f => ({ ...f, notifyTime: e.target.value }))} />
                </div>
                <div className="notif-row">
                    <span className="notif-label">알림 활성화</span>
                    <button className={`notif-toggle${form.active ? ' on' : ''}`}
                        onClick={() => setForm(f => ({ ...f, active: !f.active }))}>
                        {form.active ? 'ON' : 'OFF'}
                    </button>
                </div>
            </div>

            {/* Gmail */}
            <div className="notif-section" data-tour="notif-gmail">
                <div className="notif-section-title">Gmail</div>
                <div className="notif-row">
                    <span className="notif-label">이메일 알림</span>
                    <button className={`notif-toggle${form.emailEnabled ? ' on' : ''}`}
                        onClick={() => setForm(f => ({ ...f, emailEnabled: !f.emailEnabled }))}>
                        {form.emailEnabled ? 'ON' : 'OFF'}
                    </button>
                </div>
                {form.emailEnabled && (
                    <div className="notif-row">
                        <span className="notif-label">이메일 주소</span>
                        <input type="email" className="notif-input" placeholder="example@gmail.com"
                            value={form.emailAddress}
                            onChange={e => setForm(f => ({ ...f, emailAddress: e.target.value }))} />
                    </div>
                )}
            </div>

            {/* 카카오톡 */}
            <div className="notif-section" data-tour="notif-kakao">
                <div className="notif-section-title">카카오톡</div>
                <div className="notif-row">
                    <span className="notif-label">카카오톡 알림</span>
                    <button className={`notif-toggle${form.kakaoEnabled ? ' on' : ''}`}
                        onClick={() => setForm(f => ({ ...f, kakaoEnabled: !f.kakaoEnabled }))}>
                        {form.kakaoEnabled ? 'ON' : 'OFF'}
                    </button>
                </div>
                {form.kakaoEnabled && (
                    <div className="notif-row">
                        <span className="notif-label">카카오 계정</span>
                        {kakaoConnected ? (
                            <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                                <span className="notif-kakao-badge">✓ 연결됨</span>
                                <button className="notif-kakao-disconnect" onClick={handleKakaoDisconnect}>연결 해제</button>
                            </div>
                        ) : (
                            <button className="notif-kakao-connect" onClick={handleKakaoConnect}>카카오톡 연결하기</button>
                        )}
                    </div>
                )}
            </div>

            {/* 알림별 종목 선택 */}
            <div className="notif-section" data-tour="notif-watchlist">
                <div className="notif-section-title">브리핑 종목 선택</div>

                {!settingId ? (
                    <div className="notif-empty-watch">먼저 저장한 뒤 종목을 선택할 수 있습니다.</div>
                ) : (
                    <>
                        {watchList.length === 0 && (
                            <div className="notif-empty-watch">종목을 추가하면 이 알림에 포함됩니다.</div>
                        )}

                        {watchList.length > 0 && (
                            <div className="notif-watchlist">
                                {watchList.map(item => (
                                    <div key={item.id} className="notif-watch-item">
                                        <input type="checkbox" className="notif-watch-check"
                                            checked={item.include} onChange={() => handleToggleInclude(item)} />
                                        <span className={`pos-mkt-badge ${item.country === 'US' ? 'us' : 'kr'}`}>
                                            {item.country}
                                        </span>
                                        <span className="notif-watch-code">{item.stockCode}</span>
                                        <span className="notif-watch-name">{item.stockName}</span>
                                        <button className="notif-watch-del" onClick={() => handleDeleteWatch(item.id)}>✕</button>
                                    </div>
                                ))}
                            </div>
                        )}

                        {positionsNotInWatch.length > 0 && (
                            <div className="notif-holdings-wrap">
                                <div className="notif-holdings-label">보유 종목에서 추가</div>
                                <div className="notif-holdings-chips">
                                    {positionsNotInWatch.map(p => (
                                        <button key={p.stockCode} className="notif-holding-chip"
                                            onClick={() => addToWatch(p.stockCode, p.stockName || p.stockCode, p.currency === 'USD' ? 'US' : 'KR')}>
                                            + {p.stockName || p.stockCode}
                                        </button>
                                    ))}
                                </div>
                            </div>
                        )}

                        <div className="notif-search-wrap" ref={addWrapRef}>
                            <input type="text" className="notif-input" placeholder="종목 검색 (삼성전자 · NVDA)..."
                                value={addQuery} onChange={e => handleQueryChange(e.target.value)} />
                            {sugLoading && <div className="stock-search-spinner notif-sug-spin" />}
                            {addSuggestions.length > 0 && (
                                <ul className="stock-dropdown">
                                    {addSuggestions.map(s => (
                                        <li key={s.stockCode} className="stock-dropdown-item"
                                            onClick={() => { addToWatch(s.stockCode, s.nameKr || s.nameEn, s.country); setAddQuery(''); setAddSuggestions([]); }}>
                                            <span className="stock-dropdown-flag">{s.country === 'KR' ? '🇰🇷' : '🇺🇸'}</span>
                                            <div className="stock-dropdown-names">
                                                <div className="stock-dropdown-primary">{s.nameKr || s.nameEn}</div>
                                            </div>
                                            <div className="stock-dropdown-code">{s.stockCode}</div>
                                        </li>
                                    ))}
                                </ul>
                            )}
                        </div>
                    </>
                )}
            </div>

            <div className="notif-footer">
                <button className="notif-test-btn" onClick={handleTest} disabled={testing || saving}>
                    {testing ? '저장 후 발송 중...' : '테스트 발송'}
                </button>
                <button className="btn-primary" onClick={handleSave} disabled={saving}>
                    {saving ? '저장 중...' : '저장'}
                </button>
            </div>
        </div>
    );
}

/* ── 메인 앱 ── */
export default function App() {
    /* 액세스 토큰은 메모리(state)에만 둔다. URL 파라미터 → SSO 자동 로그인(silent) 순으로 채우고,
       만료·로그아웃 처리는 4개 앱 공용 세션 훅이 맡는다 */
    const { accessToken, checking: ssoChecking, isLoggedIn, loginStalled, api, refresh: refreshSession, logout: handleLogout, expire: expireSession } = useAuthSession(GATEWAY_URL);
    /* 스트림이 다시 붙을 때 그때의 최신 토큰을 읽는다 */
    const accessTokenRef = useRef(accessToken);
    accessTokenRef.current = accessToken;
    const [showWithdrawal, setShowWithdrawal] = useState(false);
    const investApi = useMemo(() => createInvestApi(api), [api]);
    /* 화면 테마는 계정 설정(themeModeCd)이다. <html>의 data-theme도 이 훅이 붙인다 */
    const { mode: themeMode, resolved: resolvedTheme, setMode: setThemeMode } = useThemePreference({ accessToken, api });
    const [accentColor, handleChangeAccentColor] = useAccentColor(GATEWAY_URL, accessToken, 'investAccentColor');
    const [refreshInterval, setRefreshInterval] = useState(() => parseInt(localStorage.getItem('investInterval') || '5', 10));
    const [dashboard, setDashboard]       = useState(null);
    /* 첫 데이터를 받기 전에 스트림과 REST 조회가 모두 실패하면 true. 스피너 대신 오류와 다시 시도를 보인다 */
    const [dashboardFailed, setDashboardFailed] = useState(false);
    /* 스트림이 보낸 event:error {code, message}. 다음 event:dashboard가 오면 지운다 */
    const [streamError, setStreamError]         = useState(null);
    const [streamAttempt, setStreamAttempt]     = useState(0);
    const [keys, setKeys]                 = useState([]);
    const [loading, setLoading]           = useState(false);
    const [showModal, setShowModal]       = useState(false);
    const [showSettings, setShowSettings] = useState(false);
    const [showIconUploader, setShowIconUploader] = useState(false);
    const [logoIconUrl, setLogoIconUrl] = useState(null);
    const [activeTab, setActiveTab]       = useState('positions');
    const [lastUpdated, setLastUpdated]   = useState(null);
    /* 실시간 연결 표시: 연결됨 | 재연결 중 | 끊김. openDashboardStream의 onStatus만 바꾼다 */
    const [sseStatus, setSseStatus]       = useState(STREAM_STATUS.RECONNECTING);
    /* 화면 읽기 프로그램에 알릴 글. 상태가 바뀔 때만 바뀐다 */
    const [streamAnnouncement, setStreamAnnouncement] = useState('');
    const announcedStatusRef = useRef(STREAM_STATUS.RECONNECTING);
    const mainRef = useRef(null);
    const [chartKey, setChartKey]         = useState(0);
    const [stealthMode, setStealthMode]   = useState(() => localStorage.getItem('investStealth') === 'Y');
    const [stealthTab, setStealthTab]     = useState('assets');
    const [showStockSearch, setShowStockSearch] = useState(false);
    const [stockDetailCtx, setStockDetailCtx]   = useState(null); /* null | { stockCode, stockItem?, position? } */
    const [filterMarket, setFilterMarket]       = useState('ALL');
    const [filterAccount, setFilterAccount]     = useState('ALL');
    const [positionView, setPositionView]       = useState('table');
    const [showNotifModal, setShowNotifModal]   = useState(false);
    const [kakaoConnectMsg, setKakaoConnectMsg] = useState('');
    const [dividendData, setDividendData]       = useState(() => {
        try { return JSON.parse(localStorage.getItem('investDividend') || '{}'); } catch { return {}; }
    });
    /* SSE 차트 점멸 방지용 — 이전 포지션 구성 핑거프린트 저장 */
    const prevFingerprintRef = useRef('');

    /* 커스텀 아이콘이 반영되도록 manifest link를 사용자별 동적 엔드포인트로 교체.
       blob: URL은 Android WebAPK 백그라운드 갱신이 원래 manifest URL을 재조회하는 방식이라 반드시 실 네트워크 URL이어야 함 */
    useEffect(() => {
        if (!accessToken) return;
        const userId = decodeJwtPayload(accessToken)?.sub;
        if (!userId) return; /* 토큰 파싱 실패 시 정적 manifest.json 폴백 유지 */

        const manifestLink = document.querySelector('link[rel="manifest"]');
        if (manifestLink) {
            manifestLink.href = `${GATEWAY_URL}/api/v1/users/${userId}/icon/manifest?app=invest`;
        }

        /* apple-touch-icon(iOS)은 manifest를 안 보므로 업로드된 아이콘이 있으면 별도로 PNG URL 교체.
           같은 응답을 헤더 로고 표시에도 그대로 재사용한다 */
        investApi.getMyIcon('invest')
            .then(icon => {
                if (icon?.uploaded) {
                    const touchIcon = document.querySelector('link[rel="apple-touch-icon"]');
                    if (touchIcon) touchIcon.href = icon.iconUrl180;
                    setLogoIconUrl(icon.iconUrl192);
                }
            })
            .catch(() => {});
    }, [accessToken, investApi]);

    /* Alt+Z 단축키로 몰컴 모드 토글 */
    useEffect(() => {
        const handler = (e) => {
            if (e.altKey && e.key.toLowerCase() === 'z') {
                e.preventDefault();
                setStealthMode(m => {
                    const next = !m;
                    localStorage.setItem('investStealth', next ? 'Y' : 'N');
                    document.title = next ? '2026년도 예산집행 현황 분석.xlsx - Microsoft Excel' : 'myworld Invest';
                    return next;
                });
            }
        };
        window.addEventListener('keydown', handler);
        return () => window.removeEventListener('keydown', handler);
    }, []);

    /* 스텔스 모드 진입/탈출 시 탭 타이틀 변경 */
    useEffect(() => {
        document.title = stealthMode ? '2026년도 예산집행 현황 분석.xlsx - Microsoft Excel' : 'myworld Invest';
    }, [stealthMode]);

    /* URL 토큰 정리 + 카카오 OAuth 콜백 처리 */
    useEffect(() => {
        const params = new URLSearchParams(window.location.search);
        const kakao  = params.get('kakao');
        /* 팝업으로 열린 경우 → 부모에 결과 전달 후 닫기 */
        if (window.opener && kakao) {
            try { window.opener.postMessage({ kakaoResult: kakao }, window.location.origin); } catch {}
            window.history.replaceState({}, '', window.location.pathname);
            window.close();
            return;
        }
        if (kakao === 'connected') {
            setKakaoConnectMsg('카카오톡이 연결되었습니다.');
            setShowNotifModal(true);
            setTimeout(() => setKakaoConnectMsg(''), 4000);
        } else if (kakao === 'no_consent') {
            setKakaoConnectMsg('카카오톡 메시지 수신에 동의해야 알림을 받을 수 있습니다. 다시 연결 후 동의를 선택해주세요.');
            setShowNotifModal(true);
            setTimeout(() => setKakaoConnectMsg(''), 7000);
        } else if (kakao === 'error') {
            setKakaoConnectMsg('카카오톡 연결에 실패했습니다.');
            setTimeout(() => setKakaoConnectMsg(''), 4000);
        }
        /* accessToken 파라미터는 공용 세션 훅이 이미 지웠다 — 남은 kakao 파라미터만 정리 */
        if (kakao) {
            window.history.replaceState({}, '', window.location.pathname);
        }
    }, []);

    /* ── API 키 목록 로드 ── */
    const fetchKeys = useCallback(async () => {
        if (!accessToken) return;
        try {
            setKeys((await investApi.listBrokerKeys()) ?? []);
        } catch { /* ignore */ }
    }, [accessToken, investApi]);

    /* ── 수동 새로고침 (버튼 전용) ── */
    const fetchDashboard = useCallback(async () => {
        if (!accessToken) return;
        setLoading(true);
        try {
            setDashboard(await investApi.getDashboard());
            setStreamError(null);
            setLastUpdated(new Date());
            setChartKey(k => k + 1);
        } catch { /* ignore */ } finally { setLoading(false); }
    }, [accessToken, investApi]);

    /* ── SSE 실시간 스트림 연결 ──
       fetch로 읽고 토큰은 Authorization 헤더로만 보낸다(주소에 싣지 않는다).
       refreshInterval 이 변경되면 기존 연결을 닫고 새 interval로 재연결한다.
       끊기면 openDashboardStream이 간격을 늘려 가며 다시 붙고, 그때의 최신 토큰을 쓴다.
       토큰이 갱신돼도 붙어 있는 연결은 그대로 둔다.
       열린 연결이 갱신 주기의 몇 배 동안 조용하면 스스로 끊고 다시 붙는다(streamIdleTimeoutMs).
    ── */
    useEffect(() => {
        if (!isLoggedIn) return;

        setLoading(true);
        setDashboardFailed(false);
        setStreamError(null);
        let received = false;
        let fallingBack = false;
        const controller = new AbortController();

        const handleDashboard = (raw) => {
            try {
                const data = JSON.parse(raw);

                /* 포지션 구성(종목코드+비중)이 변했을 때만 차트 재애니메이션 */
                const fp = (data.positions ?? [])
                    .map(p => `${p.stockCode}:${parseFloat(p.weight ?? 0).toFixed(2)}`)
                    .sort().join('|');
                const chartChanged = fp !== prevFingerprintRef.current;
                prevFingerprintRef.current = fp;

                received = true;
                setDashboard(data);
                setLastUpdated(new Date());
                if (chartChanged) setChartKey(k => k + 1);
                setDashboardFailed(false);
                setStreamError(null);
                setLoading(false);
            } catch { /* JSON 파싱 오류 무시 */ }
        };

        /* 서버가 보낸 event:error는 스트림이 살아 있으니 스피너를 멈추고 서버 문구를 보이며,
           다음 회차의 event:dashboard를 기다린다 */
        const handleServerError = (raw) => {
            const serverError = parseStreamError({ data: raw });
            if (!serverError) return;
            setStreamError(serverError);
            setLoading(false);
        };

        /* 연결이 끊겼거나 붙지 못했다. 다시 붙기는 openDashboardStream이 한다. 하지만 첫 데이터를 받기 전에
           실패했으면 스피너가 끝없이 돌았다. 한 번 REST로 받아 보고, 그것도 실패하면 오류를 보인다 */
        const handleConnectionLost = () => {
            if (controller.signal.aborted) return;
            if (received || fallingBack) return;
            fallingBack = true;
            investApi.getDashboard()
                .then((data) => {
                    if (controller.signal.aborted) return;
                    received = true;
                    setDashboard(data);
                    setLastUpdated(new Date());
                    setChartKey(k => k + 1);
                })
                .catch(() => { if (!controller.signal.aborted) setDashboardFailed(true); })
                .finally(() => { if (!controller.signal.aborted) setLoading(false); });
        };

        openDashboardStream({
            url: `${GATEWAY_URL}${DASHBOARD_STREAM_PATH}?interval=${refreshInterval}`,
            signal: controller.signal,
            getAccessToken: () => accessTokenRef.current,
            refreshAccessToken: refreshSession,
            onStatus: setSseStatus,
            idleTimeoutMs: streamIdleTimeoutMs(refreshInterval),
            onEvent: ({ event, data }) => {
                if (event === 'dashboard') handleDashboard(data);
                else if (event === 'error') handleServerError(data);
            },
            onDisconnect: handleConnectionLost,
            /* 세션을 갱신한 뒤에도 401이거나 요청이 틀렸다. 더 붙지 않는다(표시는 끊김) */
            onStopped: handleConnectionLost,
        });

        /* 키 목록은 SSE와 별도로 한 번만 로드 */
        fetchKeys();

        /* 끊으면 openDashboardStream이 그 자리에서 표시를 끊김으로 바꾼다 */
        return () => controller.abort();
    }, [isLoggedIn, refreshInterval, streamAttempt]);

    useEffect(() => {
        const previous = announcedStatusRef.current;
        announcedStatusRef.current = sseStatus;
        if (!isLoggedIn) { setStreamAnnouncement(''); return; }
        setStreamAnnouncement(message => nextStreamAnnouncement(message, previous, sseStatus));
    }, [sseStatus, isLoggedIn]);

    /* 누르면 끊김 안내와 버튼이 사라지므로 포커스를 본문으로 옮겨 자리를 잃지 않게 한다 */
    const reconnectStream = () => {
        mainRef.current?.focus({ preventScroll: true });
        setStreamAttempt(n => n + 1);
    };

    const handleDeleteKey = async (id) => {
        try {
            await investApi.deleteBrokerKey(id);
        } catch (err) { alert(errorMessage(err, '삭제에 실패했습니다.')); }
        fetchKeys();
    };

    const handleIntervalChange = (val) => {
        setRefreshInterval(val);
        localStorage.setItem('investInterval', String(val));
    };

    const filteredPositions = useMemo(() => {
        let result = dashboard?.positions ?? [];
        if (filterMarket === 'KR') result = result.filter(p => p.currency !== 'USD');
        if (filterMarket === 'US') result = result.filter(p => p.currency === 'USD');
        if (filterAccount !== 'ALL') result = result.filter(p => p.keyId === filterAccount);
        return result;
    }, [dashboard, filterMarket, filterAccount]);

    const filteredKpi = useMemo(() => {
        const isFiltered = filterMarket !== 'ALL' || filterAccount !== 'ALL';
        if (!isFiltered || filteredPositions.length === 0) return null;
        const evalKrw   = filteredPositions.reduce((s, p) => s + parseFloat(p.evaluationAmountKrw ?? 0), 0);
        const profitKrw = filteredPositions.reduce((s, p) => {
            if (p.currency === 'USD') return s + parseFloat(p.profitAmount ?? 0) * parseFloat(dashboard?.usdKrwRate ?? 1300);
            return s + parseFloat(p.profitAmount ?? 0);
        }, 0);
        const purchaseKrw = evalKrw - profitKrw;
        const profitRate  = purchaseKrw > 0 ? (profitKrw / purchaseKrw) * 100 : 0;
        return { evalKrw, profitKrw, purchaseKrw, profitRate, count: filteredPositions.length };
    }, [filteredPositions, filterMarket, filterAccount, dashboard]);

    /* SSO 확인 중에는 "로그인 확인 중"만, 비로그인이면 auth 로그인 페이지로 보낸다.
       로그인에서 막 돌아왔는데도 토큰을 받지 못했으면 다시 보내지 않고 안내를 보인다(LoginRequired) */
    if (ssoChecking || !isLoggedIn) {
        const goLogin = () => redirectToLogin(AUTH_UI_URL, window.location.origin + window.location.pathname);
        return <LoginRequired checking={ssoChecking} stalled={loginStalled} onLogin={goLogin} />;
    }

    /* ── 대시보드 ── */
    const d          = dashboard;
    const hasKeys    = d?.hasKeys;
    const hasTossKey = keys?.some(k => k.brokerCode === 'TOSS');
    const errorNotice = errorNoticeLayout(streamError, failedBrokersOf(d), Boolean(d && hasKeys));

    const toggleStealth = () => setStealthMode(m => {
        const next = !m;
        localStorage.setItem('investStealth', next ? 'Y' : 'N');
        return next;
    });

    /* 몰컴 모드: 엑셀 위장 뷰 렌더링 */
    if (isLoggedIn && stealthMode) {
        return (
            <StealthView
                dashboard={d}
                stealthTab={stealthTab}
                onTabChange={setStealthTab}
                onExit={toggleStealth}
            />
        );
    }

    const primaryColor = resolveAccentColor(accentColor, resolvedTheme === 'dark');

    return (
        <div
            data-theme={resolvedTheme}
            className="app-layout"
            style={{ '--color-primary': primaryColor, '--color-primary-hover': darkenHex(primaryColor) }}
        >
            <AppHeader
                logo="I" logoIconUrl={logoIconUrl} serviceName="Invest" activeService="invest"
                moreActions={[
                    { key: 'refresh', label: '새로고침', onClick: fetchDashboard, disabled: loading },
                    { key: 'broker-keys', label: 'API 키 관리', onClick: () => setShowModal(true), dataTour: 'broker-keys' },
                    { key: 'notif', label: '알림 설정', onClick: () => setShowNotifModal(true), dataTour: 'notif-btn' },
                    { key: 'settings', label: '설정', onClick: () => setShowSettings(true) },
                    { key: 'icon', label: '아이콘 설정', onClick: () => setShowIconUploader(true) },
                    { key: 'stealth', label: '워크 모드', onClick: toggleStealth },
                    { key: 'logout', label: '로그아웃', onClick: handleLogout },
                    { key: 'withdraw', label: '회원 탈퇴', onClick: () => setShowWithdrawal(true) },
                ]}
                moreChildren={(
                    <>
                        <ThemeModeControl mode={themeMode} onChange={setThemeMode} />
                        <ThemeColorPicker accentColor={accentColor} onChange={handleChangeAccentColor} />
                    </>
                )}
            >
                {sseStatus === STREAM_STATUS.CONNECTED && (
                    <span className="sse-live"><span className="sse-dot" />LIVE</span>
                )}
                {sseStatus === STREAM_STATUS.RECONNECTING && (
                    <span className="sse-error">재연결 중...</span>
                )}
                {sseStatus === STREAM_STATUS.DISCONNECTED && (
                    <span className="sse-off">끊김</span>
                )}
                {lastUpdated && (
                    <span className="last-updated">{lastUpdated.toLocaleTimeString('ko-KR', { hour: '2-digit', minute: '2-digit', second: '2-digit' })}</span>
                )}
                <button className="btn-primary" data-tour="stock-search" onClick={() => setShowStockSearch(true)}>종목검색</button>
                <OnboardingGuide steps={INVEST_TOUR_STEPS} />
            </AppHeader>
            {showWithdrawal && (
              <WithdrawalDialog api={api} onClose={() => setShowWithdrawal(false)}
                                onWithdrawn={() => { setShowWithdrawal(false); expireSession(); }} />
            )}

            <main className="dash-main" ref={mainRef} tabIndex={-1}>
                <p className="stream-status-live" role="status">{streamAnnouncement}</p>
                {sseStatus === STREAM_STATUS.DISCONNECTED && (
                    <div className="stream-off-notice">
                        <p>실시간 연결이 끊겼어요. 지금 보이는 값은 마지막으로 받은 값이에요.</p>
                        <button type="button" className="btn-secondary stream-off-action" onClick={reconnectStream}>다시 연결</button>
                    </div>
                )}

                {/* 종목 상세 풀페이지 */}
                {stockDetailCtx && (
                    <StockDetailPage
                        stockCode={stockDetailCtx.stockCode}
                        stockItem={stockDetailCtx.stockItem}
                        position={stockDetailCtx.position}
                        investApi={investApi}
                        hasTossKey={hasTossKey}
                        onRegisterKey={() => setShowModal(true)}
                        onBack={() => setStockDetailCtx(null)}
                    />
                )}

                {!stockDetailCtx && loading && !d && (
                    <div className="loading-overlay">
                        <div className="spinner" /><p>실시간 데이터를 불러오는 중...</p>
                    </div>
                )}

                {!stockDetailCtx && errorNotice.showBanner && (d || !dashboardFailed) && (
                    <div className={d ? 'stream-error-banner' : 'loading-overlay stream-error-overlay'} role="alert">
                        <p><ErrorNoticeIcon />{streamError.message}</p>
                    </div>
                )}

                {!stockDetailCtx && !loading && !d && dashboardFailed && (
                    <div className="loading-overlay dashboard-failed-overlay" role="alert">
                        <p><ErrorNoticeIcon />자산 정보를 불러오지 못했습니다. 잠시 후 다시 시도해 주세요.</p>
                        <button className="btn-primary" onClick={() => setStreamAttempt(n => n + 1)}>다시 시도</button>
                    </div>
                )}

                {!stockDetailCtx && !loading && d && !hasKeys && (
                    <EmptyState onAddKey={() => setShowModal(true)} />
                )}

                {!stockDetailCtx && d && hasKeys && (
                    <>
                        <FailedBrokersNotice failedBrokers={failedBrokersOf(d)} title={errorNotice.noticeTitle} onManageKeys={() => setShowModal(true)} />
                        {!hasTossKey && (
                            <div className="toss-key-banner">
                                <span>📈 <strong>토스증권 API 키</strong>를 등록하면 실시간 시세·차트를 토스 데이터로 볼 수 있어요.</span>
                                <div className="toss-key-banner-actions">
                                    <a href={TOSS_DEV_URL} target="_blank" rel="noopener noreferrer">발급 방법 ↗</a>
                                    <button className="btn-primary btn-sm" onClick={() => setShowModal(true)}>토스 키 등록</button>
                                </div>
                            </div>
                        )}
                        {/* KPI — 전체 합계 */}
                        <section className="kpi-row kpi-row-3" data-tour="kpi-row">
                            <KpiCard
                                label="총 자산"
                                amount={d.totalEvaluation}
                                suffix="원"
                                sub={`${d.positions?.length ?? 0}개 종목 보유`}
                            />
                            <KpiCard
                                label="총 평가손익"
                                amount={d.totalProfit}
                                suffix="원"
                                sign
                                sub={fmtPct(d.totalProfitRate)}
                                subColor={colorPnl(d.totalProfit)}
                            />
                            <KpiCard
                                label="수익률"
                                amount={d.totalProfitRate}
                                suffix="%"
                                decimals={2}
                                sign
                                subColor={colorPnl(d.totalProfitRate)}
                                sub={`매입금액 ${fmt(d.totalPurchase)}원`}
                            />
                        </section>

                        {/* KPI — 국내 / 해외 분리 */}
                        {(parseFloat(d.domesticEvaluationKrw) > 0 || parseFloat(d.foreignEvaluationKrw) > 0) && (
                            <section className="kpi-row">
                                <KpiCard
                                    label="국내 주식"
                                    amount={d.domesticEvaluationKrw}
                                    suffix="원"
                                    sub={`손익 ${d.domesticProfitKrw >= 0 ? '+' : ''}${fmt(d.domesticProfitKrw)}원 (${fmtPct(d.domesticProfitRate)})`}
                                    subColor={colorPnl(d.domesticProfitKrw)}
                                />
                                <KpiCard
                                    label="해외 주식 (달러)"
                                    amount={d.foreignEvaluationUsd}
                                    prefix="$"
                                    suffix=""
                                    decimals={2}
                                    sub={`≈ ${fmt(d.foreignEvaluationKrw)}원`}
                                />
                                <KpiCard
                                    label="해외 주식 손익"
                                    amount={d.foreignProfitKrw}
                                    suffix="원"
                                    sign
                                    sub={fmtPct(d.foreignProfitRate)}
                                    subColor={colorPnl(d.foreignProfitKrw)}
                                />
                                <KpiCard
                                    label="적용 환율"
                                    amount={d.usdKrwRate}
                                    suffix="원"
                                    sub="1달러 기준 · 토스 결제환율"
                                />
                            </section>
                        )}

                        {/* 차트 */}
                        <section className="chart-row">
                            <div className="card">
                                <div className="card-title">포트폴리오 구성</div>
                                {d.positions?.length > 0
                                    ? <PiePanel positions={d.positions} chartKey={chartKey} />
                                    : <div className="empty-table">보유 종목이 없습니다.</div>}
                            </div>
                            <div className="card">
                                <div className="card-title">증권사별 자산</div>
                                {d.brokerAssets?.length > 0
                                    ? <BrokerPanel brokerAssets={d.brokerAssets} />
                                    : <div className="empty-table">연결된 증권사가 없습니다.</div>}
                            </div>
                        </section>

                        {/* 필터 바 */}
                        <div data-tour="filter-bar">
                            <FilterBar
                                filterMarket={filterMarket}
                                filterAccount={filterAccount}
                                onMarketChange={setFilterMarket}
                                onAccountChange={setFilterAccount}
                                keys={keys}
                                filteredKpi={filteredKpi}
                            />
                        </div>

                        {/* 탭 테이블 */}
                        <section className="card">
                            <div className="tab-bar">
                                <button className={`tab ${activeTab === 'positions' ? 'active' : ''}`} onClick={() => setActiveTab('positions')}>
                                    보유 종목 <span className="badge">{filteredPositions.length}</span>
                                </button>
                                <button className={`tab ${activeTab === 'transactions' ? 'active' : ''}`} onClick={() => setActiveTab('transactions')}>
                                    거래내역 <span className="badge">{d.transactions?.length ?? 0}</span>
                                </button>
                                <button className={`tab ${activeTab === 'dividend' ? 'active' : ''}`} onClick={() => setActiveTab('dividend')}>
                                    배당 계획
                                </button>
                                {activeTab === 'positions' && (
                                    <div className="view-toggle">
                                        <button
                                            className={`view-toggle-btn${positionView === 'table' ? ' active' : ''}`}
                                            onClick={() => setPositionView('table')}
                                            title="테이블 뷰"
                                        >☰</button>
                                        <button
                                            className={`view-toggle-btn${positionView === 'card' ? ' active' : ''}`}
                                            onClick={() => setPositionView('card')}
                                            title="카드 뷰"
                                        >▦</button>
                                    </div>
                                )}
                            </div>
                            {activeTab === 'positions' && positionView === 'table' && (
                                <PositionsTable
                                    positions={filteredPositions}
                                    onRowClick={(p) => setStockDetailCtx({ stockCode: p.stockCode, position: p })}
                                />
                            )}
                            {activeTab === 'positions' && positionView === 'card' && (
                                <PositionCards
                                    positions={filteredPositions}
                                    onCardClick={(p) => setStockDetailCtx({ stockCode: p.stockCode, position: p })}
                                />
                            )}
                            {activeTab === 'transactions' && <TransactionList transactions={d.transactions ?? []} />}
                            {activeTab === 'dividend' && (
                                <DividendCalculator
                                    positions={filteredPositions}
                                    dividendData={dividendData}
                                    onDividendChange={setDividendData}
                                    usdKrwRate={d?.usdKrwRate}
                                />
                            )}
                        </section>
                    </>
                )}
            </main>

            {showModal && (
                <BrokerKeyModal
                    keys={keys}
                    investApi={investApi}
                    onClose={() => setShowModal(false)}
                    onSave={() => { setShowModal(false); fetchKeys(); }}
                    onDelete={async (id) => { await handleDeleteKey(id); }}
                    onNicknameUpdate={fetchKeys}
                />
            )}

            {showSettings && (
                <SettingsModal
                    interval={refreshInterval}
                    themeMode={themeMode}
                    onIntervalChange={handleIntervalChange}
                    onThemeModeChange={setThemeMode}
                    onClose={() => setShowSettings(false)}
                />
            )}

            {showIconUploader && (
                <IconUploader
                    gatewayUrl={GATEWAY_URL}
                    accessToken={accessToken}
                    appKey="invest"
                    onClose={() => setShowIconUploader(false)}
                    onUploaded={(data) => setLogoIconUrl(data?.uploaded ? data.iconUrl192 : null)}
                />
            )}

            {showStockSearch && (
                <StockSearchModal
                    investApi={investApi}
                    onClose={() => setShowStockSearch(false)}
                    onNavigate={(item) => {
                        setStockDetailCtx({ stockCode: item.stockCode, stockItem: item });
                        setShowStockSearch(false);
                    }}
                />
            )}

            {showNotifModal && (
                <NotificationSettingModal
                    investApi={investApi}
                    positions={dashboard?.positions}
                    onClose={() => setShowNotifModal(false)}
                />
            )}

            {kakaoConnectMsg && (
                <div className="kakao-connect-toast">{kakaoConnectMsg}</div>
            )}
        </div>
    );
}
