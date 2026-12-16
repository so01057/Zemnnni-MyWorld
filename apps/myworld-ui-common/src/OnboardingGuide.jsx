import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { readViewport, TOOLTIP_HEIGHT_ESTIMATE, tooltipPosition } from './onboardingPosition.js';
import './onboarding.css';

function HelpIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <circle cx="12" cy="12" r="10" />
      <path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3" />
      <line x1="12" y1="17" x2="12.01" y2="17" />
    </svg>
  );
}

const PADDING = 8; /* 하이라이트 테두리와 대상 요소 사이 여백 */

function getTargetRect(selector) {
  const el = document.querySelector(selector);
  if (!el) return null;
  const r = el.getBoundingClientRect();
  return { top: r.top - PADDING, left: r.left - PADDING, width: r.width + PADDING * 2, height: r.height + PADDING * 2 };
}

/**
 * myworld 공통 온보딩 가이드(인터랙티브 스포트라이트 투어).
 *
 * 어떤 서비스든 화면 요소를 순서대로 짚어가며 설명하는 용도로 재사용 가능.
 *
 * Props:
 *   steps — [{ selector, title, description, openSelector? }] 배열. selector는 querySelector에
 *           그대로 쓰이므로 `[data-tour="..."]` 형태의 전용 속성을 대상 요소에 붙여서 사용하는 것을
 *           권장(className 등 스타일용 선택자에 의존하면 나중에 스타일 변경 시 투어가 깨짐).
 *           대상 요소가 "더보기"/드롭다운처럼 접혀있어 처음엔 DOM에 없는 경우, openSelector에
 *           그 메뉴를 여는 트리거 버튼의 selector를 주면 이 단계에 도달했을 때 자동으로 클릭해서
 *           열어준 뒤 대상을 찾는다(openSelector 없이 대상이 없으면 그냥 건너뜀).
 *   className — 트리거 버튼에 추가할 클래스 (헤더 등 배치 위치에 맞춰 스타일링할 때 사용)
 *
 * 사용 예:
 *   <OnboardingGuide steps={[
 *     { selector: '[data-tour="new-event"]', title: '새 일정 만들기', description: '여기를 눌러 일정을 추가하세요.' },
 *   ]} />
 */
