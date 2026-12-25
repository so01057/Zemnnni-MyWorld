/**
 * @작성자 : zemnnni
 * @파일명 : notice
 * @작성일 : 2026-12-25
 * @설명 : 화면 아래에 잠깐 뜨는 공통 안내. 헤더가 없는 화면에서도 보이도록 React 트리 밖(body 끝)에 직접 그린다.
 *        실패 안내용이라 앰버 ! 아이콘을 붙인다(docs/reference/services/web-ui.md). 한 번에 하나만 보인다: 새 안내가 오면 앞의 것을 바꾼다. role="alert"라 스크린 리더가 바로 읽는다.
 *        8초 뒤 스스로 사라지고 닫기 버튼으로 먼저 닫을 수 있다.
 */
import './themeTokens.css';
import './notice.css';

export const NOTICE_DURATION_MS = 8000;

let current = null;

function closeNotice() {
  if (!current) return;
  clearTimeout(current.timer);
  current.element.remove();
  current = null;
}

export function showNotice(message) {
  if (typeof document === 'undefined') return;
  closeNotice();
  const element = document.createElement('div');
  element.className = 'mw-notice';
  element.setAttribute('role', 'alert');
  const icon = document.createElement('span');
  icon.className = 'mw-notice-icon';
  icon.setAttribute('aria-hidden', 'true');
  icon.textContent = '!';
  const text = document.createElement('p');
  text.className = 'mw-notice-text';
  text.textContent = message;
  const close = document.createElement('button');
  close.type = 'button';
  close.className = 'mw-notice-close';
  close.textContent = '닫기';
  close.addEventListener('click', closeNotice);
  element.append(icon, text, close);
  document.body.append(element);
  current = { element, timer: setTimeout(closeNotice, NOTICE_DURATION_MS) };
}
