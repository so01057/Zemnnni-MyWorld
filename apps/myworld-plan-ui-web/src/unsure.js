/**
 * @작성자 : zemnnni
 * @파일명 : unsure
 * @작성일 : 2026-12-29
 * @설명 : 실패한 저장이 서버에서 됐는지 모르는가. 끊김, 시간 초과, 5xx는 저장된 뒤에도 날 수 있다. 4xx는 서버가 거절한 것이다.
 */
export const isUnsure = (error) => !(error.status < 500);

/* 일정 저장이 그렇게 실패했을 때의 글 */
export const SAVE_UNSURE = '저장됐는지 알 수 없어요. 달력에서 확인해 주세요.';
