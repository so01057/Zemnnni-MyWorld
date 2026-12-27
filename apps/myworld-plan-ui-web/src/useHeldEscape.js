/**
 * @작성자 : zemnnni
 * @파일명 : useHeldEscape
 * @작성일 : 2026-12-27
 * @설명 : 떠 있는 동안 꾹 누른 Escape를 막는 훅. 규칙은 heldEscape.js에 있다.
 */
import { useEffect } from 'react';
import { createHeldEscape } from './heldEscape.js';

const heldEscape = createHeldEscape(window);

export function useHeldEscape() {
  useEffect(() => heldEscape.open(), []);
}
