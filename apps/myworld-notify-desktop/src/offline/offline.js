/**
 * @파일명 : offline
 * @설명 : 안내 페이지의 "다시 시도" 단추와 "아직 연결되지 않았어요" 줄. main 과는 주소로만 주고받는다.
 *         받는 값: ?failedAt=<또 실패한 시각(ms)>&manual=1(사용자가 눌러서 다시 불렀을 때)
 */
/* src/lib/navigation.js 의 RETRY_URL 과 같다 */
const RETRY_URL = 'myworld-notify://retry';
/* 바로 실패해도 눌린 것이 보이게 이만큼은 "다시 시도하는 중…"을 보인다 */
const BUSY_MS = 600;
/* 화면 읽기 프로그램은 페이지가 뜬 뒤에 바뀐 role="status" 만 읽는다 */
const ANNOUNCE_MS = 200;

const button = document.getElementById('retry');
const line = document.getElementById('status');

/* disabled 를 쓰면 초점이 사라져 바뀐 글이 읽히지 않는다. aria-disabled 로 알리고 누름은 여기서 막는다 */
button.addEventListener('click', () => {
  if (button.getAttribute('aria-disabled') === 'true') return;
  button.setAttribute('aria-disabled', 'true');
  button.textContent = '다시 시도하는 중…';
  setTimeout(() => location.assign(RETRY_URL), BUSY_MS);
});

const params = new URLSearchParams(location.search);
const failedAt = Number(params.get('failedAt'));
if (failedAt > 0) {
  const time = new Date(failedAt).toLocaleTimeString('ko-KR');
  const show = () => {
    line.textContent = `아직 연결되지 않았어요(${time})`;
  };
  if (params.get('manual') === '1') {
    button.focus();
    setTimeout(show, ANNOUNCE_MS);
  } else {
    show();
  }
}
