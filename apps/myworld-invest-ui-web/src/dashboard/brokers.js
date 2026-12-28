/**
 * @작성자 : zemnnni
 * @파일명 : brokers
 * @작성일 : 2026-12-25
 * @설명 : 증권사 코드의 이름과 색. 직접 입력(MANUAL)은 증권사가 아니라서 색을 토큰으로만 쓴다.
 */
import { BROKER_MANUAL, MANUAL_LABEL } from './positionDisplay.js';

export const BROKER_LABELS = { TOSS: '토스증권', KIS: '한국투자증권', KIWOOM: '키움증권', EBEST: '이베스트', [BROKER_MANUAL]: MANUAL_LABEL };
/* 배지의 흰 글자가 4.5:1 이상이 되는 색만 쓴다(WCAG 1.4.3) */
export const BROKER_COLORS = { TOSS: '#3172E0', KIS: '#E03131', KIWOOM: '#1A7F37', EBEST: '#A85400', [BROKER_MANUAL]: 'var(--color-text-3)' };
export const BROKER_COLOR_FALLBACK = '#59636E';

export const brokerLabel = (brokerCode) => BROKER_LABELS[brokerCode] ?? brokerCode ?? '';
export const brokerColor = (brokerCode) => BROKER_COLORS[brokerCode] ?? BROKER_COLOR_FALLBACK;
