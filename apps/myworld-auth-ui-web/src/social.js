/**
 * @파일명 : social
 * @설명 : 로그인 화면의 소셜 로그인 버튼과 안내 문구가 쓰는 값.
 *        서버가 켜진 제공자만 알려 주고(GET /oauth2/providers), 화면은 그 가운데 버튼이 있는 것만 그린다.
 *        목록을 읽지 못하면 버튼을 그리지 않는다(아이디·비밀번호 로그인은 그대로 된다).
 */

/* 화면에 버튼이 있는 제공자. 이 순서로 그린다 */
export const SOCIAL_PROVIDERS = ['google', 'kakao'];

const PROVIDERS_PATH = '/oauth2/providers';
/* 목록이 오지 않으면 이만큼 기다린 뒤 버튼 없이 화면을 정한다 */
const PROVIDERS_TIMEOUT_MS = 5000;

/* 응답에서 버튼을 그릴 제공자만 고른다. 모양이 다르거나 모르는 이름은 버린다 */
export function enabledProviders(json) {
  const names = json?.data;
  if (!Array.isArray(names)) return [];
  return SOCIAL_PROVIDERS.filter((name) => names.includes(name));
}

/* 실패(연결 실패, 시간 초과, 오류 응답, JSON이 아닌 본문)는 모두 빈 목록이다. 예외를 던지지 않는다 */
export async function fetchEnabledProviders(authUrl, fetchImpl = fetch) {
  try {
    const res = await fetchImpl(`${authUrl}${PROVIDERS_PATH}`, {
      headers: { Accept: 'application/json' },
      signal: AbortSignal.timeout(PROVIDERS_TIMEOUT_MS),
    });
    if (!res.ok) return [];
    return enabledProviders(await res.json());
  } catch {
    return [];
  }
}

/* 소셜 로그인이 로그인 화면으로 돌려보내며 주소의 error에 싣는 코드. 이 셋만 문구로 바꾼다 */
const OAUTH_ERROR_MESSAGE = {
  oauth_provider_unavailable: '지금은 이 방법으로 로그인할 수 없어요.',
  oauth_cancelled: '로그인을 취소했어요.',
  oauth_failed: '소셜 로그인에 실패했어요. 다시 시도해 주세요.',
};

/* 아는 코드면 안내 문구, 아니면 ''. 주소로 받은 값은 화면에 그대로 넣지 않는다 */
export function oauthErrorMessage(search) {
  const code = new URLSearchParams(search).get('error');
  return code !== null && Object.hasOwn(OAUTH_ERROR_MESSAGE, code) ? OAUTH_ERROR_MESSAGE[code] : '';
}

/* error를 뺀 쿼리 문자열('?a=1' 또는 ''). 새로 고침 때 같은 안내가 다시 뜨지 않게 주소에서 지운다 */
export function searchWithoutError(search) {
  const params = new URLSearchParams(search);
  params.delete('error');
  const rest = params.toString();
  return rest ? `?${rest}` : '';
}

/* 정보 톤으로 보일 코드. 사용자가 스스로 취소한 것은 오류가 아니다 */
const OAUTH_INFO_CODES = ['oauth_cancelled'];

/* 소셜 버튼이 하나도 없을 때의 안내. "이 방법"이 무엇인지도, 다시 시도할 버튼도 화면에 없다 */
export const NO_SOCIAL_LOGIN = '지금은 소셜 로그인을 쓸 수 없어요.';

/* 켜진 제공자 목록에 맞춘 안내 줄. 버튼이 없으면 경고를 위 글로 바꾼다. 스스로 취소했다는 정보 안내는 그대로다 */
export function noticeForProviders(line, providers) {
  if (providers?.length !== 0 || !line.message || line.tone === 'info') return line;
  return { ...line, message: NO_SOCIAL_LOGIN };
}

/* 안내 줄에 놓을 값({ message, tone }). 아는 코드가 아니면 undefined */
export function oauthNotice(search) {
  const message = oauthErrorMessage(search);
  if (!message) return undefined;
  const code = new URLSearchParams(search).get('error');
  return { message, tone: OAUTH_INFO_CODES.includes(code) ? 'info' : 'warning' };
}
