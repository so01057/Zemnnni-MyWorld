/**
 * @작성자 : zemnnni
 * @파일명 : MonitoringTab
 * @작성일 : 2026-10-28
 * @설명 : Gateway 모니터링 탭. 서버 상태(ONLINE/OFFLINE)는 실제 헬스체크(5초)이고,
 *        트래픽 지표·필터 로그는 실제 수집이 없어 화면용 시뮬레이션이다(화면에 "시뮬레이션"으로 표시).
 */
import { useEffect, useState } from 'react';
import { AUTH_URL, GATEWAY_URL } from '../../constants.js';

const HEALTH_INTERVAL_MS = 5000;
const SIMULATION_INTERVAL_MS = 3000;

const INITIAL_LOGS = [
  '[SYSTEM] API Gateway Netty Engine initialized on port 8080.',
  '[SYSTEM] WebFlux Reactive context loaded successfully.',
  '[INFO] Route loaded — id: myworld-auth-route, path: /api/v1/auth/**, /api/v1/users/**',
  '[INFO] Route loaded — id: myworld-portfolio-route, path: /api/v1/portfolios/**',
];

const SIMULATED_LOGS = [
  '[SECURE] HeaderSanitizerFilter: Blocked X-User-Id header injection.',
  '[SECURE] HeaderSanitizerFilter: Blocked X-User-Role header injection.',
  '[DECRYPT] JwtAuthorizationFilter: Decoded Base64 payload claims.',
  '[PROPAGATE] JwtAuthorizationFilter: Injected X-User-Id header.',
  `[ROUTING] Forwarded /api/v1/users → ${AUTH_URL}`,
  `[ROUTING] Forwarded /api/v1/portfolios → ${GATEWAY_URL}`,
];

const ROUTES = [
  { id: 'myworld-auth-route', paths: ['/api/v1/auth/**', '/api/v1/users/**'], downstream: AUTH_URL, status: 'ACTIVE', statusColor: 'blue' },
  { id: 'myworld-portfolio-route', paths: ['/api/v1/portfolios/**'], downstream: GATEWAY_URL, status: 'STANDBY', statusColor: 'amber' },
];

const SUCCESS_RATE = 99.98;

export default function MonitoringTab({ adminApi }) {
  const [gatewayOnline, setGatewayOnline] = useState(false);
  const [authOnline, setAuthOnline] = useState(false);
  const [requestCount, setRequestCount] = useState(12480);
  const [responseTime, setResponseTime] = useState(4.2);
  const [logStream, setLogStream] = useState(INITIAL_LOGS);

  useEffect(() => {
    let cancelled = false;
    const checkHealth = async () => {
      const [gateway, auth] = await Promise.all([adminApi.isGatewayUp(), adminApi.isAuthServerUp()]);
      if (cancelled) return;
      setGatewayOnline(gateway);
      setAuthOnline(auth);
    };
    checkHealth();
    const timer = setInterval(checkHealth, HEALTH_INTERVAL_MS);
    return () => { cancelled = true; clearInterval(timer); };
  }, [adminApi]);

  useEffect(() => {
    const timer = setInterval(() => {
      setRequestCount((prev) => prev + Math.floor(Math.random() * 5) + 1);
      setResponseTime(+(3.0 + Math.random() * 2.5).toFixed(1));
      const ts = new Date().toLocaleTimeString();
      const log = SIMULATED_LOGS[Math.floor(Math.random() * SIMULATED_LOGS.length)];
      setLogStream((prev) => [...prev.slice(-30), `[${ts}] ${log}`]);
    }, SIMULATION_INTERVAL_MS);
    return () => clearInterval(timer);
  }, []);

  const servers = [
    { name: 'API Gateway', desc: 'Netty Engine · Port 8080', online: gatewayOnline },
    { name: 'Auth Server', desc: 'Spring Boot Tomcat · Port 8081', online: authOnline },
  ];

  const metrics = [
    { label: '총 요청 수', value: requestCount.toLocaleString(), color: 'blue' },
    { label: '성공률', value: `${SUCCESS_RATE}%`, color: 'green' },
    { label: '평균 지연', value: `${responseTime} ms`, color: 'amber' },
    { label: '활성 필터', value: '2 EA', color: 'purple' },
  ];

  return (
    <div className="gateway-layout">
      <section className="health-grid">
        {servers.map((srv) => (
          <div key={srv.name} className="panel health-panel">
            <div>
              <p className="health-name">{srv.name}</p>
              <p className="health-desc">{srv.desc}</p>
            </div>
            <div className="health-status-row">
              <span className={`health-dot ${srv.online ? 'online' : 'offline'}`} />
              <span className={`health-label ${srv.online ? 'online' : 'offline'}`}>
                {srv.online ? 'ONLINE' : 'OFFLINE'}
              </span>
            </div>
          </div>
        ))}
      </section>

      <div className="panel-grid">
        <div className="col-stack">
          <div className="panel">
            <div className="console-header" style={{ borderBottom: 'none', paddingBottom: 0 }}>
              <h3 className="panel-title" style={{ marginBottom: 0 }}>트래픽</h3>
              <span className="simulated-badge">시뮬레이션</span>
            </div>
            <p className="console-desc">실제 수집 지표가 아닌 화면 예시 값입니다.</p>
            <div className="metrics-grid">
              {metrics.map((m) => (
                <div key={m.label} className="metric-item">
                  <span className="metric-label">{m.label}</span>
                  <p className={`metric-value metric-${m.color}`}>{m.value}</p>
                </div>
              ))}
            </div>
            <div className="latency-bar-wrap">
              <span className="metric-label">Latency Bar</span>
              <div className="latency-track">
                <div className="latency-fill" style={{ width: `${Math.min((responseTime / 10) * 100, 100)}%` }} />
              </div>
            </div>
          </div>

          <div className="panel">
            <h3 className="panel-title">활성 라우트</h3>
            <div className="route-list">
              {ROUTES.map((route) => (
                <div key={route.id} className="route-card">
                  <div className="route-header">
                    <span className={`route-id route-${route.statusColor}`}>{route.id}</span>
                    <span className={`route-badge route-badge-${route.statusColor}`}>{route.status}</span>
                  </div>
                  <p className="route-meta">
                    {route.paths.map((p) => (
                      <code key={p} className="code-chip">{p}</code>
                    ))}
                  </p>
                  <p className="route-downstream">→ <code className="code-chip">{route.downstream}</code></p>
                </div>
              ))}
            </div>
          </div>
        </div>

        <div className="panel console-panel">
          <div className="console-header">
            <h3 className="panel-title" style={{ marginBottom: 0 }}>보안 필터 로그</h3>
            <span className="simulated-badge">시뮬레이션</span>
          </div>
          <p className="console-desc">
            HeaderSanitizerFilter · JwtAuthorizationFilter 로그 예시(실제 게이트웨이 로그가 아님)
          </p>
          <div className="console-log">
            {logStream.map((log, i) => (
              <div key={i} className="log-line">
                <span className="log-arrow">&gt;</span> {log}
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
