/**
 * @작성자 : zemnnni
 * @파일명 : ExtractResult
 * @작성일 : 2026-12-30
 * @설명 : 뽑기 하나의 화면. 뽑는 중, 멈춤(실패), 0개, 후보 카드들을 그린다. 상태가 바뀌면 role="status" 한 줄로 알린다.
 *
 * Props:
 *   extraction   뽑기(서버 응답)
 *   late         2분이 지나 묻기를 멈췄는지
 *   warning      이 화면에서 한 일의 실패 안내
 *   canRetry     다시 시도 단추를 보일지
 *   busy         처리 중인지. 단추는 aria-disabled로 막는다
 *   sureCount    "모두 저장"이 저장할 카드 수
 *   children     후보 카드들
 *   onCheckAgain(), onRetry(), onDiscard(), onNew(), onAddManually(), onSaveAll()
 */
import { ProgressBar } from '@myworld/ui-common';
import AlbumWarning from './AlbumWarning.jsx';
import { failCodeText, isNothingFound, openItems } from './extraction.js';

function statusText(extraction, late) {
  if (extraction.status === 'PENDING') return late ? '아직 뽑고 있어요. 조금 뒤에 다시 확인해 주세요.' : '일정을 뽑는 중이에요';
  if (extraction.status === 'FAILED') return '일정을 뽑지 못하고 멈췄어요';
  if (isNothingFound(extraction)) return '뽑을 일정이 없어요';
  const left = openItems(extraction).length;
  if (left > 0) return `확인할 일정이 ${left}개 있어요`;
  return extraction.items.some((item) => item.status === 'SAVED') ? '모두 확인했어요' : '남은 일정이 없어요';
}

export default function ExtractResult({
  extraction, late, warning, canRetry, busy, sureCount, children, onCheckAgain, onRetry, onDiscard, onNew, onAddManually, onSaveAll,
}) {
  const { status } = extraction;
  const left = openItems(extraction).length;
  const waiting = status === 'PENDING';
  const again = <button type="button" className={canRetry ? 'btn-secondary' : 'btn-primary'} aria-disabled={busy} onClick={busy ? undefined : onNew}>{isNothingFound(extraction) ? '다시 하기' : '새로 올리기'}</button>;
  return (
    <>
      <p className="extract-status" role="status">{statusText(extraction, late)}</p>
      {waiting && !late && <ProgressBar label="일정 뽑는 중" placement="inline" />}
      {waiting && <p className="extract-hint">창을 닫아도 계속 뽑아요. 다시 열면 이어서 볼 수 있어요.</p>}
      {status === 'FAILED' && <p className="extract-hint">{failCodeText(extraction.failCode)}</p>}

      {left > 0 && extraction.transcript && (
        <details className="extract-transcript">
          <summary>{extraction.kind === 'text' ? '붙여 넣은 글' : '이렇게 들었어요'}</summary>
          <p>{extraction.transcript}</p>
        </details>
      )}
      {sureCount >= 2 && (
        <div className="extract-save-all">
          <button type="button" className="btn-primary" aria-disabled={busy} onClick={busy ? undefined : onSaveAll}>모두 저장</button>
          {left > sureCount && <span className="extract-hint">확인이 필요한 {left - sureCount}개는 건너뛰어요.</span>}
        </div>
      )}
      {children && <ul className="extract-cards">{children}</ul>}
      {warning && <AlbumWarning>{warning}</AlbumWarning>}

      <div className="extract-actions">
        {waiting && late && <button type="button" className="btn-primary" onClick={onCheckAgain}>다시 확인</button>}
        {status === 'FAILED' && <button type="button" className="btn-danger" aria-disabled={busy} onClick={busy ? undefined : onDiscard}>버리기</button>}
        {!waiting && left === 0 && again}
        {status === 'READY' && left === 0 && <button type="button" className="btn-secondary" onClick={onAddManually}>직접 추가</button>}
        {canRetry && <button type="button" className="btn-primary" aria-disabled={busy} onClick={busy ? undefined : onRetry}>다시 시도</button>}
      </div>
    </>
  );
}
