/* 같은 글자를 다시 넣으면 role="status" 영역의 내용이 바뀌지 않아 스크린 리더가 다시 읽지 않는다.
   그래서 같은 글자는 한 번 비웠다가 잠시 뒤 채운다. 바로 다음 틱에 채우면 일부 스크린 리더가
   두 변화를 하나로 합쳐 놓치므로 짧게 기다린다 */
export const REANNOUNCE_DELAY_MS = 100;

/* react-datepicker는 고른 날짜가 지금 값과 같으면(isEqual) onChange를 부르지 않는다.
   날짜만 칸은 고른 날짜가 00:00이라 같은 날을 다시 고르면 announce까지 가지 않으므로
   공식 prop allowSameDay로 같은 날에도 onChange를 부르게 한다. 같은 값의 onChange는
   날짜·시간 칸에서 같은 날을 다시 고를 때 이미 오던 호출이라 사용처에 새 경우가 아니다 */
export const SAME_DAY_PICK_PROPS = { allowSameDay: true };

/*
 * DatePicker 선택 알림 영역의 글자를 정한다. render(text)가 영역에 그릴 글자를 받는다.
 *   announce(text)  달력에서 고른 뒤 부른다. 지금 글자와 같으면 비웠다가 delay 뒤 다시 채운다
 *   clear()         조각 입력으로 값을 고치거나 지울 때 부른다. 조각은 자기 이름으로 읽히므로 알림을 비운다
 *   dispose()       언마운트 때 기다리는 채움을 취소한다
 * 처음에는 빈 글자이고, 부르기 전에는 render를 부르지 않는다
 */
export function createSelectedAnnouncer(render, {
  schedule = setTimeout,
  cancel = clearTimeout,
  delay = REANNOUNCE_DELAY_MS,
} = {}) {
  let current = '';
  let pending = null;

  const show = (text) => {
    current = text;
    render(text);
  };
  const cancelPending = () => {
    if (pending !== null) cancel(pending);
    pending = null;
  };

  return {
    announce(text) {
      cancelPending();
      if (text && text === current) {
        show('');
        pending = schedule(() => {
          pending = null;
          show(text);
        }, delay);
        return;
      }
      show(text);
    },
    clear() {
      cancelPending();
      if (current) show('');
    },
    dispose: cancelPending,
  };
}
