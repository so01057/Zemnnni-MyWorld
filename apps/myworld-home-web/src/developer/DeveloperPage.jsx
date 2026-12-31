/**
 * @작성자 : zemnnni
 * @파일명 : DeveloperPage
 * @작성일 : 2026-12-31
 * @설명 : 개발자 센터(/developer). 로그인한 사용자가 개인 API 키를 만들고, 보고, 끊고, 쓰는 법을 본다.
 *        키의 규칙은 docs/reference/open-api.md, 실패를 가리는 규칙은 apiKeys.js에 있다
 */
import React, { useCallback, useEffect, useRef, useState } from 'react';
import { LoginRequired, formatDateTime, redirectToLogin, useAuthSession, useThemePreference } from '@myworld/ui-common';
import { API_URL, AUTH_UI_URL } from '../config.js';
import SiteHeader from '../SiteHeader.jsx';
import CopyBlock from './CopyBlock.jsx';
import CreateKeyDialog from './CreateKeyDialog.jsx';
import RevokeKeyDialog from './RevokeKeyDialog.jsx';
import Warning from './Warning.jsx';
import { API_KEYS_PATH, DEVELOPER_PATH, LOST_ANSWER_TEXT, ignoreHeldEnter, scopeText, sendExample } from './apiKeys.js';
import './developer.css';

export default function DeveloperPage() {
  const session = useAuthSession(API_URL);
  const theme = useThemePreference({ accessToken: session.accessToken, api: session.api });

  useEffect(() => { document.title = '개발자 센터 — myworld'; }, []);

  if (session.checking || !session.isLoggedIn) {
    return (
      <LoginRequired
        checking={session.checking}
        stalled={session.loginStalled}
        unverified={session.loginUnverified}
        onRetry={session.retryLogin}
        onLogin={() => redirectToLogin(AUTH_UI_URL, window.location.origin + DEVELOPER_PATH)}
      />
    );
  }

  return (
    <div className="home-layout">
      <SiteHeader session={session} theme={theme} />
      <main className="home-wrap dev-main">
        <h1 className="dev-title">개발자 센터</h1>
        <p className="dev-lead">내 계정으로 MyWorld API를 부르는 키를 만들어요.</p>
        <ApiKeys api={session.api} />
        <SendGuide />
      </main>
    </div>
  );
}

