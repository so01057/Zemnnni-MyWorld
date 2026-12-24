/**
 * @파일명 : useAnnouncer
 * @설명 : 화면 읽기 프로그램에 알리는 한 칸(App의 숨은 role="status")에 넣을 글. 화면 어디서든 announce로 한 줄을 알린다.
 *        새 알림은 notify로 넣으면 ANNOUNCE_WINDOW_MS 동안 모아 한 문장으로 알린다(여러 개가 한꺼번에 와도 한 번만 읽힌다).
 *        같은 글을 이어서 알려도 다시 읽히게 칸을 비웠다가 채우고, 조금 뒤에 비운다.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { ANNOUNCE_WINDOW_MS, batchAnnouncement } from './lib/live.js';

const REFILL_MS = 50;
const CLEAR_MS = 8000;

export function useAnnouncer() {
  const [text, setText] = useState('');
  const fill = useRef(null);
  const clear = useRef(null);
  const batch = useRef(null);
  const waiting = useRef([]);

  const announce = useCallback((message) => {
    if (!message) return;
    window.clearTimeout(fill.current);
    window.clearTimeout(clear.current);
    setText('');
    fill.current = window.setTimeout(() => setText(message), REFILL_MS);
    clear.current = window.setTimeout(() => setText(''), CLEAR_MS);
  }, []);

  const notify = useCallback((item) => {
    waiting.current.push(item);
    if (batch.current !== null) return;
    batch.current = window.setTimeout(() => {
      const items = waiting.current;
      waiting.current = [];
      batch.current = null;
      announce(batchAnnouncement(items));
    }, ANNOUNCE_WINDOW_MS);
  }, [announce]);

  useEffect(() => () => {
    window.clearTimeout(fill.current);
    window.clearTimeout(clear.current);
    window.clearTimeout(batch.current);
    batch.current = null;
  }, []);

  return { text, announce, notify };
}
