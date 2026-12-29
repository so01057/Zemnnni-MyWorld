/**
 * @작성자 : zemnnni
 * @파일명 : unsure
 * @작성일 : 2026-12-29
 * @설명 : 실패한 저장이 서버에서 됐는지 모르는가. 끊김, 시간 초과, 5xx는 저장된 뒤에도 날 수 있다. 4xx는 서버가 거절한 것이다.
 */
export const isUnsure = (error) => !(error.status < 500);
