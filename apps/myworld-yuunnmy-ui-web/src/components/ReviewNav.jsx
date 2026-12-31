/**
 * @파일명 : ReviewNav
 * @설명 : 리뷰 화면(/reviews/new, /reviews/:id)과 초안 화면(/reviews/:id/drafts/:version)이 함께 쓰는 메뉴(T-40dr).
 *        초안을 고르고 입력 칸으로 옮겨 간다. App이 ReviewWorkspace로 두 화면을 감싸므로 화면이 바뀌어도 메뉴는 그대로 남는다.
 *        무엇을 보일지는 화면이 useReviewNav로 넘긴다(lib/reviewNav.js가 만든 값).
 *        넓은 화면(900px부터)은 왼쪽에 붙는 세로 메뉴, 좁은 화면은 화면이 제목 아래에 둔 NavSlot에 붙는 한 줄이다. 초안이 여럿이면 "초안"을 눌러 펼친다.
 *        입력 칸은 주소의 # 뒤(예: #menus)로 남아 새로 고침과 뒤로 가기에도 그 칸으로 간다(useSections).
 */
import { createContext, useCallback, useContext, useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { ScrollFade, useMediaQuery } from '@myworld/ui-common';
import { foldEntries, panelHeight, peekHeight, pickSection, watchPerson } from '../lib/reviewNav.js';
import { draftPath, reviewPath } from '../lib/review.js';
import { Link } from '../router.jsx';

const WIDE = '(min-width: 900px)';
const NAV_LABEL = '리뷰 메뉴';
const NavContext = createContext({ narrow: false, placed: true, publish: () => {}, setSpot: () => {}, setSlot: () => {}, pickedDraft: { current: false } });

/* 메뉴에 보일 것 { drafts(draftEntries), run(runState), fields(fieldEntries) }을 넘긴다. 아직 모르면 null이고 앞의 것이 남는다 */
export function useReviewNav(nav) {
  const { publish } = useContext(NavContext);
  const key = nav && JSON.stringify(nav);
  useEffect(() => { if (key) publish(JSON.parse(key)); }, [key, publish]);
}

export const useIsNavNarrow = () => useContext(NavContext).narrow;

/* 메뉴에서 초안을 골라 열린 화면이면 준비된 뒤 한 번 제목에 포커스를 준다 */
export function useFocusPicked(ref, ready) {
  const { pickedDraft } = useContext(NavContext);
  useEffect(() => {
    if (!ready || !pickedDraft.current) return;
    pickedDraft.current = false;
    ref.current?.focus();
  }, [ready, pickedDraft, ref]);
}

/* 좁은 화면에서 한 줄 메뉴가 놓일 자리 */
export function NavSlot() {
  const { narrow, setSlot } = useContext(NavContext);
  return narrow ? <div className="review-strip-slot" ref={setSlot} /> : null;
}

/*
 * 입력 칸으로 가기와 지금 보는 칸. titleOf(key)는 그 칸의 제목 요소, onOpen(key)는 접어 둔 칸을 펴는 일.
 * settled가 바뀌면(늦게 온 목록이 위쪽 칸의 높이를 바꿨으면) 그 사이 사람이 스크롤하거나 누르거나 키보드를 쓰지 않았고 포커스가 아직 그 제목에 있을 때만 다시 맞춘다
 */
export function useSections({ location, ready, settled, keys, titleOf, onOpen }) {
  const { setSpot, placed } = useContext(NavContext);
  const live = useRef({});
  live.current = { keys, titleOf, onOpen };
  const kept = useRef({ key: null, y: 0 });
  const look = useCallback(() => {
    const { key, y } = kept.current;
    const near = Math.abs(window.scrollY - y) < window.innerHeight / 3;
    const line = (parseFloat(document.documentElement.style.scrollPaddingTop) || 0) + 48;
    const rects = live.current.keys
      .map((k) => ({ key: k, top: live.current.titleOf(k)?.closest('.card').getBoundingClientRect().top }))
      .filter((r) => r.top !== undefined);
    setSpot(pickSection(rects, { line, kept: near ? key : null }));
  }, [setSpot]);

  const went = useRef(null); /* 마지막으로 옮겨 간 주소 */
  const acted = useRef(false); /* 옮겨 간 뒤 사람이 스크롤하거나 누르거나 키보드를 썼다 */
  useEffect(() => watchPerson(window, () => { acted.current = true; }, () => kept.current.y), []);
  const spot = location.hash.slice(1);
  useEffect(() => {
    const title = ready && placed && spot ? live.current.titleOf(spot) : null;
    if (!title || (went.current === location && (acted.current || document.activeElement !== title))) return undefined;
    const go = () => {
      if (went.current !== location) live.current.onOpen?.(spot);
      went.current = location;
      acted.current = false;
      title.focus({ preventScroll: true });
      title.closest('.card').scrollIntoView({ block: 'start' });
      kept.current = { key: spot, y: window.scrollY };
      look();
    };
    /* 위에 붙는 것들의 높이(scroll-padding)는 메뉴 줄이 놓인 첫 그림에서 정해진다(ResizeObserver는 rAF 뒤에 온다). 그다음 그림에서 옮긴다 */
    let frame = requestAnimationFrame(() => { frame = requestAnimationFrame(go); });
    return () => cancelAnimationFrame(frame);
  }, [location, spot, ready, placed, settled, look]);

  const keyList = keys.join();
  useEffect(() => {
    if (!ready) return undefined;
    let frame = 0;
    const later = () => { frame ||= requestAnimationFrame(() => { frame = 0; look(); }); };
    const onFocus = (e) => {
      const card = e.target.closest?.('.card');
      const key = card && live.current.keys.find((k) => live.current.titleOf(k)?.closest('.card') === card);
      if (!key) return;
      kept.current = { key, y: window.scrollY };
      later();
    };
    later();
    window.addEventListener('scroll', later, { passive: true });
    window.addEventListener('resize', later);
    document.addEventListener('focusin', onFocus);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener('scroll', later);
      window.removeEventListener('resize', later);
      document.removeEventListener('focusin', onFocus);
      setSpot(null);
    };
  }, [ready, keyList, look, setSpot]);
}

