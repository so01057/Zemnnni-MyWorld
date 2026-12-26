/**
 * @작성자 : zemnnni
 * @파일명 : menuEscape
 * @작성일 : 2026-12-26
 * @설명 : 캘린더 옵션 패널이 열린 동안의 Escape. 패널을 닫고 포커스를 연 버튼으로 돌린다. 한글 조합 중의 Escape는 건드리지 않는다.
 *        preventDefault로 이 Escape는 쓰였다고 알려, 감싼 모달(PlanModal)이 함께 닫히지 않게 한다. 처리했으면 true.
 */
export function handleMenuEscape(e, closeToTrigger) {
  if (e.key !== 'Escape' || e.isComposing) return false;
  e.preventDefault();
  closeToTrigger();
  return true;
}
