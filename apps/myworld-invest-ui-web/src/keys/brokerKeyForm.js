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

/* 새 키는 앱 키와 시크릿이 모두 있어야 한다. 고칠 때는 비워 두면 기존 값을 쓴다 */
export function validateKeyForm(form, editing) {
  if (editing) return {};
  return Object.fromEntries(REQUIRED.filter(([field]) => !String(form?.[field] ?? '').trim()));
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
