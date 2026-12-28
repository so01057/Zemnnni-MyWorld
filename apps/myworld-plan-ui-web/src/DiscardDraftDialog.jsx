/**
 * @작성자 : zemnnni
 * @파일명 : DiscardDraftDialog
 * @작성일 : 2026-12-28
 * @설명 : 새 일정·일정 고치기 창을 닫기 전에 적던 것을 버릴지 묻는 창. 모양은 올리기의 UploadStopDialog와 같다.
 *        뒤로 가기, Escape, 바탕 누름은 이 창만 닫고, 포커스는 적던 창으로 돌아간다.
 *
 * Props:
 *   onKeep     계속 쓰기
 *   onDiscard  버리기. 부모가 적던 창까지 닫는다
 */
import { Dialog } from '@myworld/ui-common';
import { useBackClose } from './useBackClose.js';

export default function DiscardDraftDialog({ onKeep, onDiscard }) {
  useBackClose(onKeep);
  return (
    <Dialog
      title="적던 내용을 버릴까요?" describedBy="discard-draft-body" onClose={onKeep}
      actions={(
        <>
          <button type="button" className="btn-secondary" onClick={onKeep}>계속 쓰기</button>
          <button type="button" className="btn-danger" onClick={onDiscard}>버리기</button>
        </>
      )}
    >
      <p id="discard-draft-body" className="album-delete-body">저장하지 않은 내용은 사라져요.</p>
    </Dialog>
  );
}
