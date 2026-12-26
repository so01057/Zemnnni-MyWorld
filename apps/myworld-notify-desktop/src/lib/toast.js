/**
 * @파일명 : toast
 * @설명 : 새 알림 토스트를 띄울지, 첫 닫기 안내를 보일지 정한다.
 */
/* 화면이 뜬 뒤 이만큼은 토스트를 띄우지 않는다. 화면은 처음에 0 을 보였다가 서버에서 받은 수로 바꾸는데, 제목만으로는 둘을 가를 수 없다 */
export const SETTLE_MS = 10_000;

/*
 * 토스트에 적을 새 알림 수. 0 이면 띄우지 않는다.
 * 띄우는 때: 안 읽은 수가 늘었고, 창이 보이지 않거나 포커스가 없을 때.
 * 띄우지 않는 때: 앞의 수를 모를 때(앱 시작 직후, 로그인 화면에서 돌아온 직후), 화면이 뜬 지 settleMs 가 안 됐을 때.
 */
export function toastCount({ previous, next, visible, focused, msSinceLoad, settleMs = SETTLE_MS }) {
  if (!Number.isInteger(previous) || !Number.isInteger(next) || next <= previous) return 0;
  if (!Number.isFinite(msSinceLoad) || msSinceLoad < settleMs) return 0;
  if (visible && focused) return 0;
  return next - previous;
}

export const toastBody = (count) => `새 알림 ${count}개`;

/* 창을 처음 닫을 때 한 번만 보이는 안내. 봤다는 표시는 settings.json 의 trayNoticeShown 이다 */
export const TRAY_NOTICE = {
  title: 'myworld 알림은 트레이에서 계속 실행돼요',
  body: '끝내려면 트레이 아이콘을 오른쪽 클릭하고 "끝내기"를 눌러 주세요.',
};

export const needsTrayNotice = (settings) => settings?.trayNoticeShown !== true;
