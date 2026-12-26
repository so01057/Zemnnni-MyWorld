/**
 * @파일명 : load-policy
 * @설명 : 창에 뜬 문서의 응답을 보고 그대로 둘지, 앱의 안내 페이지를 보일지, 로그인 화면으로 보낼지 정한다.
 */
import { parseUrl } from './config.js';
import { isLoginProvider, isSameOrigin } from './navigation.js';

const isWeb = (url) => ['http:', 'https:'].includes(parseUrl(url)?.protocol);

/*
 * navigated(url, status) → 'page' | 'login' | 'offline'. failed(url) 은 응답을 못 받았을 때 부른다.
 * 소셜 로그인 제공자의 4xx 는 그 화면이 까닭을 직접 말하므로 그대로 둔다.
 * 401 은 로그인으로 한 번만 보낸다. 다녀와서도 401 이면 안내를 보여, 로그인 화면과 끝없이 오가지 않는다.
 */
export function createLoadPolicy(target) {
  let sentToLogin = false;
  let offline = false;
  let failedAgain = false;

  const failed = (url) => {
    /* 로그인 화면이 안 뜬 것은 로그인을 다녀온 것이 아니다 */
    if (!isSameOrigin(url, target.origin)) sentToLogin = false;
    failedAgain = offline;
    offline = true;
    return 'offline';
  };

  return {
    failed,
    navigated(url, status) {
      if (!isWeb(url)) return 'page';
      if (status >= 500 || (status >= 400 && !isLoginProvider(url))) {
        if (status !== 401 || sentToLogin) return failed(url);
        sentToLogin = true;
        return 'login';
      }
      offline = false;
      if (isSameOrigin(url, target.origin)) sentToLogin = false;
      return 'page';
    },
    /* 사용자가 "다시 시도"를 눌렀다. 로그인으로 다시 보내도 된다 */
    retried() {
      sentToLogin = false;
    },
    /* 안내를 보인 채 다시 불렀는데 또 실패했는지 */
    failedAgain: () => failedAgain,
  };
}
