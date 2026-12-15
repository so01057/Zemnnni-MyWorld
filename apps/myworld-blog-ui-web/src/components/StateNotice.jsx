/**
 * @파일명 : StateNotice
 * @설명 : 글이 없거나 불러오지 못했을 때의 안내 상자. 빨간 오류 글자 대신 중립 색 제목, 설명, 버튼으로 다음 할 일을 보인다.
 */
export function StateNotice({ id, title, body, children, alert = false }) {
  /* id 를 주면 포커스를 받을 수 있게 tabIndex=-1 을 단다. 탭 순서에는 끼지 않는다 */
  return (
    <section id={id} tabIndex={id ? -1 : undefined} className="state-notice" role={alert ? 'alert' : 'status'}>
      {title && <h1 className="state-notice-title">{title}</h1>}
      <p className="state-notice-body">{body}</p>
      {children && <div className="state-notice-actions">{children}</div>}
    </section>
  );
}
