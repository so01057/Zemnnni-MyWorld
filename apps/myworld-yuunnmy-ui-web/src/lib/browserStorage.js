/**
 * @파일명 : browserStorage
 * @설명 : 브라우저 저장소(localStorage, sessionStorage)를 안전하게 꺼낸다(T-58e).
 *        쿠키를 전부 막은 브라우저는 globalThis.localStorage를 읽는 것만으로 SecurityError를 던진다.
 *        기본 인자에 그대로 쓰면 함수 안의 try에 닿기 전에 예외가 나므로, 여기서 잡아 null을 돌려준다.
 */
export function browserStorage(name, root = globalThis) {
  try {
    return root?.[name] ?? null;
  } catch {
    return null;
  }
}
