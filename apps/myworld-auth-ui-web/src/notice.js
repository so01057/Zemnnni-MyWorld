/**
 * @파일명 : notice
 * @설명 : 로그인 화면의 오류 줄과 안내 줄이 쓰는 값(T-58f). 화면 없이 시험할 수 있게 React 밖에 둔다.
 *        - 경고 톤(오류·실패): 앰버 글자와 ! 아이콘, role="alert". 정보 톤(취소, 가입됨): 보통 글자색과 i 아이콘, role="status".
 *        - 줄은 빈 채로 먼저 그리고 조금 뒤에 글을 넣는다. 화면 읽기 프로그램은 live 영역이 생긴 뒤 바뀐 글만 읽으므로,
 *          화면이 뜰 때부터 있는 안내도 한 번 읽힌다. 같은 글을 다시 알릴 때도 비웠다가 넣는다.
 */

export const NOTICE_TONE = {
  warning: { role: 'alert', live: 'assertive' },
  info: { role: 'status', live: 'polite' },
};

export function noticeTone(tone) {
  return Object.hasOwn(NOTICE_TONE, tone) ? tone : 'warning';
}

/* 비운 뒤 글을 넣기까지의 틈. 이보다 짧으면 비운 것과 넣은 것이 한 번의 변화로 묶여 같은 글이 다시 읽히지 않을 수 있다 */
export const ANNOUNCE_DELAY_MS = 80;

/* 줄을 비우고 조금 뒤에 글을 넣는다. 돌려주는 함수는 아직 넣지 않은 글을 취소한다 */
export function announce(message, { set, schedule = setTimeout, cancel = clearTimeout, delay = ANNOUNCE_DELAY_MS }) {
  set('');
  if (!message) return () => {};
  const timer = schedule(() => set(message), delay);
  return () => cancel(timer);
}

/* 줄 하나의 상태. seq가 오르면 같은 글이어도 다시 알리고, focusSeq가 오르면 포커스도 줄로 옮긴다 */
export const EMPTY_LINE = { message: '', tone: 'warning', seq: 0, focusSeq: 0 };

export function lineReducer(state, action) {
  switch (action.type) {
    /* 글을 놓는다. 글이 있으면 놓을 때마다 다시 알린다(빈 칸으로 두 번 눌러도 두 번 읽힌다) */
    case 'set':
      return {
        ...state,
        message: action.message ?? '',
        tone: noticeTone(action.tone ?? state.tone),
        seq: action.message ? state.seq + 1 : state.seq,
      };
    /* 이미 보이는 글이어도 다시 알리고 포커스를 줄로 옮긴다. 요청을 보내지 않고 멈출 때(쿠키 막힘) 쓴다 */
    case 'announce':
      return {
        ...state,
        message: action.message ?? state.message,
        tone: noticeTone(action.tone ?? state.tone),
        seq: state.seq + 1,
        focusSeq: state.focusSeq + 1,
      };
    default:
      return state;
  }
}
