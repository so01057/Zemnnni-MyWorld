/**
 * @파일명 : AdminOnly
 * @설명 : 관리자 화면을 관리자가 아닌 사람이 열었을 때의 안내. 관리자 API는 부르지 않는다.
 */
import { Link } from '../router.jsx';

export function AdminOnly({ title }) {
  return (
    <section className="card">
      <h1 className="page-title">{title}</h1>
      <p>관리자만 볼 수 있어요.</p>
      <Link to="/" className="btn btn-secondary">리뷰 목록으로</Link>
    </section>
  );
}
