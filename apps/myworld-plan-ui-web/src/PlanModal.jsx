/**
 * @작성자 : zemnnni
 * @파일명 : PlanModal
 * @작성일 : 2026-12-16
 * @설명 : plan 모달. @myworld/ui-common Dialog에 plan 쓰임새만 정해 넘긴다:
 *        머리 줄 ✕ 닫기를 두고(closeButton), 포털 없이 앱 안에 그리며(portal=false: .app-layout의 포인트 색 변수를 물려받는다),
 *        Escape는 버블 단계에서 받는다(escapeCapture=false: 창 안 달력 팝업·툴팁이 먼저 쓴 Escape로는 닫지 않는다).
 *
 * Props:
 *   title    — 제목(문자열 또는 노드). 대화상자의 이름이 된다
 *   onClose  — 닫기(✕, 바탕 누름, Escape, 뒤로 가기). 닫지 않고 먼저 물어볼 때는 false를 돌려준다
 *   onBack   — 뒤로 가기만 다르게 받을 때(useBackClose의 onBack). 없으면 onClose
 *   wide     — 넓은 상자
 *   busy     — 처리 중(저장·업로드). 참이면 ✕·바탕 누름·Escape·뒤로 가기로 닫지 않는다(Dialog busy)
 */
import { Dialog } from '@myworld/ui-common';
import { useBackClose } from './useBackClose.js';

export default function PlanModal({ title, onClose, onBack = onClose, wide = false, busy = false, children }) {
  useBackClose(() => (busy ? false : onBack()));
  return (
    <Dialog title={title} onClose={onClose} wide={wide} busy={busy} closeButton portal={false} escapeCapture={false}>
      {children}
    </Dialog>
  );
}
