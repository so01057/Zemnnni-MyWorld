/**
 * @작성자 : zemnnni
 * @파일명 : withdrawalFailure
 * @작성일 : 2026-12-27
 * @설명 : 탈퇴 요청이 실패했을 때 탈퇴 창이 할 일. 넣은 값이 틀린 것이 아닌 실패는 입력칸을 틀린 칸처럼 보이지 않는다.
 */
import { ApiError, errorMessage } from './api/client.js';

/* 비밀번호를 여러 번 틀려 확인을 잠시 막음(429) */
const PAUSED_CODE = 'AUTH050';
const TOO_MANY_STATUS = 429;

/* 서버가 넣은 값을 보고 거절했는가. 연결 끊김, 5xx(AUTH048 포함), 429는 넣은 값을 판단한 답이 아니다 */
const isRejected = (err) => err instanceof ApiError && err.status < 500 && err.status !== TOO_MANY_STATUS;

/* { message: 보일 글, rejected: 입력칸을 틀린 칸으로 보이고 포커스를 옮길지, clearPassword: 적은 비밀번호를 지울지 } */
export function withdrawalFailure(err) {
  if (err?.code === PAUSED_CODE) {
    const wait = err.retryAfter > 0 ? `${Math.ceil(err.retryAfter / 60)}분 뒤` : '잠시 뒤';
    return { message: `비밀번호를 여러 번 틀려 지금은 확인할 수 없어요. ${wait} 다시 시도해 주세요.`, rejected: false, clearPassword: true };
  }
  return { message: errorMessage(err, '탈퇴하지 못했습니다.'), rejected: isRejected(err), clearPassword: false };
}
