/**
 * @파일명 : ManagePage
 * @설명 : 운영 관리의 댓글 설정(/manage/settings). 로그인과 ADMIN 확인은 AdminArea가 먼저 한다.
 *        설정 값은 서버가 검사하고, 화면은 공용 SettingsPanel이 그린다.
 */
import { useCallback, useMemo } from 'react';
import { SettingsPanel } from '@myworld/ui-common';
import { adminApi } from '../api.js';

export function ManagePage({ api }) {
  const admin = useMemo(() => adminApi(api), [api]);
  const load = useCallback(() => admin.settings(), [admin]);
  const save = useCallback((key, value) => admin.saveSetting(key, value), [admin]);

  return (
    <div className="manage-page">
      <h1 className="manage-title">댓글 설정</h1>
      <SettingsPanel
        title="댓글 설정"
        description="저장하면 바로 적용됩니다. 다시 배포하거나 서버를 재시작할 필요가 없습니다."
        load={load}
        save={save}
      />
    </div>
  );
}
