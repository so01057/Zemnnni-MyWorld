/**
 * @작성자 : zemnnni
 * @파일명 : toastElement
 * @작성일 : 2026-12-26
 * @설명 : 공통 toast(toast.js)의 DOM과 동작. CSS를 불러오지 않아 node:test로 확인한다.
 *        마우스나 포커스가 toast 위에 있는 동안은 사라지지 않고, 벗어나면 8초를 처음부터 다시 센다.
 *        지울 때 포커스가 toast 안에 있으면 띄울 때 포커스가 있던 요소로 돌려준다.
 *        모달이 열려 있으면 맨 위 대화상자 안에 그린다(hostToastIn): 뒤 화면을 막는 inert와 Tab 가두기를 그대로 둔 채 키보드로 닿는다.
 */
import { FOCUSABLE, returnFocusTarget } from './modalFocus.js';

export const TOAST_DURATION_MS = 8000;

const TOAST_GAP = 8;

let current = null;

/* 열린 대화상자들. 맨 뒤가 맨 위 창이다 */
const hosts = [];

/* 지금 포커스가 있는 요소와 그 조상들. 포커스가 없으면(body) 빈 목록이다 */
function focusedChain() {
  const chain = [];
  for (let el = document.activeElement; el && el !== document.body; el = el.parentElement) chain.push(el);
  return chain;
}

/* 연 요소가 사라졌거나 disabled면 포커스를 받지 않는다. 실제로 옮겨질 때까지 다음 후보로 간다:
   연 요소(없어졌으면 남은 조상 안의 첫 대상) → 헤더의 더보기 버튼 → 화면의 첫 포커스 대상 */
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

/* 폰 폭에서 toast의 위쪽 자리. 위에 붙은 헤더와 열린 더보기 메뉴 아래에 두고, 화면 밖으로는 나가지 않게 한다 */
export function compactToastTop({ coveredBottom = 0, toastHeight = 0, viewportHeight = Infinity }) {
  const lowest = viewportHeight - toastHeight - TOAST_GAP;
  return Math.max(TOAST_GAP, Math.min(Math.max(0, coveredBottom) + TOAST_GAP, lowest));
}

/* 메뉴는 여닫을 때 transform으로 움직이므로 그 영향을 받지 않는 offset 값으로 잰다 */
function headerCoveredBottom() {
  const menu = document.querySelector('.header-more-dropdown');
  if (menu?.offsetParent) return menu.offsetParent.getBoundingClientRect().top + menu.offsetTop + menu.offsetHeight;
  return document.querySelector('.app-header')?.getBoundingClientRect().bottom ?? 0;
}

/* 폰 폭의 자리를 다시 잰다. 넓은 화면은 CSS가 이 값을 쓰지 않는다. 더보기 메뉴를 여닫을 때 헤더가 부른다 */
export function placeToast() {
  if (!current) return;
  const { element } = current;
  const top = compactToastTop({
    coveredBottom: hosts.length > 0 ? 0 : headerCoveredBottom(),
    toastHeight: element.offsetHeight,
    viewportHeight: globalThis.innerHeight,
  });
  element.style.setProperty('--mw-toast-top', `${top}px`);
}

/* 맨 위 대화상자(없으면 body)로 옮긴다. 옮긴 것을 스크린 리더가 새 알림으로 다시 읽지 않게 role을 뗀다.
   옮기면 포커스와 마우스가 빠졌다는 이벤트가 오지 않을 수 있어 머무름도 푼다 */
function rehostToast() {
  if (!current) return;
  const { element, release } = current;
  const host = hosts[hosts.length - 1] ?? document.body;
  if (element.parentElement === host) return;
  element.removeAttribute('role');
  host.append(element);
  release();
  placeToast();
}

/* 모달이 열릴 때 부른다. 돌려받은 함수를 닫을 때 부르면 남은 맨 위 창이나 body로 돌아간다.
   뒤 화면을 inert로 막기 전에 불러야 떠 있던 toast가 함께 막히지 않는다 */
export function hostToastIn(dialog) {
  hosts.push(dialog);
  rehostToast();
  return () => {
    const at = hosts.lastIndexOf(dialog);
    if (at >= 0) hosts.splice(at, 1);
    rehostToast();
  };
}

export function dismissToast() {
  if (!current) return;
  const { element, openerChain, timer } = current;
  current = null;
  if (timer) clearTimeout(timer);
  globalThis.removeEventListener?.('resize', placeToast);
  const hadFocus = element.contains(document.activeElement);
  element.remove();
  if (hadFocus) restoreFocus(openerChain);
}

/* persist: 저절로 사라지지 않고 닫을 때까지 남는다. 다시 해야 하는 실패 안내에 쓴다 */
export function showToast(message, { persist = false } = {}) {
  if (typeof document === 'undefined') return;
  dismissToast();
  const element = document.createElement('div');
  element.className = 'mw-toast';
  element.setAttribute('role', 'alert');
  const icon = document.createElement('span');
  icon.className = 'mw-toast-icon';
  icon.setAttribute('aria-hidden', 'true');
  icon.textContent = '!';
  const text = document.createElement('p');
  text.className = 'mw-toast-text';
  text.id = 'mw-toast-text';
  text.textContent = message;
  const close = document.createElement('button');
  close.type = 'button';
  close.className = 'mw-toast-close';
  close.textContent = '닫기';
  /* 닫기에 포커스가 오면 내용도 함께 읽힌다 */
  close.setAttribute('aria-describedby', text.id);
  close.addEventListener('click', dismissToast);
  element.append(icon, text, close);

  const holds = { pointer: false, focus: false };
  const toast = { element, openerChain: focusedChain(), timer: null };
  const updateTimer = () => {
    if (toast.timer) clearTimeout(toast.timer);
    toast.timer = null;
    if (persist || current !== toast || holds.pointer || holds.focus) return;
    toast.timer = setTimeout(dismissToast, TOAST_DURATION_MS);
  };
  toast.release = () => { holds.pointer = false; holds.focus = false; updateTimer(); };
  const hold = (key, value) => () => { holds[key] = value; updateTimer(); };
  element.addEventListener('pointerenter', hold('pointer', true));
  element.addEventListener('pointerleave', hold('pointer', false));
  element.addEventListener('focusin', hold('focus', true));
  element.addEventListener('focusout', hold('focus', false));

  (hosts[hosts.length - 1] ?? document.body).append(element);
  current = toast;
  globalThis.addEventListener?.('resize', placeToast);
  placeToast();
  updateTimer();
}
