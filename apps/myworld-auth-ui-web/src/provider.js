/**
 * @파일명 : provider
 * @설명 : OAuth 확인·가입 화면 아바타가 제공자(pendingInfo.provider)에 따라 고를 값.
 *        GOOGLE·KAKAO는 제공자 로고를 그 브랜드 바탕 위에 올리고,
 *        모르는 값이면 기본 파랑 원(.auth-avatar)에 제공자 이름 첫 글자를 흰 글자로 쓴다.
 */
const AVATAR_CLASS = { GOOGLE: 'auth-avatar auth-avatar--google', KAKAO: 'auth-avatar auth-avatar--kakao' };

export const hasProviderLogo = (provider) => typeof provider === 'string' && Object.hasOwn(AVATAR_CLASS, provider);

export const avatarClassOf = (provider) => (hasProviderLogo(provider) ? AVATAR_CLASS[provider] : 'auth-avatar');

export const avatarInitialOf = (provider) => (typeof provider === 'string' && provider.trim() ? provider.trim()[0].toUpperCase() : '?');
