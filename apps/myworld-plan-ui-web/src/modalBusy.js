/**
 * @작성자 : zemnnni
 * @파일명 : modalBusy
 * @작성일 : 2026-12-16
 * @설명 : plan 모달의 처리 중 닫기 규칙. 저장·업로드 같은 요청이 도는 동안에는 바탕 누름·Escape·✕·취소로 닫지 않는다
 *        (@myworld/ui-common 탈퇴 창의 submitting과 같은 규칙).
 */

/* 처리 중이면 null(닫지 않음), 아니면 onClose. 바탕 누름·Escape 도우미는 null을 받으면 닫지 않는다 */
export function closeUnlessBusy(onClose, busy) {
  return busy ? null : onClose;
}
