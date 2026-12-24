/**
 * @파일명 : main
 * @설명 : MyWorld 알림 Windows 앱. 알림 화면 주소를 창에 띄우고, 트레이에 남아 안 읽은 수를 배지·토스트로 알린다.
 *         화면 코드를 담지 않고, 토큰·쿠키를 읽거나 저장하지 않는다(Electron 세션 저장소가 쿠키를 지닌다).
 *         원격 화면에는 Node·IPC 를 주지 않는다: preload 가 없고 contextIsolation·sandbox 를 켠다.
 */
import { app, BrowserWindow, Menu, nativeImage, Notification, screen, session, shell, Tray } from 'electron';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { APP_URL_ENV, resolveAppUrl } from './lib/config.js';
import { appIconPng, badgePng } from './lib/icon.js';
import { externalTarget, isAllowedInApp, isSameOrigin, RETRY_URL } from './lib/navigation.js';
import { toastBody, toastCount } from './lib/toast.js';
import { APP_TITLE, badgeLabel, parseUnreadTitle, trayTooltip } from './lib/unread.js';
import { MIN_SIZE, normalizeWindowState } from './lib/window-state.js';

/* electron-builder 의 appId 와 같아야 설치된 바로 가기와 토스트가 이어진다 */
const APP_ID = 'com.zemnnni.myworld.notify';
const HIDDEN_ARG = '--hidden';
const RETRY_MS = 30_000;
const OFFLINE_PAGE = join(dirname(fileURLToPath(import.meta.url)), 'offline', 'index.html');

const target = resolveAppUrl(process.env[APP_URL_ENV]);
const devTools = !app.isPackaged || process.env.MYWORLD_NOTIFY_DEVTOOLS === '1';

/* 개발 실행은 설치한 앱과 설정·쿠키·실행 잠금을 나눠 쓴다 */
app.setPath('userData', join(app.getPath('appData'), app.isPackaged ? 'myworld-notify-desktop' : 'myworld-notify-desktop-dev'));
app.setAppUserModelId(APP_ID);

const statePath = join(app.getPath('userData'), 'window-state.json');
const settingsPath = join(app.getPath('userData'), 'settings.json');

let win = null;
let tray = null;
let quitting = false;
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

/* 자동 실행은 기본 켬. 끈 적이 있을 때만 꺼져 있다 */
const autoStartWanted = () => readJson(settingsPath)?.autoStart !== false;

/* 개발 실행에서는 electron.exe 가 등록되므로 건드리지 않는다 */
function applyAutoStart(enabled) {
  if (!app.isPackaged) return;
  app.setLoginItemSettings({ openAtLogin: enabled, args: [HIDDEN_ARG] });
}

const image = (png) => nativeImage.createFromBuffer(png);

function showWindow() {
  if (!win) return;
  if (win.isMinimized()) win.restore();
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
  writeJson(statePath, { ...win.getNormalBounds(), maximized: win.isMaximized() });
}

/* 작업 표시줄 배지는 창이 보일 때만 붙는다. 숨겨져 있는 동안은 트레이 아이콘의 빨간 점과 툴팁이 알린다 */
function showUnread() {
  const label = badgeLabel(unread);
  if (tray) {
    tray.setImage(image(appIconPng(32, { dot: Boolean(label) })));
    tray.setToolTip(trayTooltip(unread));
  }
  if (win && !win.isDestroyed() && win.isVisible()) {
    const badge = label ? badgePng(label) : null;
    win.setOverlayIcon(badge ? image(badge) : null, badge ? `안 읽은 알림 ${label}개` : '');
  }
}

function showToast(count) {
  if (!Notification.isSupported()) return;
  if (toast) toast.close();
  toast = new Notification({ title: APP_TITLE, body: toastBody(count) });
  toast.on('click', showWindow);
  toast.show();
}

/* 제목이 바뀔 때마다 부른다. 알림 화면이 아닌 곳(로그인 화면, 안내 페이지)의 제목은 믿지 않는다 */
function onTitle(title) {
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
  if (count > 0) showToast(count);
}

function loadApp() {
  clearTimeout(retryTimer);
  win.loadURL(target.url).catch(() => {});
}

/* 화면을 못 불렀을 때 앱에 든 안내 페이지를 보이고, 연결될 때까지 스스로 다시 불러 본다(Windows 시작 직후에는 네트워크가 늦게 붙는다) */
function showOffline() {
  clearTimeout(retryTimer);
  win.loadFile(OFFLINE_PAGE).catch(() => {});
  retryTimer = setTimeout(loadApp, RETRY_MS);
}

function openOutside(url) {
  const outside = externalTarget(url);
  if (outside) shell.openExternal(outside).catch(() => {});
}

/* 화면이 스스로 가려는 주소: 허용 목록이면 창 안에서, 아니면 막고 http·https 만 기본 브라우저로 */
function guardNavigation(event, url) {
  if (url === RETRY_URL) {
    event.preventDefault();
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
  if (state.maximized) win.maximize();

  win.once('ready-to-show', () => {
    if (!startHidden) win.show();
  });
  /* 닫기(X)는 끄지 않고 트레이로 숨긴다. 끝내기는 트레이 메뉴에 있다 */
  win.on('close', (event) => {
    if (quitting) return;
    event.preventDefault();
    win.hide();
  });
  for (const name of ['resized', 'moved', 'maximize', 'unmaximize']) win.on(name, saveWindowState);
  win.on('show', showUnread);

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
  contents.on('page-title-updated', (_event, title) => onTitle(title));
  contents.on('did-start-navigation', (event) => {
    if (event.isMainFrame && !event.isSameDocument) loadedAt = null;
  });
  contents.on('did-finish-load', () => {
    loadedAt = Date.now();
  });
  contents.on('did-fail-load', (_event, code, _description, url, isMainFrame) => {
    /* -3 은 다른 이동이 끼어들어 그만둔 것이다. 안내 페이지 자신이 안 뜬 것은 다시 부르지 않는다 */
    if (!isMainFrame || code === -3 || url.startsWith('file:')) return;
    showOffline();
  });
  contents.on('did-navigate', (_event, _url, status) => {
    if (status >= 500) showOffline();
  });
  contents.on('render-process-gone', showOffline);
  if (devTools) {
    contents.on('before-input-event', (_event, input) => {
      if (input.type === 'keyDown' && input.key === 'F12') contents.toggleDevTools();
    });
  }

  loadApp();
}

function createTray() {
  tray = new Tray(image(appIconPng(32)));
  tray.setToolTip(APP_TITLE);
  tray.setContextMenu(
    Menu.buildFromTemplate([
      { label: '열기', click: showWindow },
      {
        label: 'Windows 시작 때 자동 실행',
        type: 'checkbox',
        checked: autoStartWanted(),
        enabled: app.isPackaged,
        click: (item) => {
          writeJson(settingsPath, { autoStart: item.checked });
          applyAutoStart(item.checked);
        },
      },
      { type: 'separator' },
      { label: '끝내기', click: quit },
    ]),
  );
  tray.on('click', showWindow);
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
    applyAutoStart(autoStartWanted());
    createTray();
    createWindow(process.argv.includes(HIDDEN_ARG));
  });
}
