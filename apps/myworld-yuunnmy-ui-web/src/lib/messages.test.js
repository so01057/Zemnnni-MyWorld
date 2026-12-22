import { test } from 'node:test';
import assert from 'node:assert/strict';
import { checkLabel, draftCheckErrors, errorText, statusLabel } from './messages.js';

const apiError = (code, detail, fields = {}) => Object.assign(new Error(detail), { name: 'ApiError', code, detail, fields });

test('리뷰 상태를 한글로, 모르는 상태는 그대로', () => {
  assert.equal(statusLabel('UPLOADED'), '작성 중');
  assert.equal(statusLabel('DRAFTED'), '초안 있음');
  assert.equal(statusLabel('CONFIRMED'), '확정');
  assert.equal(statusLabel('NEW_ONE'), 'NEW_ONE');
});

test('같은 코드도 하던 일에 맞는 안내를 보인다', () => {
  assert.match(errorText(apiError('REVIEW017', 'x'), 'photo'), /사진/);
  assert.match(errorText(apiError('REVIEW017', 'x'), 'draft'), /이미 만들고/);
  assert.match(errorText(apiError('REVIEW014', 'x'), 'photo'), /20MB/);
  assert.match(errorText(apiError('LLM002', 'x'), 'draft'), /Claude를 부를 수 없어/);
  assert.match(errorText(apiError('REVIEW016', 'x'), 'draft'), /말투 가이드를 승인/);
  assert.match(errorText(apiError('REVIEW012', 'x')), /확정한 리뷰/);
});

test('의견대로 다시 쓰기 거절(T-40br)', () => {
  assert.match(errorText(apiError('COMMON400', 'x'), 'revise'), /1~1000자/);
  assert.match(errorText(apiError('REVIEW012', 'x'), 'revise'), /확정한 초안/);
  assert.match(errorText(apiError('REVIEW018', 'x'), 'revise'), /남은 Claude 호출/);
  assert.match(errorText(apiError('REVIEW011', 'x'), 'revise'), /버전을 찾을 수 없어요/);
});

test('표에 없는 코드는 서버 문구, 네트워크 오류는 연결 문구', () => {
  assert.equal(errorText(apiError('E2E500', '서버가 준 문구')), '서버가 준 문구');
  assert.equal(errorText(apiError(null, undefined)), '요청 처리 중 오류가 발생했습니다.');
  assert.equal(errorText(new TypeError('Failed to fetch')), '서버에 연결할 수 없습니다.');
});

test('REVIEW019의 검사 코드를 한글 이름으로 바꾼다', () => {
  const err = apiError('REVIEW019', '초안 검사를 통과하지 못했습니다.', { IMAGE_FILES: '없는 사진 03_x.jpg', BLOCK_CONTENT: '제목이 비었다', NEW_CHECK: '?' });
  assert.deepEqual(draftCheckErrors(err), [
    { code: 'IMAGE_FILES', label: '사진 블록 문제', detail: '없는 사진 03_x.jpg' },
    { code: 'BLOCK_CONTENT', label: '제목·블록 길이', detail: '제목이 비었다' },
    { code: 'NEW_CHECK', label: 'NEW_CHECK', detail: '?' },
  ]);
  assert.deepEqual(draftCheckErrors(apiError('REVIEW012', 'x')), []);
  assert.equal(checkLabel('SPONSOR_TOP'), '협찬 코드 위치');
});

test('T-40bm 사진 배치 검사 이름, 사진 분석 거절과 200장 안내', () => {
  assert.equal(checkLabel('PHOTO_PLAN_ORDER'), '사진 칸 순서');
  assert.equal(checkLabel('PHOTO_PLAN_TEXT'), '사진 칸 곁 글');
  assert.equal(checkLabel('MENUBOARD_TEXT'), '메뉴판 목록');
  assert.match(errorText(apiError('REVIEW042', 'x'), 'analyze'), /남은 Claude 호출/);
  assert.match(errorText(apiError('REVIEW015', 'x'), 'photo'), /200장/);
});

test('T-40ai 서버 검사 NO_ADDRESS·PHOTO_TAIL은 한글 이름, 모르는 코드는 코드 그대로', () => {
  assert.equal(checkLabel('NO_ADDRESS'), '본문에 상세 주소');
  assert.equal(checkLabel('PHOTO_TAIL'), '맨 끝에 사진 몰림');
  assert.equal(checkLabel('SOME_NEW_CHECK'), 'SOME_NEW_CHECK');
});

test('사용 신청 오류 ACCESS001~007을 한글로', () => {
  for (let n = 1; n <= 7; n++) {
    const code = `ACCESS00${n}`;
    const text = errorText(apiError(code, 'server detail'));
    assert.notEqual(text, 'server detail', code);
    assert.match(text, /[가-힣]/, code);
  }
  assert.match(errorText(apiError('ACCESS005', 'x')), /상태가 바뀌었어요/);
  assert.match(errorText(apiError('ACCESS001', 'x')), /1~100자/);
});

test('편집장 보고서의 새 검사 이름(T-40ap)', () => {
  assert.equal(checkLabel('NO_DISTANCE'), '본문에 미터 거리');
  assert.equal(checkLabel('PRICE_SOURCE'), '시킨 메뉴에 없는 가격');
});

test('시킨 메뉴 분량 검사 이름(T-40cr)', () => {
  assert.equal(checkLabel('MENU_DEPTH'), '시킨 메뉴 설명 2블록 이상');
});

test('사진 메뉴 지정 검사 이름과 고르기 오류(T-40be)', () => {
  assert.equal(checkLabel('PHOTO_MENU_TAG'), '사진에 지정한 메뉴');
  assert.match(errorText(apiError('COMMON400', 'server detail'), 'photoMenu'), /다시 골라 주세요/);
  assert.match(errorText(apiError('REVIEW012', 'x'), 'photoMenu'), /확정한 리뷰/);
  assert.equal(errorText(apiError('COMMON400', 'server detail'), 'photo'), 'server detail');
});
