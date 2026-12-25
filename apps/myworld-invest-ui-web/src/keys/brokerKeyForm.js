/**
 * @작성자 : zemnnni
 * @파일명 : brokerKeyForm
 * @작성일 : 2026-12-25
 * @설명 : 증권사 키 관리 창의 판단. 화면 없이 돌 수 있는 순수 함수만 둔다.
 *        키는 토스증권 것만 받는다. 옛 증권사 키 줄은 "지원하지 않음"으로 보이고 지우기만 된다.
 *        계좌번호는 사람이 적지 않고, 토스가 준 계좌 목록에서 둘 이상일 때만 고른다.
 */

export const TOSS = 'TOSS';

export const EMPTY_KEY_FORM = { nickname: '', appKey: '', appSecret: '' };

/* 새 키에 꼭 있어야 하는 칸과 비었을 때의 안내 */
const REQUIRED = [['appKey', 'App Key를 적어 주세요.'], ['appSecret', 'App Secret을 적어 주세요.']];

/* 서버가 supported를 주면 그대로 믿고, 옛 응답이면 증권사 코드로 가린다 */
export function isSupportedKey(key) {
  if (typeof key?.supported === 'boolean') return key.supported;
  return key?.brokerCode === TOSS;
}

export function splitKeys(keys) {
  const list = Array.isArray(keys) ? keys : [];
  return { supported: list.filter(isSupportedKey), unsupported: list.filter((k) => !isSupportedKey(k)) };
}

/* 명칭은 서버(inv_user_broker_key의 칸 너비)와 같이 글자 수 100까지다. 문구도 서버와 같다 */
export const NICKNAME_MAX = 100;

export function nicknameError(text) {
  return Array.from(nicknameOf(text)).length > NICKNAME_MAX ? '명칭은 100자까지 적을 수 있습니다.' : '';
}

/* 새 키는 앱 키와 시크릿이 모두 있어야 한다. 고칠 때는 비워 두면 기존 값을 쓴다. 명칭 길이는 둘 다 본다 */
export function validateKeyForm(form, editing) {
  const errors = editing ? {} : Object.fromEntries(REQUIRED.filter(([field]) => !String(form?.[field] ?? '').trim()));
  const nickname = nicknameError(form?.nickname);
  if (nickname) errors.nickname = nickname;
  return errors;
}

/*
 * 저장 실패를 나눈다. 화면에 있는 칸(shown)의 서버 오류는 그 칸 아래에 보이고,
 * 칸별 오류가 없거나 화면에 없는 칸의 것이 섞이면 서버의 한 줄(message)도 보인다.
 */
export function keyFailure(fields, message, shown) {
  const entries = Object.entries(fields ?? {}).filter(([, value]) => typeof value === 'string' && value !== '');
  const known = Object.fromEntries(entries.filter(([key]) => shown.includes(key)));
  const allShown = entries.length > 0 && entries.every(([key]) => shown.includes(key));
  return { fields: known, message: allShown ? '' : String(message ?? '') };
}

/*
 * 저장 뒤의 키 확인. 서버는 계좌 목록 실패를 토스의 거절이든 장애·한도든 모두 502 INV017로 주고 글만 다르다.
 * 코드로 가를 수 없으므로 글로 짐작하지 않고 실패는 한 문구로 알린다.
 */
export const KEY_UNCONFIRMED = '키를 저장했지만 토스증권에서 확인하지 못했어요. App Key와 App Secret이 맞는지 확인해 주세요.';

export function keyCheckWarning(check) {
  return check?.ok ? '' : KEY_UNCONFIRMED;
}

/* 앱키나 시크릿을 보내는 저장만 다시 확인한다(명칭·계좌만 바꾸면 하지 않는다) */
export function changesCredentials(body) {
  return Boolean(body?.appKey || body?.appSecret);
}

/*
 * 보낼 본문. 증권사는 늘 토스다. 계좌(accountSeq)는 고른 값이 있을 때만 싣는다:
 * 싣지 않으면 서버가 저장된 값을 그대로 둔다.
 */
export function keyBody(form, accountSeq) {
  const body = {
    brokerCode: TOSS,
    nickname: String(form?.nickname ?? '').trim(),
    appKey: String(form?.appKey ?? '').trim(),
    appSecret: String(form?.appSecret ?? '').trim(),
  };
  if (typeof accountSeq === 'string' && accountSeq !== '') body.accountNo = accountSeq;
  return body;
}

/* 명칭 바로 고치기로 보낼 값. 앞뒤 빈칸을 뗀다(비우면 명칭 없는 키가 된다) */
export function nicknameOf(text) {
  return String(text ?? '').trim();
}

/* 계좌 고르기는 계좌가 둘 이상일 때만 보인다 */
export function needsAccountChoice(accounts) {
  return Array.isArray(accounts) && accounts.length >= 2;
}

/* 저장된 값과 같은 accountSeq가 있으면 그것, 없으면 서버가 쓰는 것과 같은 첫 계좌 */
export function selectedAccountSeq(accounts, stored) {
  if (!Array.isArray(accounts) || accounts.length === 0) return '';
  const match = accounts.find((a) => a?.accountSeq === stored);
  return String((match ?? accounts[0]).accountSeq ?? '');
}

/* 고르기 목록의 한 줄: 계좌 종류 이름과 계좌번호 끝 네 자리만 보인다 */
export function accountOptionText(account) {
  const name = typeof account?.name === 'string' && account.name ? account.name : '계좌';
  const tail = typeof account?.tail === 'string' ? account.tail : '';
  return tail ? `${name} (끝자리 ${tail})` : name;
}
