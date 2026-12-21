/**
 * @파일명 : Modal
 * @설명 : 확인 창(사진 지우기, 초안 확정, 사용 신청 승인·거절). @myworld/ui-common Dialog가 web-ui.md의 모달 규칙을 지킨다:
 *        body에 포털로 그리고 뒤 화면은 inert·aria-hidden, 열면 안으로 포커스(첫 입력칸, 없으면 첫 버튼),
 *        Tab은 안에서 돌고, Escape·바탕 누름(누름과 뗌이 둘 다 바탕일 때)·취소로 닫으면 연 자리로 돌아간다.
 *        처리 중(busy)에는 닫지 않고 포커스를 대화상자 자체에 둔다. 여기서는 본문을 .modal-body로 감싸고,
 *        Dialog가 aria-describedby를 받지 않으므로 그려진 뒤 대화상자(role=dialog)에 본문 id를 설명으로 단다.
 */
import { useEffect, useId, useRef } from 'react';
import { Dialog } from '@myworld/ui-common';

export function Modal({ title, onClose, busy = false, children, actions }) {
  const id = useId();
  const ref = useRef(null);
  useEffect(() => {
    const dialog = ref.current?.closest('[role="dialog"]');
    if (!dialog) return undefined;
    dialog.setAttribute('aria-describedby', id);
    return () => dialog.removeAttribute('aria-describedby');
  }, [id]);
  return (
    <Dialog title={title} onClose={onClose} busy={busy} actions={actions}>
      <div className="modal-body" id={id} ref={ref}>{children}</div>
    </Dialog>
  );
}