/* 줄의 상태 글 하나. 임시저장·예약·발행도 여기에 보인다 */
function NavState({ state }) {
  return state ? <>{' '}<span className={`nav-state nav-state-${state.tone}`}>{state.text}</span></> : null;
}

const fieldPath = (reviewId, key) => `${reviewId ? reviewPath(reviewId) : '/reviews/new'}#${key}`;
const hereIf = (on) => (on ? 'location' : undefined);

/* onGo는 어느 줄로든 옮겨 간 뒤에 부른다. 떠나기 확인에서 멈추면 부르지 않는다 */
function DraftLinks({ nav, reviewId, version, onPicked, onGo }) {
  const [open, setOpen] = useState(false);
  if (!nav.drafts) return null;
  const { shown } = foldEntries(nav.drafts, { open, current: version });
  const { hidden } = foldEntries(nav.drafts, { current: version });
  return (
    <>
      <ul className="nav-list">
        {nav.run && (
          <li><Link to={fieldPath(reviewId, 'drafts')} className="nav-link" onGo={onGo}><span className="nav-label">새 초안</span><NavState state={nav.run} /></Link></li>
        )}
        {shown.map((d) => (
          <li key={d.version}>
            <Link to={draftPath(reviewId, d.version)} className="nav-link" onGo={() => { onPicked(); onGo?.(); }} aria-current={d.version === version ? 'page' : undefined}>
              <span className="nav-label">{d.label}</span><NavState state={d.state} />
              {d.note && <>{' '}<span className="nav-note">{d.note}</span></>}
            </Link>
          </li>
        ))}
      </ul>
      {!nav.run && nav.drafts.length === 0 && <p className="nav-empty">아직 없어요</p>}
      {hidden > 0 && (
        <button type="button" className="btn btn-text btn-small nav-more" aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? '이전 초안 접기' : `이전 초안 ${hidden}개 더 보기`}
        </button>
      )}
    </>
  );
}

