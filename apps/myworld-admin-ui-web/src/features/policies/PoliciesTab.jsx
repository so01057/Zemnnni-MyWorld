/**
 * @작성자 : zemnnni
 * @파일명 : PoliciesTab
 * @작성일 : 2026-12-09
 * @설명 : 등급·접근 정책 탭 — portfolio, invest, plan의 등급 마스터와 경로별 접근 정책을 서비스별로 고른다.
 *        세 서비스가 같은 관리 API를 내므로 화면 하나로 다룬다. 값 검사(중복, 쓰는 중인 등급 삭제)는 서버가 한다.
 */
import { useCallback, useEffect, useState } from 'react';
import { errorMessage } from '@myworld/ui-common';
import { POLICY_SERVICES } from '../../constants.js';
import GradesPanel from './GradesPanel.jsx';
import AccessPoliciesPanel from './AccessPoliciesPanel.jsx';

export default function PoliciesTab({ adminApi }) {
  const [svc, setSvc] = useState(POLICY_SERVICES[0].key);
  const [grades, setGrades] = useState([]);
  const [policies, setPolicies] = useState([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const reload = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [g, p] = await Promise.all([adminApi.listGrades(svc), adminApi.listPolicies(svc)]);
      setGrades(g ?? []);
      setPolicies(p ?? []);
    } catch (err) {
      setGrades([]);
      setPolicies([]);
      setError(errorMessage(err, '등급·정책을 불러오지 못했습니다.'));
    } finally {
      setLoading(false);
    }
  }, [adminApi, svc]);

  useEffect(() => { reload(); }, [reload]);

  return (
    <div className="policies-tab">
      <div className="sub-tabs" role="tablist">
        {POLICY_SERVICES.map((s) => (
          <button
            key={s.key}
            role="tab"
            aria-selected={s.key === svc}
            className={`sub-tab${s.key === svc ? ' active' : ''}`}
            onClick={() => setSvc(s.key)}
          >
            {s.label}
          </button>
        ))}
      </div>
      {error && <div className="state-box">{error}</div>}
      {loading && !error && <div className="state-box">불러오는 중...</div>}
      {!loading && !error && (
        <>
          <GradesPanel key={`g-${svc}`} adminApi={adminApi} svc={svc} grades={grades} onChanged={reload} />
          <AccessPoliciesPanel key={`p-${svc}`} adminApi={adminApi} svc={svc} grades={grades} policies={policies} onChanged={reload} />
        </>
      )}
    </div>
  );
}
