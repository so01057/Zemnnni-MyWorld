/**
 * @작성자 : zemnnni
 * @파일명 : MarketBadge
 * @작성일 : 2026-12-28
 * @설명 : 종목이 국내인지 해외인지 알리는 작은 배지. 색이 아니라 글자로 구분된다.
 */
export default function MarketBadge({ currency }) {
  const foreign = currency === 'USD';
  return <span className={`pos-mkt-badge ${foreign ? 'us' : 'kr'}`}>{foreign ? '해외' : '국내'}</span>;
}
