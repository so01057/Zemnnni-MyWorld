/**
 * @파일명 : loadState
 * @설명 : 글과 글 목록의 불러오기 상태. 화면 없이 테스트할 수 있게 문구와 상태 전이를 여기에 둔다.
 *        없는 글(404)은 오류가 아니라 안내로 보이고, 목록을 못 불러오면 다시 시도로 같은 목록을 다시 부른다.
 */

export const NOT_FOUND_NOTICE = {
  title: '글을 찾을 수 없어요',
  body: '주소가 바뀌었거나 삭제된 글이에요.',
  action: '글 목록 보기',
};

export const POST_ERROR_TITLE = '글을 불러오지 못했어요';

export const LIST_ERROR_NOTICE = {
  body: '글 목록을 불러오지 못했어요. 잠시 후 다시 시도해 주세요.',
  action: '다시 시도',
};

/* 글을 못 불러온 까닭을 안내로 바꾼다. 404가 아닌 오류의 설명은 부르는 쪽이 정한다 */
export function postFailure(err, describe) {
  if (err?.status === 404) return { ...NOT_FOUND_NOTICE, notFound: true };
  return { title: POST_ERROR_TITLE, body: describe(err), action: NOT_FOUND_NOTICE.action, notFound: false };
}

export const initialListState = { items: [], page: null, loading: true, failed: false, attempt: 0 };

/* 목록 상태 전이. retry 는 attempt 를 올려 목록 효과가 처음 쪽부터 다시 부르게 한다 */
export function listReducer(state, action) {
  switch (action.type) {
    case 'request':
      return { ...state, loading: true, failed: false };
    case 'loaded':
      return {
        ...state,
        loading: false,
        failed: false,
        page: action.page,
        items: action.append ? [...state.items, ...action.page.items] : action.page.items,
      };
    case 'failed':
      return { ...state, loading: false, failed: true };
    case 'retry':
      return { ...state, loading: true, failed: false, attempt: state.attempt + 1 };
    default:
      return state;
  }
}
