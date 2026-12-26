/**
 * @파일명 : main
 * @설명 : myworld 알림 Windows 앱. 알림 화면 주소를 창에 띄우고, 트레이에 남아 안 읽은 수를 배지·토스트로 알린다.
 *         화면 코드를 담지 않고, 토큰·쿠키를 읽거나 저장하지 않는다(Electron 세션 저장소가 쿠키를 지닌다).
 *         원격 화면에는 Node·IPC 를 주지 않는다: preload 가 없고 contextIsolation·sandbox 를 켠다.
 */
import { app, BrowserWindow, Menu, nativeImage, Notification, screen, session, shell, Tray } from 'electron';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { isAutoStartOn, shouldRegisterAutoStart } from './lib/auto-start.js';
import { APP_ID, APP_URL_ENV, DATA_DIR, loginUrl, resolveAppUrl } from './lib/config.js';
import { appIconPng, BADGE_SIZE, badgePng } from './lib/icon.js';
import { createLoadPolicy } from './lib/load-policy.js';
import { externalTarget, isAllowedInApp, isSameOrigin, RETRY_URL } from './lib/navigation.js';
import { watchTitle } from './lib/title-watch.js';
import { needsTrayNotice, toastBody, toastCount, TRAY_NOTICE } from './lib/toast.js';
import { APP_TITLE, badgeLabel, parseUnreadTitle, trayTooltip } from './lib/unread.js';
import { MIN_SIZE, normalizeWindowState } from './lib/window-state.js';

const HIDDEN_ARG = '--hidden';
const RETRY_MS = 30_000;
/* 저장된 응답(410, 301 등)을 쓰지 않고 서버에 다시 묻는다. 화면의 서비스 워커가 다시 보내는 요청에도 이 헤더가 남는다 */
const FRESH = { extraHeaders: 'Cache-Control: no-cache' };
const OFFLINE_PAGE = join(dirname(fileURLToPath(import.meta.url)), 'offline', 'index.html');

const target = resolveAppUrl(process.env[APP_URL_ENV]);
const loadPolicy = createLoadPolicy(target);
const devTools = !app.isPackaged || process.env.MYWORLD_NOTIFY_DEVTOOLS === '1';

/* 개발 실행은 설치한 앱과 설정·쿠키·실행 잠금을 나눠 쓴다 */
app.setPath('userData', join(app.getPath('appData'), app.isPackaged ? DATA_DIR : `${DATA_DIR}-dev`));
app.setAppUserModelId(APP_ID);

const statePath = join(app.getPath('userData'), 'window-state.json');
const settingsPath = join(app.getPath('userData'), 'settings.json');

let win = null;
let tray = null;
let trayMenu = null;
let quitting = false;
let maximizeOnShow = false;
let unread = null;
let loadedAt = null;
let retryTimer = null;
let toast = null;

function readJson(path) {
  try {
    return JSON.parse(readFileSync(path, 'utf8'));
  } catch {
    return null;
  }
}

function writeJson(path, value) {
  try {
    mkdirSync(dirname(path), { recursive: true });
    writeFileSync(path, JSON.stringify(value));
  } catch (error) {
    console.error(`[main] 설정을 저장하지 못했다: ${path}`, error);
  }
}

/* 다른 설정은 그대로 두고 준 것만 바꾼다 */
function saveSettings(patch) {
  writeJson(settingsPath, { ...readJson(settingsPath), ...patch });
}

/* Windows 에 있는 이 앱의 자동 실행 등록. 작업 관리자에서 끈 것도 enabled: false 로 들어 있다 */
const autoStartItem = () => app.getLoginItemSettings().launchItems?.find((item) => item.name === APP_ID && item.scope === 'user');

/* 개발 실행에서는 electron.exe 가 등록되므로 건드리지 않는다 */
function setAutoStart(enabled) {
  if (!app.isPackaged) return;
  saveSettings({ autoStart: enabled });
  app.setLoginItemSettings({ openAtLogin: enabled, args: [HIDDEN_ARG] });
}

const image = (png) => nativeImage.createFromBuffer(png);

function showWindow() {
  if (!win) return;
  if (win.isMinimized()) win.restore();
  /* maximize() 는 숨긴 창을 보이게 하므로 처음 보일 때까지 미룬다 */
  if (maximizeOnShow) {
    maximizeOnShow = false;
    win.maximize();
  }
  win.show();
  win.focus();
}

function quit() {
  quitting = true;
  app.quit();
}

/*
 * 사용자가 창을 옮기거나 크기를 바꿨을 때만 부른다. 닫을 때마다 저장하면 배율이 100%가 아닌 모니터에서
 * 읽은 크기가 준 크기와 1~2px 어긋나, 켤 때마다 창이 조금씩 커진다.
 */
function saveWindowState() {
  if (!win || win.isDestroyed()) return;
  writeJson(statePath, { ...win.getNormalBounds(), maximized: maximizeOnShow || win.isMaximized() });
}

