/**
 * @작성자 : zemnnni
 * @파일명 : HBar
 * @작성일 : 2026-12-28
 * @설명 : 비중을 보이는 얇은 가로 막대. 곁에 늘 % 글자가 있어 화면 읽기 프로그램에는 숨긴다.
 */
export default function HBar({ pct, color = 'var(--color-primary)' }) {
  const width = Math.max(0, Math.min(100, Number(pct) || 0));
  return (
    <div className="hbar-wrap" aria-hidden="true">
      <div className="hbar-fill" style={{ width: `${width}%`, background: color }} />
    </div>
  );
}
