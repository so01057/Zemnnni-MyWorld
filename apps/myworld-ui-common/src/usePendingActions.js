/**
 * @작성자 : zemnnni
 * @파일명 : usePendingActions
 * @작성일 : 2026-12-26
 * @설명 : createPendingActions를 화면에 잇는 훅. pendingKeys는 그리기에, isRunning·run은 누름 처리에 쓴다.
 */
import { useState } from 'react';
import { createPendingActions } from './pendingActions.js';

export function usePendingActions() {
  const [pendingKeys, setPendingKeys] = useState([]);
  const [actions] = useState(() => createPendingActions(setPendingKeys));
  return { pendingKeys, isRunning: actions.isRunning, run: actions.run };
}
