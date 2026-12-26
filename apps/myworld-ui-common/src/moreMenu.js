/**
 * 더보기(⋯) 메뉴에 그릴 칸의 순서를 정한다.
 * 설정(다크 모드 토글, moreChildren)이 위, 구분선, 계정 동작(moreActions)이 아래다.
 * 되돌리기 어려운 동작을 메뉴 끝에 두는 HIG, Material 관례를 따른다.
 * 설정이 없으면 구분선 없이 계정 동작만 그린다.
 *
 * @returns {Array<'darkToggle'|'children'|'divider'|'actions'>}
 */
export function moreMenuSections({ hasDarkToggle = false, hasChildren = false, actionCount = 0 } = {}) {
  const settings = [];
  if (hasDarkToggle) settings.push('darkToggle');
  if (hasChildren) settings.push('children');
  if (actionCount === 0) return settings;
  return settings.length > 0 ? [...settings, 'divider', 'actions'] : ['actions'];
}

/* 회원 탈퇴처럼 되돌리기 어려운 동작. danger를 주지 않으면 key 'withdraw'를 파괴적인 동작으로 본다 */
export function isDangerAction(action) {
  return action.danger ?? action.key === 'withdraw';
}

export const LOGOUT_PENDING_LABEL = '로그아웃하는 중…';

/* 서버를 기다리는 동안 버튼과 알림 칸에 쓰는 글. pendingLabel을 주지 않으면 key 'logout'은 로그아웃 문구를 쓴다 */
export function pendingLabelOf(action) {
  return action.pendingLabel ?? (action.key === 'logout' ? LOGOUT_PENDING_LABEL : `${action.label} 처리 중…`);
}

/*
 * 더보기 메뉴가 열린 동안 누른 키를 처리한다. Escape(한글 조합 중이 아닐 때)면 메뉴를 닫고 포커스를 더보기 버튼으로 돌린다.
 * 처리했으면 true.
 */
export function handleMoreMenuKey(e, { close, focusButton }) {
  if (e.key !== 'Escape' || e.isComposing) return false;
  close();
  focusButton();
  return true;
}

/*
 * 메뉴 바깥을 눌렀는지 본다. 열린 aria-modal 대화상자(body로 포털된 아이콘 업로더, 탈퇴 창 등)와
 * 그 바탕(data-modal-layer) 안의 누름은 바깥으로 보지 않는다. 그렇지 않으면 모달 ✕나 바탕을 눌러 닫을 때 뒤 메뉴까지 닫혀 포커스를 돌려줄 자리가 사라진다.
 */
export function isOutsidePress(container, target) {
  if (!container || !target) return false;
  if (container.contains(target)) return false;
  if (target.closest?.('[aria-modal="true"], [data-modal-layer]')) return false;
  return true;
}
