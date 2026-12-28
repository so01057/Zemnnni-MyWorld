/**
 * @작성자 : zemnnni
 * @파일명 : market
 * @작성일 : 2026-12-29
 * @설명 : 장 상태와 지수 줄의 글. 화면 없이 돌 수 있는 순수 함수만 둔다. 시각은 모두 한국 시각으로 적는다.
 */
import { colorPnl, hasValue, percentText } from './positionDisplay.js';

const DAY_MS = 24 * 60 * 60 * 1000;
const KST_OFFSET_MS = 9 * 60 * 60 * 1000;
const WEEKDAYS = ['일', '월', '화', '수', '목', '금', '토'];
const MARKETS = [['KR', '국내'], ['US', '해외']];

const kstDay = (at) => Math.floor((at + KST_OFFSET_MS) / DAY_MS);

function dayText(at, now) {
  const ahead = kstDay(at) - kstDay(now);
  if (ahead === 0) return '오늘';
  if (ahead === 1) return '내일';
  const day = new Date(at + KST_OFFSET_MS);
  return `${day.getUTCMonth() + 1}월 ${day.getUTCDate()}일(${WEEKDAYS[day.getUTCDay()]})`;
}

/*
 * 두 시장이 모두 닫혔을 때의 글. 하나라도 열렸거나 모르면 빈 글자다. 여는 시각은 먼저 여는 시장의 것이고,
 * 서버가 모르면(null) 적지 않는다. 그 시각이 이미 지났으면 받은 상태가 옛것이라 닫혔다고 하지 않는다.
 */
export function marketClosedText(marketState, now) {
  if (!MARKETS.every(([code]) => marketState?.[code]?.state === 'CLOSED')) return '';
  const [first] = MARKETS
    .map(([code, name]) => ({ name, at: Date.parse(marketState[code].nextOpen ?? '') }))
    .filter(({ at }) => !Number.isNaN(at))
    .sort((a, b) => a.at - b.at);
  if (!first) return '장 마감';
  if (first.at <= now) return '';
  const time = new Date(first.at + KST_OFFSET_MS).toISOString().slice(11, 16);
  return `장 마감 · ${first.name} ${dayText(first.at, now)} ${time} 개장`;
}

/* 지수·환율 하나에 보일 글. 견줄 값을 모르면 change는 빈 글자다. 값이 없는 항목은 뺀다 */
export function indicatorRows(list) {
  return (Array.isArray(list) ? list : []).filter((x) => hasValue(x?.value)).map((x) => ({
    code: x.code,
    name: x.name,
    value: Number(x.value).toLocaleString('ko-KR', { minimumFractionDigits: 2, maximumFractionDigits: 2 }),
    change: hasValue(x.changeRate) ? percentText(x.changeRate) : '',
    color: colorPnl(x.changeRate),
  }));
}
