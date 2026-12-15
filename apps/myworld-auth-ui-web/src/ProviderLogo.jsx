/**
 * @파일명 : ProviderLogo
 * @설명 : Google·카카오 로고 SVG와 OAuth 확인·가입 화면 아바타. 로그인 버튼과 아바타가 같은 로고를 쓴다.
 */
import { avatarClassOf, avatarInitialOf, hasProviderLogo } from './provider.js';

export function GoogleLogo({ size = 18 }) {
  return (
    <svg width={size} height={size} viewBox="0 0 18 18" fill="none" aria-hidden="true"><path d="M17.64 9.2c0-.637-.057-1.251-.164-1.84H9v3.481h4.844c-.209 1.125-.843 2.078-1.796 2.717v2.258h2.908C16.658 14.015 17.64 11.707 17.64 9.2z" fill="#4285F4"/><path d="M9 18c2.43 0 4.467-.806 5.956-2.184l-2.908-2.258c-.806.54-1.837.86-3.048.86-2.344 0-4.328-1.584-5.036-3.711H.957v2.332A8.997 8.997 0 009 18z" fill="#34A853"/><path d="M3.964 10.707A5.41 5.41 0 013.682 9c0-.593.102-1.17.282-1.707V4.961H.957A8.996 8.996 0 000 9c0 1.452.348 2.827.957 4.039l3.007-2.332z" fill="#FBBC05"/><path d="M9 3.58c1.321 0 2.508.454 3.44 1.345l2.582-2.58C13.463.891 11.426 0 9 0A8.997 8.997 0 00.957 4.961L3.964 7.293C4.672 5.163 6.656 3.58 9 3.58z" fill="#EA4335"/></svg>
  );
}

export function KakaoLogo({ size = 18 }) {
  return (
    <svg width={size} height={Math.round(size * 17 / 18)} viewBox="0 0 18 17" fill="none" aria-hidden="true"><path fillRule="evenodd" clipRule="evenodd" d="M9 0C4.029 0 0 3.073 0 6.864c0 2.427 1.607 4.557 4.032 5.777L3.01 16.47a.265.265 0 00.386.288L8.13 13.7c.287.02.578.03.87.03 4.971 0 9-3.073 9-6.866C18 3.073 13.971 0 9 0z" fill="#191919"/></svg>
  );
}

const LOGO = { GOOGLE: GoogleLogo, KAKAO: KakaoLogo };

export function ProviderAvatar({ provider }) {
  const Logo = hasProviderLogo(provider) ? LOGO[provider] : null;
  return (
    <div className={avatarClassOf(provider)}>
      {Logo ? <Logo size={26} /> : avatarInitialOf(provider)}
    </div>
  );
}
