/**
 * @작성자 : zemnnni
 * @파일명 : AlbumWarning
 * @작성일 : 2026-12-26
 * @설명 : 앨범의 실패·경고 안내. 그날 사진 창과 같은 앰버 글자와 ! 아이콘이고, 뜨는 즉시 읽어 준다(role="alert").
 *        성공과 진행 안내에는 쓰지 않는다.
 *
 * Props:
 *   className, id, children
 */
export default function AlbumWarning({ className = '', id, children }) {
  return (
    <p id={id} className={`day-photo-error ${className}`} role="alert">
      <span className="day-photo-error-icon" aria-hidden="true">!</span><span>{children}</span>
    </p>
  );
}
