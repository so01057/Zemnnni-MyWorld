/**
 * @작성자 : zemnnni
 * @파일명 : toast
 * @작성일 : 2026-12-25
 * @설명 : 화면 위에 잠깐 뜨는 공통 안내. 칸 옆에 놓는 안내 줄(notify·auth-ui의 Notice)과 다른 것이다. 헤더가 없는 화면에서도 보이도록 React 트리 밖에 직접 그린다.
 *        실패 안내용이라 앰버 ! 아이콘을 붙인다(docs/reference/services/web-ui.md). 한 번에 하나만 보인다: 새 안내가 오면 앞의 것을 바꾼다. role="alert"라 스크린 리더가 바로 읽는다.
 *        8초 뒤 스스로 사라지고(persist면 닫을 때까지 남는다) 닫기 버튼으로 먼저 닫을 수 있다. 그리기와 동작은 toastElement.js에 있고 여기서는 CSS를 함께 불러온다.
 */
import './themeTokens.css';
import './toast.css';

export { TOAST_DURATION_MS, dismissToast, showToast } from './toastElement.js';
