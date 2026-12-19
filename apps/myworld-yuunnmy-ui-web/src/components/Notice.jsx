/**
 * @파일명 : Notice
 * @설명 : 안내 문구. tone="warning"은 오류·실패(앰버 글자 + aria-hidden ! 아이콘, role="alert"),
 *        tone="info"는 상태 안내(role="status"). quiet면 info에 role을 달지 않는다(같은 글을 숨은 알림 칸이 따로 읽을 때).
 */
export function Notice({ tone = 'warning', children, action, id, quiet = false }) {
  if (!children) return null;
  const warning = tone === 'warning';
  return (
    <div className={`notice notice-${tone}`} role={warning ? 'alert' : quiet ? undefined : 'status'} id={id}>
      {warning && <span className="notice-icon" aria-hidden="true">!</span>}
      <div className="notice-text">{children}</div>
      {action}
    </div>
  );
}