/* 작업 표시줄 배지는 창이 보일 때만 붙는다. 숨겨져 있는 동안은 트레이 아이콘의 빨간 점과 툴팁이 알린다 */
function showUnread() {
  const label = badgeLabel(unread);
  if (tray) {
    tray.setImage(image(appIconPng(32, { dot: Boolean(label) })));
    tray.setToolTip(trayTooltip(unread));
  }
  if (win && !win.isDestroyed() && win.isVisible()) {
    const { scaleFactor } = screen.getDisplayMatching(win.getBounds());
    const badge = label ? badgePng(label, Math.round(BADGE_SIZE * scaleFactor)) : null;
    win.setOverlayIcon(badge ? image(badge) : null, badge ? `안 읽은 알림 ${label}개` : '');
  }
}

function showToast({ title, body, onShow = () => {} }) {
  if (!Notification.isSupported()) return;
  if (toast) toast.close();
  toast = new Notification({ title, body });
  toast.on('click', showWindow);
  toast.on('show', onShow);
  toast.show();
}

/* 창을 닫아도 앱이 남는다는 것을 처음 한 번만 알린다. Windows 가 토스트를 띄웠을 때만 봤다고 적는다 */
function showTrayNotice() {
  if (!needsTrayNotice(readJson(settingsPath))) return;
  showToast({ ...TRAY_NOTICE, onShow: () => saveSettings({ trayNoticeShown: true }) });
}

/* 문서 제목이 바뀔 때마다 부른다. 알림 화면이 아닌 곳(로그인 화면, 안내 페이지)의 제목은 믿지 않는다 */
function onTitle(title) {
  win.setTitle(title || APP_TITLE);
  const next = isSameOrigin(win.webContents.getURL(), target.origin) ? parseUnreadTitle(title) : null;
  const count = toastCount({
    previous: unread,
    next,
    visible: win.isVisible() && !win.isMinimized(),
    focused: win.isFocused(),
    msSinceLoad: loadedAt === null ? 0 : Date.now() - loadedAt,
  });
  unread = next;
  showUnread();
  if (count > 0) showToast({ title: APP_TITLE, body: toastBody(count) });
}

/*
 * 서버가 연결만 받고 답하지 않으면 실패가 오지 않는다. 그동안 "다시 시도하는 중…"이나 서버가 보낸 401 글에 멈춰 있지 않게
 * RETRY_MS 만 기다린다. 문서가 뜨면 onNavigated 가 제한을 푼다.
 */
function loadPage(url) {
  clearTimeout(retryTimer);
  win.loadURL(url, FRESH).catch(() => {});
  retryTimer = setTimeout(() => failLoad(url), RETRY_MS);
}

const loadApp = () => loadPage(target.url);

/* 화면을 못 불렀을 때 앱에 든 안내 페이지를 보이고, 연결될 때까지 스스로 다시 불러 본다(Windows 시작 직후에는 네트워크가 늦게 붙는다) */
function showOffline() {
  clearTimeout(retryTimer);
  win.loadFile(OFFLINE_PAGE, { query: loadPolicy.offlineQuery(Date.now()) }).catch(() => {});
  retryTimer = setTimeout(loadApp, RETRY_MS);
}

function failLoad(url) {
  loadPolicy.failed(url);
  showOffline();
}

/* 문서가 떴다. 오류 응답이면 서버가 보낸 글 대신 안내나 로그인 화면을 보인다 */
function onNavigated(url, status) {
  if (url.startsWith('file:')) return;
  clearTimeout(retryTimer);
  const next = loadPolicy.navigated(url, status);
  if (next === 'offline') showOffline();
  if (next === 'login') loadPage(loginUrl(target));
}

function openOutside(url) {
  const outside = externalTarget(url);
  if (outside) shell.openExternal(outside).catch(() => {});
}

/* 화면이 스스로 가려는 주소: 허용 목록이면 창 안에서, 아니면 막고 http·https 만 기본 브라우저로 */
function guardNavigation(event, url) {
  if (url === RETRY_URL) {
    event.preventDefault();
    loadPolicy.retried();
    loadApp();
    return;
  }
  if (isAllowedInApp(url, target)) return;
  event.preventDefault();
  openOutside(url);
}

/* 권한은 알림 화면 자신이 요청한 알림만 허용하고, 내려받기는 받지 않는다 */
function lockSession() {
  const ses = session.defaultSession;
  ses.setPermissionRequestHandler((_contents, permission, callback, details) => {
    callback(permission === 'notifications' && isSameOrigin(details.requestingUrl, target.origin));
  });
  ses.setPermissionCheckHandler((_contents, permission, origin) => permission === 'notifications' && isSameOrigin(origin, target.origin));
  ses.on('will-download', (event) => event.preventDefault());
}

