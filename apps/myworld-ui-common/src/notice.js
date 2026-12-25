/**
 * @작성자 : zemnnni
 * @파일명 : notice
 * @작성일 : 2026-12-25
 * @설명 : 화면 아래에 잠깐 뜨는 공통 안내. 헤더가 없는 화면에서도 보이도록 React 트리 밖(body 끝)에 직접 그린다.
 *        실패 안내용이라 앰버 ! 아이콘을 붙인다(docs/reference/services/web-ui.md). 한 번에 하나만 보인다: 새 안내가 오면 앞의 것을 바꾼다. role="alert"라 스크린 리더가 바로 읽는다.
 *        8초 뒤 스스로 사라지고 닫기 버튼으로 먼저 닫을 수 있다. 그리기와 동작은 noticeElement.js에 있고 여기서는 CSS를 함께 불러온다.
 */
import './themeTokens.css';
import './notice.css';

export { NOTICE_DURATION_MS, showNotice } from './noticeElement.js';