function SideNav({ nav, reviewId, version, spot, onPicked }) {
  const id = useId();
  const ref = useRef(null);
  /* 길어서 메뉴 안에서 스크롤할 때 지금 줄이 가려져 있으면 메뉴만 민다 */
  useEffect(() => {
    const item = ref.current.querySelector('[aria-current]');
    if (!item) return;
    const [box, inner] = [ref.current.getBoundingClientRect(), item.getBoundingClientRect()];
    if (inner.top < box.top || inner.bottom > box.bottom) ref.current.scrollTop += inner.top - box.top - (box.height - inner.height) / 2;
  }, [spot, version]);
  return (
    <nav className="review-nav" aria-label={NAV_LABEL} ref={ref}>
      {reviewId && (
        <div className="nav-group">
          <Link to={fieldPath(reviewId, 'drafts')} className="nav-link nav-title" aria-current={hereIf(spot === 'drafts')}>초안</Link>
          <DraftLinks nav={nav} reviewId={reviewId} version={version} onPicked={onPicked} />
        </div>
      )}
      <div className="nav-group">
        <p className="nav-title" id={`${id}-fields`}>입력</p>
        <ul className="nav-list" aria-labelledby={`${id}-fields`}>
          {nav.fields.map((f) => (
            <li key={f.key}>
              <Link to={fieldPath(reviewId, f.key)} className="nav-link" aria-current={hereIf(spot === f.key)}>
                <span className="nav-label">{f.label}{f.count && ` ${f.count}`}</span><NavState state={f.state} />
              </Link>
            </li>
          ))}
        </ul>
      </div>
    </nav>
  );
}

/* 한 줄 메뉴의 "초안". 고를 것이 하나면 그 초안으로 바로 가고, 여럿이면 목록을 펼친다 */
function StripDrafts({ nav, reviewId, version, spot, open, setOpen, panelId, onPicked }) {
  const drafts = nav.drafts ?? [];
  if (drafts.length + (nav.run ? 1 : 0) > 1) {
    return (
      <button type="button" className="strip-link strip-drafts" aria-expanded={open} aria-controls={open ? panelId : undefined}
              aria-current={version || spot === 'drafts' ? 'true' : undefined} onClick={() => setOpen(!open)}>
        <span>초안 {drafts.length}개</span><NavState state={nav.run} />
      </button>
    );
  }
  if (drafts.length === 1) {
    return (
      <Link to={draftPath(reviewId, drafts[0].version)} className="strip-link" onGo={onPicked} aria-current={version ? 'page' : hereIf(spot === 'drafts')}>
        <span>초안</span><NavState state={drafts[0].state} />
      </Link>
    );
  }
  const none = nav.drafts ? { text: '아직 없어요', tone: 'none' } : null;
  return (
    <Link to={fieldPath(reviewId, 'drafts')} className="strip-link" aria-current={hereIf(spot === 'drafts')}>
      <span>초안</span><NavState state={nav.run ?? none} />
    </Link>
  );
}

/* 목록 글줄마다의 가운데 자리(목록 내용의 위에서) */
function lineCenters(panel) {
  const top = panel.getBoundingClientRect().top - panel.scrollTop;
  const range = document.createRange();
  const walker = document.createTreeWalker(panel, NodeFilter.SHOW_TEXT);
  const centers = [];
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    range.selectNodeContents(node);
    for (const rect of range.getClientRects()) centers.push(rect.top + rect.height / 2 - top);
  }
  return centers;
}

/*
 * 펼친 목록의 마지막 줄까지 아래 고정 바 위에서 보이게 한다. 메뉴 줄이 아직 제목 아래에 있으면 머리 아래에 붙을 때까지 화면을 올리고,
 * 목록 높이는 남은 자리만큼으로 한다. 넘치면 글줄 가운데에서 끊는다(peekHeight). 바의 높이는 scroll-padding(lib/scrollPadding.js)에서 읽고, 화면이나 바가 바뀌면 다시 잰다
 */
function useRoomyPanel(ref, open) {
  useLayoutEffect(() => {
    if (!open) return undefined;
    const strip = ref.current;
    const root = document.documentElement;
    const header = document.querySelector('.app-header');
    const panel = strip.querySelector('.strip-panel');
    const fit = () => {
      const height = panelHeight({ top: strip.getBoundingClientRect().bottom, viewport: window.innerHeight, bar: parseFloat(root.style.scrollPaddingBottom) || 0 });
      const at = panel.scrollTop;
      panel.style.maxHeight = `${height}px`;
      const border = panel.offsetHeight - panel.clientHeight;
      const cut = peekHeight({ lines: lineCenters(panel), max: height - border, full: panel.scrollHeight });
      panel.style.maxHeight = `${cut + border}px`;
      panel.scrollTop = at;
    };
    const above = strip.getBoundingClientRect().top - (header?.getBoundingClientRect().bottom ?? 0);
    if (above > 0) window.scrollBy({ top: above, behavior: 'instant' });
    fit();
    const watcher = new MutationObserver(fit);
    watcher.observe(root, { attributes: true, attributeFilter: ['style'] });
    watcher.observe(panel, { childList: true, subtree: true });
    window.addEventListener('resize', fit);
    window.addEventListener('scroll', fit, { passive: true });
    return () => {
      watcher.disconnect();
      window.removeEventListener('resize', fit);
      window.removeEventListener('scroll', fit);
    };
  }, [ref, open]);
}