export default function OnboardingGuide({ steps, className = '' }) {
  const [stepIndex, setStepIndex] = useState(-1);
  const [rect, setRect] = useState(null);
  const [tooltipHeight, setTooltipHeight] = useState(TOOLTIP_HEIGHT_ESTIMATE);
  const tooltipRef = useRef(null);
  const isOpen = stepIndex >= 0 && stepIndex < steps.length;

  const measure = useCallback(() => {
    if (!isOpen) return;
    setRect(getTargetRect(steps[stepIndex].selector));
  }, [isOpen, stepIndex, steps]);

  /* 대상 요소가 없는 단계는 자동으로 건너뜀(빈 상태의 신규 사용자도 안전하게 투어 진행) —
     단, openSelector가 있으면 건너뛰기 전에 먼저 그 트리거를 클릭해 메뉴를 열고 다시 찾아본다
     ("더보기"/드롭다운 안에 있는 항목은 평소엔 DOM에 없어서 그냥 두면 항상 스킵되던 문제).
     제목/설명(stepIndex 기준)과 하이라이트 위치(rect)가 같은 타이밍에 갱신되도록,
     스크롤 전에 즉시 한 번 측정해서 세팅하고(텍스트와 위치가 항상 같이 바뀜),
     스크롤이 끝난 뒤 한 번 더 측정해서 위치만 부드럽게 보정한다. */
  useEffect(() => {
    if (!isOpen) return;
    const step = steps[stepIndex];

    const settle = (el) => {
      setRect(getTargetRect(step.selector));
      el.scrollIntoView({ block: 'center', behavior: 'smooth' });
    };

    const el = document.querySelector(step.selector);
    if (el) {
      settle(el);
      const t = setTimeout(measure, 260); /* 스크롤 애니메이션 이후 위치 보정 */
      return () => clearTimeout(t);
    }

    if (step.openSelector) {
      const trigger = document.querySelector(step.openSelector);
      trigger?.click();
      /* 메뉴가 열리며 리렌더될 시간을 준 뒤 다시 찾는다 - 그래도 없으면 그냥 건너뜀 */
      const t = setTimeout(() => {
        const opened = document.querySelector(step.selector);
        if (!opened) {
          setStepIndex((i) => (i + 1 < steps.length ? i + 1 : -1));
          return;
        }
        settle(opened);
      }, 80);
      return () => clearTimeout(t);
    }

    setStepIndex((i) => (i + 1 < steps.length ? i + 1 : -1));
  }, [isOpen, stepIndex, steps, measure]);

  useEffect(() => {
    if (!isOpen) return;
    const vv = window.visualViewport;
    window.addEventListener('resize', measure);
    window.addEventListener('scroll', measure, true);
    vv?.addEventListener('resize', measure);
    vv?.addEventListener('scroll', measure);
    return () => {
      window.removeEventListener('resize', measure);
      window.removeEventListener('scroll', measure, true);
      vv?.removeEventListener('resize', measure);
      vv?.removeEventListener('scroll', measure);
    };
  }, [isOpen, measure]);

  useEffect(() => {
    if (!isOpen) return;
    const onKey = (e) => {
      if (e.key === 'Escape') setStepIndex(-1);
      if (e.key === 'ArrowRight') goNext();
      if (e.key === 'ArrowLeft') goPrev();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isOpen, stepIndex]);

  const start = () => setStepIndex(0);
  const close = () => setStepIndex(-1);
  const goNext = () => setStepIndex((i) => (i + 1 < steps.length ? i + 1 : -1));
  const goPrev = () => setStepIndex((i) => Math.max(0, i - 1));

  const step = isOpen ? steps[stepIndex] : null;

  /* 그린 말풍선의 실제 높이로 위치를 다시 잡는다(좁은 화면에서는 글이 줄바꿈되어 추정치보다 커진다) */
  useLayoutEffect(() => {
    const h = tooltipRef.current?.offsetHeight;
    if (h && h !== tooltipHeight) setTooltipHeight(h);
  });

  /* 말풍선 위치: 대상 아래쪽 우선, 공간이 부족하면 위쪽으로. 폭과 자리를 화면(visualViewport) 좌우·위아래 여백 12px 안으로
     자른다(onboardingPosition.js). 대상이 화면 대부분을 차지하거나 화면 오른쪽 끝에 있어도 말풍선이 화면 밖으로 나가지 않는다 */
  const tooltipStyle = rect
    ? tooltipPosition(rect, readViewport(window), tooltipHeight)
    : { top: '50%', left: '50%', transform: 'translate(-50%, -50%)' };

  return (
    <>
      <button type="button" className={`myworld-onboarding-trigger ${className}`.trim()} onClick={start} aria-label="온보딩 가이드">
        <HelpIcon />
      </button>

      {isOpen && rect && createPortal(
        <div className="myworld-onboarding-overlay" onClick={close}>
          <div className="myworld-onboarding-spotlight" style={{ top: rect.top, left: rect.left, width: rect.width, height: rect.height }} />
          <div className="myworld-onboarding-tooltip" ref={tooltipRef} style={tooltipStyle} onClick={(e) => e.stopPropagation()}>
            <p className="myworld-onboarding-progress">{stepIndex + 1} / {steps.length}</p>
            <p className="myworld-onboarding-title">{step.title}</p>
            <p className="myworld-onboarding-desc">{step.description}</p>
            <div className="myworld-onboarding-actions">
              <button type="button" className="myworld-onboarding-skip" onClick={close}>건너뛰기</button>
              <div className="myworld-onboarding-nav">
                {stepIndex > 0 && <button type="button" className="myworld-onboarding-prev" onClick={goPrev}>이전</button>}
                <button type="button" className="myworld-onboarding-next" onClick={goNext}>
                  {stepIndex === steps.length - 1 ? '완료' : '다음'}
                </button>
              </div>
            </div>
          </div>
        </div>,
        document.body
      )}
    </>
  );
}
