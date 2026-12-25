/**
 * @작성자 : zemnnni
 * @파일명 : noticeElement
 * @작성일 : 2026-12-26
 * @설명 : 공통 안내(notice.js)의 DOM과 동작. CSS를 불러오지 않아 node:test로 확인한다.
 *        마우스나 포커스가 안내 위에 있는 동안은 사라지지 않고, 벗어나면 8초를 처음부터 다시 센다.
 *        지울 때 포커스가 안내 안에 있으면 안내를 띄울 때 포커스가 있던 요소로 돌려준다.
 */
import { FOCUSABLE, returnFocusTarget } from './modalFocus.js';

export const NOTICE_DURATION_MS = 8000;

let current = null;

/* 지금 포커스가 있는 요소와 그 조상들. 포커스가 없으면(body) 빈 목록이다 */
function focusedChain() {
  const chain = [];
  for (let el = document.activeElement; el && el !== document.body; el = el.parentElement) chain.push(el);
  return chain;
}

/* 연 요소가 사라졌거나 disabled면 포커스를 받지 않는다. 실제로 옮겨질 때까지 다음 후보로 간다:
   연 요소(없어졌으면 남은 조상 안의 첫 대상) → 헤더의 더보기 버튼(로그아웃 항목은 메뉴와 함께 사라진다) → 화면의 첫 포커스 대상 */
function restoreFocus(openerChain) {
  const candidates = [
    returnFocusTarget(openerChain),
    document.querySelector('.header-more-btn'),
    ...document.querySelectorAll(FOCUSABLE),
  ];
  for (const el of candidates) {
    if (!el) continue;
    el.focus();
    if (document.activeElement === el) return;
  }
}

function closeNotice() {
  if (!current) return;
  const { element, openerChain, timer } = current;
  current = null;
  if (timer) clearTimeout(timer);
  const hadFocus = element.contains(document.activeElement);
  element.remove();
  if (hadFocus) restoreFocus(openerChain);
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

  const notice = { element, openerChain: focusedChain(), timer: null };
  const holds = { pointer: false, focus: false };
  const updateTimer = () => {
    if (notice.timer) clearTimeout(notice.timer);
    notice.timer = null;
    if (current !== notice || holds.pointer || holds.focus) return;
    notice.timer = setTimeout(closeNotice, NOTICE_DURATION_MS);
  };
  const hold = (key, value) => () => { holds[key] = value; updateTimer(); };
  element.addEventListener('pointerenter', hold('pointer', true));
  element.addEventListener('pointerleave', hold('pointer', false));
  element.addEventListener('focusin', hold('focus', true));
  element.addEventListener('focusout', hold('focus', false));

  document.body.append(element);
  current = notice;
  updateTimer();
}
