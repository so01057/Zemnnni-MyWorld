/**
 * @작성자 : zemnnni
 * @파일명 : tourSteps
 * @작성일 : 2026-12-25
 * @설명 : 처음 쓰는 사람용 가이드의 단계. 실제 화면 흐름 순서대로 두고, 대상이 없는 단계는 가이드가 건너뛴다.
 *        invest는 토스증권 Open API 기반이라 키 발급 안내는 토스만 말한다.
 */
import { INVEST_BASIS_NOTE } from '../holdings/manualHolding.js';

export const INVEST_TOUR_STEPS = [
  {
    selector: '[data-tour="summary"]',
    title: '내 자산 한눈에 보기',
    description: '국내와 해외를 합친 총 자산과 평가손익을 보고, 아래 줄에서 국내·해외 금액과 환율을 확인할 수 있어요.',
  },
  {
    selector: '[data-tour="broker-keys"]',
    openSelector: '.header-more-btn',
    title: '토스증권 계좌 연결',
    description: `토스증권 Open API 키를 등록하면 실시간 잔고·시세가 자동으로 연동돼요. ${INVEST_BASIS_NOTE}`,
  },
  {
    selector: '[data-tour="manual-holdings"]',
    openSelector: '.header-more-btn',
    title: '보유 종목 직접 입력',
    description: '다른 증권사 종목은 종목·수량·평균단가를 직접 적어 두면 토스 계좌와 함께 합쳐서 보여요.',
  },
  {
    selector: '[data-tour="stock-search"]',
    title: '종목 검색',
    description: '종목을 검색해서 상세 차트와 시세를 바로 볼 수 있어요.',
  },
  {
    selector: '[data-tour="filter-bar"]',
    title: '국내/해외·계좌별 필터',
    description: '시장(국내/해외)이나 특정 계좌·직접 입력 묶음만 골라서 자산을 볼 수 있어요.',
  },
  {
    selector: '[data-tour="notif-btn"]',
    openSelector: '.header-more-btn',
    title: '알림 받기',
    description: '매일 아침 모닝 브리핑이나 관심 종목 가격 알림을 카카오톡·이메일로 받아볼 수 있어요.',
  },
];

/* 키 관리 창 전용 가이드 — 창을 열었을 때만 필요한 칸 설명 */
export const BROKER_KEY_TOUR_STEPS = [
  {
    selector: '[data-tour="key-nickname"]',
    title: '계좌 명칭',
    description: '토스증권 키를 여러 개 등록할 때 구분할 수 있게 별명을 붙여주세요 (예: 토스 ISA, 토스 연금저축).',
  },
  {
    selector: '[data-tour="key-appkey"]',
    title: 'App Key / App Secret',
    description: `토스증권 Open API 사이트에서 발급받은 키를 그대로 입력하면 잔고·시세가 자동으로 연동돼요. ${INVEST_BASIS_NOTE}`,
  },
];
