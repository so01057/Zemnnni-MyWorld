/**
 * @작성자 : zemnnni
 * @파일명 : pushSubscription
 * @작성일 : 2026-12-26
 * @설명 : 브라우저 푸시 구독과 서버 등록을 맞춘다. 둘 다 있을 때만 켜진 것이다. pushManager와 api를 받아 쓰므로 node:test로 확인한다.
 */
export const PUSH_UNSUPPORTED_MESSAGE = '이 브라우저는 알림을 받을 수 없어요. Chrome, Edge, Firefox, Safari에서 켜 주세요.';
export const PUSH_FAILED_MESSAGE = '알림을 켜지 못했어요. 잠시 뒤 다시 시도해 주세요.';

/* 해제가 실패해도 화면은 꺼짐으로 둔다. 남은 구독은 다음에 켤 때 다시 해제하고 새로 구독한다 */
async function drop(subscription) {
  try {
    await subscription?.unsubscribe();
  } catch (e) {
    console.warn('[pushSubscription] 브라우저 구독을 해제하지 못했다', e?.name);
  }
}

/* 화면을 열 때 켜져 있는지. 서버 목록을 읽지 못하면 브라우저 값만 본다 */
export async function isPushOn({ pushManager, api }) {
  const subscription = await pushManager.getSubscription();
  if (!subscription) return false;
  let registered;
  try {
    registered = await api('/push/subscriptions');
  } catch {
    return true;
  }
  return !Array.isArray(registered) || registered.some((r) => r.endpoint === subscription.endpoint);
}

/*
 * 켜기. 서버 등록까지 끝나면 { on: true }, 아니면 브라우저 구독을 해제하고 { on: false, message }.
 * 400은 서버가 받지 않는 푸시 서비스(지원하지 않는 브라우저)다.
 */
export async function turnOnPush({ pushManager, api, publicKey }) {
  let subscription = null;
  let registering = false;
  try {
    await drop(await pushManager.getSubscription());
    subscription = await pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: publicKey });
    const { endpoint, keys } = subscription.toJSON();
    registering = true;
    await api('/push/subscribe', { method: 'POST', body: JSON.stringify({ endpoint, p256dh: keys.p256dh, auth: keys.auth }) });
    return { on: true };
  } catch (e) {
    await drop(subscription);
    return { on: false, message: registering && e?.status === 400 ? PUSH_UNSUPPORTED_MESSAGE : PUSH_FAILED_MESSAGE };
  }
}