function ApiKeys({ api }) {
  /* 받기 전에는 null. 다시 읽는 동안에는 앞의 목록을 그대로 둔다 */
  const [data, setData] = useState(null);
  const [failed, setFailed] = useState(false);
  const [creating, setCreating] = useState(false);
  const [revoking, setRevoking] = useState(null);
  const [lost, setLost] = useState(false);
  const [revokedCount, setRevokedCount] = useState(0);
  const titleRef = useRef(null);
  const lastLoad = useRef(0);

  /* 겹친 읽기는 마지막에 떠난 것의 답만 쓴다 */
  const load = useCallback(async () => {
    lastLoad.current += 1;
    const mine = lastLoad.current;
    setFailed(false);
    try {
      const [keys, scopes] = await Promise.all([api.get(API_KEYS_PATH), api.get(`${API_KEYS_PATH}/scopes`)]);
      if (mine === lastLoad.current) setData({ keys, scopes });
    } catch {
      if (mine === lastLoad.current) setFailed(true);
    }
  }, [api]);

  useEffect(() => { load(); }, [load]);

  /* 끊은 줄의 단추는 사라지므로 포커스를 절 제목으로 옮긴다 */
  useEffect(() => { if (revokedCount) titleRef.current.focus(); }, [revokedCount]);

  /* 누른 "다시 시도"는 사라지므로 포커스를 절 제목으로 옮긴다 */
  const retry = () => {
    titleRef.current.focus();
    load();
  };

  const openCreate = () => {
    setLost(false);
    setRevokedCount(0);
    setCreating(true);
  };

  /* 끊기 전에 떠난 읽기의 답이 끊은 키를 되살리지 않게 다시 읽는다 */
  const onRevoked = (id) => {
    setData((now) => ({ ...now, keys: now.keys.filter((k) => k.id !== id) }));
    setRevoking(null);
    setRevokedCount((n) => n + 1);
    load();
  };

  return (
    <section className="dev-section" aria-labelledby="dev-keys-title">
      <div className="dev-section-head">
        <h2 className="dev-section-title" id="dev-keys-title" ref={titleRef} tabIndex={-1}>내 API 키</h2>
        <button type="button" className="dev-btn dev-btn-primary" disabled={!data} onKeyDown={ignoreHeldEnter} onClick={openCreate}>새 키 만들기</button>
      </div>
      {lost && <Warning role="alert">{LOST_ANSWER_TEXT}</Warning>}
      <p className="dev-hint" role="status">{revokedCount > 0 ? '키를 끊었어요.' : ''}</p>
      {failed && (
        <div role="alert" className="dev-state">
          <Warning>키 목록을 불러오지 못했어요.</Warning>
          <button type="button" className="dev-btn" onClick={retry}>다시 시도</button>
        </div>
      )}
      {!data && !failed && <p className="dev-state">키를 불러오는 중…</p>}
      {data?.keys.length === 0 && <p className="dev-state">아직 만든 키가 없어요.</p>}
      {data?.keys.length > 0 && (
        <ul className="dev-keys">
          {data.keys.map((k) => (
            <li key={k.id} className="dev-key">
              <div className="dev-key-head">
                <h3 className="dev-key-name">{k.name}</h3>
                <button type="button" className="dev-btn dev-btn-revoke" aria-label={`${k.name} 끊기`} onClick={() => setRevoking(k)}>끊기</button>
              </div>
              <dl className="dev-key-facts">
                <Fact name="키"><code className="dev-mono">{k.keyPrefix}…</code></Fact>
                <Fact name="할 수 있는 일">{k.scopes.map((s) => scopeText(data.scopes, s)).join(', ')}</Fact>
                <Fact name="만든 날">{formatDateTime(k.createDt).slice(0, 10)}</Fact>
                <Fact name="마지막으로 쓴 때">{formatDateTime(k.lastUsedDt) || '아직 안 씀'}</Fact>
              </dl>
            </li>
          ))}
        </ul>
      )}
      {creating && (
        <CreateKeyDialog
          api={api}
          scopes={data.scopes}
          onClose={() => setCreating(false)}
          onCreatedClose={() => { setCreating(false); load(); }}
          onLost={() => { setCreating(false); setLost(true); load(); }}
        />
      )}
      {revoking && <RevokeKeyDialog api={api} apiKey={revoking} onClose={() => setRevoking(null)} onRevoked={onRevoked} />}
    </section>
  );
}

function Fact({ name, children }) {
  return (
    <div>
      <dt>{name}</dt>
      <dd>{children}</dd>
    </div>
  );
}

function SendGuide() {
  return (
    <section className="dev-section" aria-labelledby="dev-guide-title">
      <h2 className="dev-section-title" id="dev-guide-title">쓰는 법</h2>
      <h3 className="dev-subtitle">알림 보내기</h3>
      <p className="dev-text">내 알림의 &quot;시스템&quot; 방으로 알림을 보내요. <code className="dev-mono">&lt;키&gt;</code> 자리에 만든 키를 넣으세요.</p>
      <CopyBlock text={sendExample(API_URL, '<키>')} label="예시 복사" />
      <dl className="dev-params">
        <Fact name={<code>title</code>}>제목. 꼭 적어요. 200자까지.</Fact>
        <Fact name={<code>body</code>}>본문. 1000자까지이고 줄을 바꿀 수 있어요.</Fact>
        <Fact name={<code>level</code>}><code>info</code> 또는 <code>important</code>. 적지 않으면 <code>info</code>예요.</Fact>
        <Fact name={<code>dedupeKey</code>}>같은 일을 가리키는 값. 같은 값으로 다시 보내면 알림이 또 생기지 않아요. 100자까지.</Fact>
      </dl>
      <ul className="dev-notes">
        <li>키 하나로 1분에 60번까지 보낼 수 있어요.</li>
        <li>비밀번호나 인증 코드는 알림에 넣지 마세요.</li>
        <li>키가 새면 바로 끊으세요.</li>
      </ul>
    </section>
  );
}