function StripNav({ nav, reviewId, version, spot, onPicked }) {
  const [open, setOpen] = useState(false);
  const panelId = useId();
  const ref = useRef(null);
  useRoomyPanel(ref, open);
  /* 지금 칸이 옆으로 가려져 있으면 줄만 민다. 화면은 위아래로 움직이지 않는다 */
  useEffect(() => {
    const row = ref.current.querySelector('.strip-row');
    const item = row.querySelector('[aria-current]');
    if (!item) return;
    const [box, inner] = [row.getBoundingClientRect(), item.getBoundingClientRect()];
    if (inner.left < box.left || inner.right > box.right) row.scrollLeft += inner.left - box.left - (box.width - inner.width) / 2;
  }, [spot, version]);
  useEffect(() => {
    if (!open) return undefined;
    const onDown = (e) => { if (!ref.current?.contains(e.target)) setOpen(false); };
    const onKey = (e) => {
      if (e.key !== 'Escape') return;
      setOpen(false);
      ref.current?.querySelector('.strip-drafts')?.focus();
    };
    document.addEventListener('pointerdown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('pointerdown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  }, [open]);
  return (
    <nav className="review-strip" aria-label={NAV_LABEL} ref={ref}>
      <ScrollFade as="ul" className="strip-row">
        {reviewId && (
          <li><StripDrafts nav={nav} reviewId={reviewId} version={version} spot={spot} open={open} setOpen={setOpen} panelId={panelId} onPicked={onPicked} /></li>
        )}
        {nav.fields.map((f) => (
          <li key={f.key}>
            <Link to={fieldPath(reviewId, f.key)} className="strip-link" onGo={() => setOpen(false)} aria-current={hereIf(spot === f.key)}>
              <span>{f.short}{f.count && ` ${f.count}`}</span><NavState state={f.state} />
            </Link>
          </li>
        ))}
      </ScrollFade>
      {open && (
        /* 지금 보는 초안을 누르면 옮길 곳이 없어 onGo가 없다. 목록만 닫는다 */
        <div className="strip-panel" id={panelId} role="group" aria-label="초안 고르기" onClick={(e) => { if (e.target.closest('a[aria-current="page"]')) setOpen(false); }}>
          <DraftLinks nav={nav} reviewId={reviewId} version={version} onPicked={onPicked} onGo={() => setOpen(false)} />
        </div>
      )}
    </nav>
  );
}

/* 위에 붙는 공통 머리의 높이를 --review-nav-top으로 준다. 메뉴가 그 바로 아래에 붙는다 */
function useBelowHeader(ref) {
  useEffect(() => {
    const header = document.querySelector('.app-header');
    if (!header) return undefined;
    const apply = () => ref.current?.style.setProperty('--review-nav-top', `${header.getBoundingClientRect().height}px`);
    const observer = new ResizeObserver(apply);
    observer.observe(header, { box: 'border-box' });
    apply();
    return () => observer.disconnect();
  }, [ref]);
}

export function ReviewWorkspace({ reviewId = null, version = null, children }) {
  const narrow = !useMediaQuery(WIDE);
  const [nav, publish] = useState(null);
  const [spot, setSpot] = useState(null);
  const [slot, setSlot] = useState(null);
  const pickedDraft = useRef(false);
  const ref = useRef(null);
  useBelowHeader(ref);
  /* 메뉴가 화면에 놓였는가. 좁은 화면은 자리(NavSlot)와 보일 것이 모두 있어야 줄이 생긴다 */
  const placed = !narrow || Boolean(nav && slot);
  const context = useMemo(() => ({ narrow, placed, publish, setSpot, setSlot, pickedDraft }), [narrow, placed]);
  const props = { nav, reviewId, version, spot, onPicked: () => { pickedDraft.current = true; } };
  return (
    <NavContext.Provider value={context}>
      <div className="review-area" ref={ref}>
        {!narrow && nav && <SideNav {...props} />}
        {narrow && nav && slot && createPortal(<StripNav {...props} />, slot)}
        <div className="review-body">{children}</div>
      </div>
    </NavContext.Provider>
  );
}