function createWindow(startHidden) {
  const state = normalizeWindowState(readJson(statePath), screen.getAllDisplays().map((display) => display.workArea));
  win = new BrowserWindow({
    width: state.width,
    height: state.height,
    x: state.x,
    y: state.y,
    minWidth: MIN_SIZE.width,
    minHeight: MIN_SIZE.height,
    show: false,
    title: APP_TITLE,
    icon: image(appIconPng(256)),
    webPreferences: {
      contextIsolation: true,
      sandbox: true,
      nodeIntegration: false,
      webviewTag: false,
      devTools,
    },
  });
  /* 배율이 다른 모니터에 만들면 생성자에 준 크기가 어긋난다. 만든 뒤 한 번 더 맞춘다 */
  if (Number.isInteger(state.x)) win.setBounds({ x: state.x, y: state.y, width: state.width, height: state.height });
  maximizeOnShow = state.maximized;

  win.once('ready-to-show', () => {
    if (!startHidden) showWindow();
  });
  /* 닫기(X)는 끄지 않고 트레이로 숨긴다. 끝내기는 트레이 메뉴에 있다 */
  win.on('close', (event) => {
    if (quitting) return;
    event.preventDefault();
    win.hide();
    showTrayNotice();
  });
  for (const name of ['resized', 'moved', 'maximize', 'unmaximize']) win.on(name, saveWindowState);
  /* 배율이 다른 모니터로 옮기면 배지를 그 크기로 다시 그린다 */
  for (const name of ['show', 'moved']) win.on(name, showUnread);
  /* 창 제목도 onTitle 이 넣는다. 기본 동작은 뒤로 갈 때 옛 제목을 넣는다 */
  win.on('page-title-updated', (event) => event.preventDefault());

  const contents = win.webContents;
  contents.setWindowOpenHandler(({ url }) => {
    openOutside(url);
    return { action: 'deny' };
  });
  contents.on('will-navigate', (event, url) => guardNavigation(event, event.url ?? url));
  contents.on('will-redirect', (event, url) => {
    if (event.isMainFrame !== false) guardNavigation(event, event.url ?? url);
  });
  contents.on('will-attach-webview', (event) => event.preventDefault());
  watchTitle(contents, onTitle);
  contents.on('did-start-navigation', (event) => {
    if (event.isMainFrame && !event.isSameDocument) loadedAt = null;
  });
  contents.on('did-finish-load', () => {
    loadedAt = Date.now();
  });
  contents.on('did-fail-load', (_event, code, _description, url, isMainFrame) => {
    /* -3 은 다른 이동이 끼어들어 그만둔 것이다. 안내 페이지 자신이 안 뜬 것은 다시 부르지 않는다 */
    if (!isMainFrame || code === -3 || url.startsWith('file:')) return;
    failLoad(url);
  });
  contents.on('did-navigate', (_event, url, status) => onNavigated(url, status));
  /* 안내 페이지는 단추에 초점이 있는지를 자기 주소의 # 뒤에 적는다(offline.js) */
  contents.on('did-navigate-in-page', (_event, url, isMainFrame) => {
    if (isMainFrame && url.startsWith('file:')) loadPolicy.retryFocused(url.endsWith('#retry'));
  });
  contents.on('render-process-gone', () => failLoad(contents.getURL()));
  if (devTools) {
    contents.on('before-input-event', (_event, input) => {
      if (input.type === 'keyDown' && input.key === 'F12') contents.toggleDevTools();
    });
  }

  loadApp();
}

/*
 * 메뉴는 열 때마다 새로 만든다. 앱이 켜져 있는 동안 Windows 에서 끄고 켠 것도 체크에 보인다.
 * 열리는 중에 체크를 고치면 처음 한 번은 화면 읽기 프로그램에 옛 상태가 전해진다.
 */
function openTrayMenu() {
  trayMenu = Menu.buildFromTemplate([
    { label: '열기', click: showWindow },
    {
      label: 'Windows 시작 때 자동 실행',
      type: 'checkbox',
      checked: isAutoStartOn(autoStartItem()),
      enabled: app.isPackaged,
      click: (item) => setAutoStart(item.checked),
    },
    { type: 'separator' },
    { label: '끝내기', click: quit },
  ]);
  tray.popUpContextMenu(trayMenu);
}

function createTray() {
  tray = new Tray(image(appIconPng(32)));
  tray.setToolTip(APP_TITLE);
  tray.on('click', showWindow);
  tray.on('right-click', openTrayMenu);
}

/* 한 번에 하나만 실행한다. 두 번째 실행은 있던 창을 앞으로 가져오고 끝난다 */
if (!app.requestSingleInstanceLock()) {
  app.quit();
} else {
  app.on('second-instance', showWindow);
  app.on('before-quit', () => {
    quitting = true;
  });
  /* 창을 숨겨도 앱은 트레이에 남는다 */
  app.on('window-all-closed', () => {});
  app.whenReady().then(() => {
    Menu.setApplicationMenu(null);
    lockSession();
    if (shouldRegisterAutoStart(readJson(settingsPath)?.autoStart, autoStartItem())) setAutoStart(true);
    createTray();
    createWindow(process.argv.includes(HIDDEN_ARG));
  });
}
