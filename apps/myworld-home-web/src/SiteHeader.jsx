/**
 * @작성자 : zemnnni
 * @파일명 : SiteHeader
 * @작성일 : 2026-12-31
 * @설명 : 홈의 화면들이 함께 쓰는 머리. 로그인했을 때만 더보기에 actions와 로그아웃을 보인다
 */
import React from 'react';
import { AppHeader, ThemeModeControl } from '@myworld/ui-common';

export default function SiteHeader({ session, theme, actions = [] }) {
  return (
    <AppHeader
      logo="W"
      serviceName="Home"
      activeService="home"
      onBrandClick={() => window.location.assign('/')}
      moreChildren={<ThemeModeControl mode={theme.mode} onChange={theme.setMode} />}
      moreActions={session.isLoggedIn ? [...actions, { key: 'logout', label: '로그아웃', onClick: session.logout }] : []}
    />
  );
}
