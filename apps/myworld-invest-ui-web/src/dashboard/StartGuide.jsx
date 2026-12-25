/**
 * @작성자 : zemnnni
 * @파일명 : StartGuide
 * @작성일 : 2026-12-25
 * @설명 : 토스 키도 직접 입력도 없는 사람에게 보이는 안내. 토스 키 등록과 직접 입력 두 길을 함께 둔다.
 */
import { HOLDINGS_EMPTY_NOTE, INVEST_BASIS_NOTE } from '../holdings/manualHolding.js';

const TOSS_DEV_URL = 'https://developers.tossinvest.com';

export default function StartGuide({ onAddKey, onAddManual }) {
  return (
    <div className="empty-state">
      <div className="empty-icon" aria-hidden="true">📊</div>
      <h2><strong>토스증권 API 키</strong>를 등록하거나 종목을 직접 적어 주세요</h2>
      <p className="start-guide-basis">{INVEST_BASIS_NOTE}</p>
      <div className="start-guide-paths">
        <section className="start-guide-path" aria-label="토스증권 API 키 등록">
          <p>토스증권 Open API 키를 연결하면 보유 종목·수익률·거래내역과 실시간 시세·차트를 토스 데이터로 불러옵니다.</p>
          <button type="button" className="btn-primary btn-large start-guide-btn" onClick={onAddKey}>토스 API 키 등록하기</button>
          <a className="empty-help-link" href={TOSS_DEV_URL} target="_blank" rel="noopener noreferrer">
            토스 API 키 발급 방법 보기 ↗
          </a>
        </section>
        <section className="start-guide-path" aria-label="보유 종목 직접 입력">
          <p>{HOLDINGS_EMPTY_NOTE}</p>
          <button type="button" className="btn-secondary btn-large start-guide-btn" onClick={onAddManual}>보유 종목 직접 입력하기</button>
        </section>
      </div>
    </div>
  );
}
