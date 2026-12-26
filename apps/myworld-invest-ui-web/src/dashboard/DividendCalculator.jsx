/**
 * @작성자 : zemnnni
 * @파일명 : DividendCalculator
 * @작성일 : 2026-12-27
 * @설명 : 배당 계산기 탭. 주당 배당금과 지급 주기를 받아 예상 연간 배당을 보인다. 계산은 dividend.js가 한다.
 */
import { writeStored } from '../safeStorage.js';
import { FREQ_OPTIONS, annualDividend, dividendKey, dividendTotals } from './dividend.js';
import { MANUAL_FX_NOTICE, krwText, moneyText, numberText } from './positionDisplay.js';

export default function DividendCalculator({ positions, dividendData, onDividendChange, usdKrwRate }) {
    const rows = positions.filter(p => parseFloat(p.quantity) > 0);

    const totals = dividendTotals(rows, dividendData, usdKrwRate);

    const handleChange = (key, field, value) => {
        const next = { ...dividendData, [key]: { ...(dividendData[key] ?? { dps: '', frequency: 'QUARTERLY' }), [field]: value } };
        onDividendChange(next);
        writeStored('investDividend', JSON.stringify(next));
    };

    if (rows.length === 0) return <div className="empty-table">보유 종목이 없습니다.</div>;

    return (
        <div className="dividend-wrap">
            {totals.count > 0 && (
                <div className="dividend-summary">
                    <div className="dividend-summary-item">
                        <div className="dividend-summary-label">예상 연간 배당</div>
                        <div className="dividend-summary-value">{krwText(totals.annual)}</div>
                    </div>
                    <div className="dividend-summary-divider" />
                    <div className="dividend-summary-item">
                        <div className="dividend-summary-label">월평균 환산</div>
                        <div className="dividend-summary-value">{totals.monthly === null ? krwText(null) : `${krwText(totals.monthly)} / 월`}</div>
                    </div>
                    <div className="dividend-summary-divider" />
                    <div className="dividend-summary-item">
                        <div className="dividend-summary-label">배당 설정 종목</div>
                        <div className="dividend-summary-value">{totals.count}개</div>
                    </div>
                </div>
            )}
            {totals.fxMissing && <div className="dividend-notice dividend-fx-notice" role="status">{MANUAL_FX_NOTICE}</div>}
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
                            const key    = dividendKey(p);
                            const d      = dividendData[key] ?? { dps: '', frequency: 'QUARTERLY' };
                            const isUs   = p.currency === 'USD';
                            const { native, krw } = annualDividend(p, d, usdKrwRate);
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
                                    <td>{numberText(p.quantity)}주</td>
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
                                    <td style={{ fontFamily: 'monospace', color: native > 0 ? 'var(--color-text-1)' : 'var(--color-text-3)' }}>
                                        {native > 0 ? (
                                            <div>
                                                <div>{moneyText(native, p.currency)}</div>
                                                {isUs && <div style={{ fontSize: '0.72rem', color: 'var(--color-text-3)' }}>≈ {krwText(krw)}</div>}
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
