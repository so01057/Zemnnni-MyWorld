/**
 * @작성자 : zemnnni
 * @파일명 : UsersTab
 * @작성일 : 2026-10-28
 * @설명 : 계정 관리 탭 — 계정 현황, 신규 계정 등록, 역할·사용 여부 변경, 삭제
 *        목록은 서버 페이지 단위(20개)로 받고, 계정 수는 서버 집계를 그대로 보여준다 (B-9)
 */
import { useCallback, useEffect, useState } from 'react';
import { errorMessage, TableWrap } from '@myworld/ui-common';

const EMPTY_FORM = { loginId: '', password: '', nickname: '', role: 'USER' };
const PAGE_SIZE = 20;
const EMPTY_PAGE = { items: [], page: 0, hasNext: false, totalElements: 0, totalPages: 0 };

/* 행을 알아보는 첫 열 값. 소셜 가입 계정은 아이디가 없어 닉네임으로 대신한다 */
const displayName = (user) => user.loginId || user.nickname || '—';

export default function UsersTab({ adminApi }) {
  const [userPage, setUserPage] = useState(EMPTY_PAGE);
  const [summary, setSummary] = useState(null);
  const [page, setPage] = useState(0);
  const [keyword, setKeyword] = useState('');
  const [searchInput, setSearchInput] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(null);
  const [form, setForm] = useState(EMPTY_FORM);

  const fetchUsers = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [data, counts] = await Promise.all([
        adminApi.listUsers({ page, size: PAGE_SIZE, keyword }),
        adminApi.getUserSummary(),
      ]);
      setUserPage(data ?? EMPTY_PAGE);
      setSummary(counts);
    } catch (err) {
      setError(errorMessage(err, '데이터를 불러오지 못했습니다.'));
    } finally {
      setLoading(false);
    }
  }, [adminApi, page, keyword]);

  useEffect(() => { fetchUsers(); }, [fetchUsers]);

  const handleSearch = (e) => {
    e.preventDefault();
    setPage(0);
    setKeyword(searchInput.trim());
  };

  const updateForm = (key) => (e) => setForm((prev) => ({ ...prev, [key]: e.target.value }));

  const handleAddUser = async (e) => {
    e.preventDefault();
    if (!form.loginId.trim() || !form.nickname.trim()) {
      alert('아이디와 닉네임을 입력해 주세요.');
      return;
    }
    try {
      const created = await adminApi.createUser({
        loginId: form.loginId.trim(),
        password: form.password,
        nickname: form.nickname.trim(),
      });
      if (form.role !== 'USER') await adminApi.changeUserRole(created.id, form.role);
      setForm(EMPTY_FORM);
      fetchUsers();
    } catch (err) {
      alert(errorMessage(err, '계정 생성에 실패했습니다.'));
    }
  };

  const handleChangeRole = async (userId, role) => {
    try {
      await adminApi.changeUserRole(userId, role);
    } catch (err) {
      alert(errorMessage(err, '역할 변경에 실패했습니다.'));
    }
    fetchUsers();
  };

  const handleToggleUseYn = async (userId) => {
    try {
      await adminApi.toggleUserStatus(userId);
      fetchUsers();
    } catch (err) {
      alert(errorMessage(err, '상태 변경에 실패했습니다.'));
    }
  };

  const handleDeleteUser = async (userId) => {
    if (!window.confirm('이 회원을 탈퇴시키겠습니까?\n로그인이 바로 막히고 각 서비스의 데이터가 지워집니다. 주인인 공유 캘린더는 가장 먼저 참여한 멤버에게 넘어갑니다.')) return;
    try {
      await adminApi.deleteUser(userId);
      fetchUsers();
    } catch (err) {
      alert(errorMessage(err, '회원 탈퇴 처리에 실패했습니다.'));
    }
  };

  const users = userPage.items;
  const count = (key) => (summary ? summary[key] : '—');

  return (
    <>
      <section className="stats-grid" data-tour="stats-grid">
        <div className="stat-card stat-blue">
          <p className="stat-label">전체 계정</p>
          <div className="stat-row">
            <span className="stat-value stat-color-blue">{count('total')}</span>
            <span className="stat-unit">Users</span>
          </div>
        </div>
        <div className="stat-card stat-green">
          <p className="stat-label">활성 계정</p>
          <div className="stat-row">
            <span className="stat-value stat-color-green">{count('active')}</span>
            <span className="stat-unit">Active</span>
          </div>
        </div>
        <div className="stat-card stat-amber">
          <p className="stat-label">관리자 계정</p>
          <div className="stat-row">
            <span className="stat-value stat-color-amber">{count('admin')}</span>
            <span className="stat-unit">Admin</span>
          </div>
        </div>
      </section>

      {error && (
        <div className="error-banner" role="alert">
          <span><span className="notice-icon" aria-hidden="true">!</span>서버 연결 오류: {error}</span>
          <button className="btn-retry" onClick={fetchUsers}>다시 시도</button>
        </div>
      )}

      <div className="panel-grid">
        <section className="panel" data-tour="new-account-form">
          <h2 className="panel-title">신규 계정 등록</h2>
          <form onSubmit={handleAddUser} className="form-stack">
            <div className="form-field">
              <label className="form-label">로그인 아이디</label>
              <input
                type="text"
                value={form.loginId}
                onChange={updateForm('loginId')}
                placeholder="예: jaemin.shin"
                required
                className="form-input"
              />
            </div>
            <div className="form-field">
              <label className="form-label">비밀번호</label>
              <input
                type="password"
                value={form.password}
                onChange={updateForm('password')}
                placeholder="비밀번호 입력"
                autoComplete="new-password"
                required
                className="form-input"
              />
            </div>
            <div className="form-field">
              <label className="form-label">닉네임</label>
              <input
                type="text"
                value={form.nickname}
                onChange={updateForm('nickname')}
                placeholder="예: 가치투자마스터"
                required
                className="form-input"
              />
            </div>
            <div className="form-field">
              <label className="form-label">역할</label>
              <select value={form.role} onChange={updateForm('role')} className="form-select">
                <option value="USER">USER — 일반 회원</option>
                <option value="ADMIN">ADMIN — 관리자</option>
              </select>
            </div>
            <button type="submit" className="btn-primary">계정 등록</button>
          </form>
        </section>

        <section className="panel" data-tour="account-table">
          <div className="panel-header-row">
            <h2 className="panel-title">전체 계정 목록</h2>
            <button className="btn-refresh" onClick={fetchUsers}>새로고침</button>
          </div>

          <form className="user-search" onSubmit={handleSearch}>
            <input
              type="search"
              value={searchInput}
              onChange={(e) => setSearchInput(e.target.value)}
              placeholder="아이디 또는 닉네임 검색"
              className="form-input"
            />
            <button type="submit" className="btn-refresh">검색</button>
          </form>

          {loading ? (
            <div className="state-box">데이터를 불러오는 중...</div>
          ) : users.length === 0 && error ? (
            <div className="state-box">목록을 불러오지 못했습니다. 위의 다시 시도를 눌러 주세요.</div>
          ) : users.length === 0 ? (
            <div className="state-box">{keyword ? '검색 결과가 없습니다.' : '등록된 계정이 없습니다.'}</div>
          ) : (
            <TableWrap label="계정 목록">
              <table className="user-table accounts-table">
                <thead>
                  <tr>
                    <th>아이디</th>
                    <th>닉네임</th>
                    <th className="cell-status">상태</th>
                    <th>역할</th>
                    <th className="col-ulid">식별자 (ULID)</th>
                    <th></th>
                  </tr>
                </thead>
                <tbody>
                  {users.map((user) => (
                    <tr key={user.id}>
                      <td className="cell-bold cell-login-id" title={displayName(user)}>{displayName(user)}</td>
                      <td className="cell-sub cell-nickname" title={user.nickname}>{user.nickname}</td>
                      <td className="cell-status">
                        <button
                          onClick={() => handleToggleUseYn(user.id)}
                          className={`badge-status ${user.useYn === 'Y' ? 'active' : 'locked'}`}
                        >
                          <span className="badge-dot" /> {user.useYn === 'Y' ? '활성' : '비활성'}
                        </button>
                      </td>
                      <td>
                        <select
                          value={user.role || 'USER'}
                          onChange={(e) => handleChangeRole(user.id, e.target.value)}
                          className={`role-select role-${(user.role || 'USER').toLowerCase()}`}
                        >
                          <option value="USER">USER</option>
                          <option value="ADMIN">ADMIN</option>
                        </select>
                      </td>
                      <td className="cell-mono col-ulid">{user.id}</td>
                      <td>
                        <button onClick={() => handleDeleteUser(user.id)} className="btn-delete">
                          삭제
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </TableWrap>
          )}

          {userPage.totalPages > 1 && (
            <div className="pager">
              <button className="btn-refresh" disabled={page === 0 || loading} onClick={() => setPage(page - 1)}>이전</button>
              <span className="pager-status">{userPage.page + 1} / {userPage.totalPages} · {userPage.totalElements}명</span>
              <button className="btn-refresh" disabled={!userPage.hasNext || loading} onClick={() => setPage(page + 1)}>다음</button>
            </div>
          )}
        </section>
      </div>
    </>
  );
}
