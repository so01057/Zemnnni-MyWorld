/**
 * @작성자 : zemnnni
 * @파일명 : withdrawalFailure
 * @작성일 : 2026-12-27
 * @설명 : 탈퇴 요청이 실패했을 때 탈퇴 창이 할 일. 넣은 값이 틀린 것이 아닌 실패는 입력칸을 틀린 칸처럼 보이지 않는다.
 */
import { errorMessage } from './api/client.js';

/* 비밀번호를 여러 번 틀려 확인을 잠시 막음(429) */
const PAUSED_CODE = 'AUTH050';
/* 지금은 처리할 수 없음(503) */
const BUSY_CODE = 'AUTH048';

/* { message: 보일 글, rejected: 입력칸을 틀린 칸으로 보이고 포커스를 옮길지, clearPassword: 적은 비밀번호를 지울지 } */
export function withdrawalFailure(err) {
  if (err?.code === PAUSED_CODE) {
    const wait = err.retryAfter > 0 ? `${Math.ceil(err.retryAfter / 60)}분 뒤` : '잠시 뒤';
    return { message: `비밀번호를 여러 번 틀려 지금은 확인할 수 없어요. ${wait} 다시 시도해 주세요.`, rejected: false, clearPassword: true };
  }
  return { message: errorMessage(err, '탈퇴하지 못했습니다.'), rejected: err?.code !== BUSY_CODE, clearPassword: false };
}
