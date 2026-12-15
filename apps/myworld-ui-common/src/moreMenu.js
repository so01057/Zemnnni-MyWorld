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
