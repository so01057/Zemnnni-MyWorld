/**
 * @파일명 : Notice
 * @설명 : 안내 문구. tone="warning"은 오류·실패(앰버 글자 + aria-hidden ! 아이콘, role="alert"),
 *        tone="info"는 상태 안내(role="status").
 */
export function Notice({ tone = 'warning', children, action, id }) {
  if (!children) return null;
  const warning = tone === 'warning';
  return (
    <div className={`notice notice-${tone}`} role={warning ? 'alert' : 'status'} id={id}>
      {warning && <span className="notice-icon" aria-hidden="true">!</span>}
      <div className="notice-text">{children}</div>
      {action}
    </div>
  );
}
