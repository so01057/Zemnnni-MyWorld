import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  FIELD_ORDER, NOTICE_ID, adminListPath, adminRoute, apiFailure, dateToIso, editorReducer, emptyForm, failureFocusTarget, fieldAria, firstInvalidField, formFromPost,
  initialEditorState, isDirty, isoToDate, publishDateLabel, statusActions, toInput, validate,
} from './postEditor.js';

const describe = (err) => err.detail || '서버 오류';

const post = {
  postId: '01JPOST', slug: 'go-first', title: 'Go 첫 서비스', summary: '요약', body: '# 본문', status: 'DRAFT',
  categoryCode: 'backend', seriesCode: 'go', seriesOrder: 2, prNumber: 65, tags: ['go', 'spring'],
};

const valid = { ...emptyForm, title: '제목', slug: 'a-post', categoryCode: 'backend', body: '본문' };

test('관리 주소를 화면으로 읽는다', () => {
  assert.deepEqual(adminRoute('/manage'), { page: 'posts' });
  assert.deepEqual(adminRoute('/manage/'), { page: 'posts' });
  assert.deepEqual(adminRoute('/manage/settings'), { page: 'settings' });
  assert.deepEqual(adminRoute('/manage/posts/new'), { page: 'editor', postId: null });
  assert.deepEqual(adminRoute('/manage/posts/01JPOST'), { page: 'editor', postId: '01JPOST' });
  assert.equal(adminRoute('/posts/go-first'), null);
  assert.equal(adminRoute('/managers'), null);
  assert.equal(adminListPath('HIDDEN'), '/manage?status=HIDDEN');
  assert.equal(adminListPath(''), '/manage');
});

test('서버 글과 입력칸 값은 서로 바뀌고, 다시 바꿔도 같은 본문이 된다', () => {
  const form = formFromPost(post);
  assert.equal(form.seriesOrder, '2');
  assert.equal(form.tags, 'go, spring');
  assert.deepEqual(toInput(form), {
    slug: 'go-first', title: 'Go 첫 서비스', summary: '요약', body: '# 본문', categoryCode: 'backend',
    seriesCode: 'go', seriesOrder: 2, prNumber: 65, tags: ['go', 'spring'],
  });
});

test('시리즈를 빼면 순서도 0 으로 보내고, 빈 태그는 버린다', () => {
  const input = toInput({ ...valid, seriesOrder: '3', tags: ' go, , spring ,' });
  assert.equal(input.seriesOrder, 0);
  assert.deepEqual(input.tags, ['go', 'spring']);
});

test('검사는 서버 규칙과 같은 칸에 문제를 단다', () => {
  assert.deepEqual(validate(valid), {});
  const errors = validate({ ...emptyForm, slug: 'Bad Slug', seriesCode: 'go', seriesOrder: '0', prNumber: '-1' });
  assert.deepEqual(Object.keys(errors).sort(), ['body', 'categoryCode', 'prNumber', 'seriesOrder', 'slug', 'title']);
  assert.equal(validate({ ...valid, tags: Array.from({ length: 11 }, (_, i) => `t${i}`).join(',') }).tags, '태그는 10개까지 붙일 수 있습니다.');
  assert.equal(validate({ ...valid, slug: 'a'.repeat(121) }).slug !== undefined, true);
});

test('앞뒤 공백만 바꾼 것은 저장할 변경이 아니다', () => {
  const saved = formFromPost(post);
  assert.equal(isDirty({ ...saved, title: ` ${saved.title} ` }, saved), false);
  assert.equal(isDirty({ ...saved, body: `${saved.body}\n더` }, saved), true);
});

test('상태마다 누를 수 있는 단추가 다르다', () => {
  assert.deepEqual(statusActions('DRAFT'), { publish: true, draft: false, hide: true });
  assert.deepEqual(statusActions('PUBLISHED'), { publish: false, draft: true, hide: true });
  assert.deepEqual(statusActions('HIDDEN'), { publish: true, draft: true, hide: false });
});

test('주소 중복(409 BLOG006)은 주소 칸에, 칸이 없는 실패는 안내 상자에 간다', () => {
  assert.deepEqual(apiFailure({ status: 409, code: 'BLOG006', detail: '이미 쓰고 있는 주소입니다.' }, describe),
    { fields: { slug: '이미 쓰고 있는 주소입니다.' } });
  assert.equal(apiFailure({ status: 404 }, describe).title, '글을 찾을 수 없어요');
  assert.equal(apiFailure({ status: 403 }, describe).title, '권한을 확인해 주세요');
  assert.equal(apiFailure({ status: 500 }, describe).body, '서버 오류');
});

test('400의 필드 오류는 입력칸마다 돌려주고 첫 칸은 화면 순서로 고른다', () => {
  const err = { status: 400, detail: '태그는 10개까지 붙일 수 있습니다.', fields: { tags: '태그는 10개까지 붙일 수 있습니다.', seriesCode: '없는 시리즈입니다.' } };
  const failure = apiFailure(err, describe);
  assert.deepEqual(failure, { fields: { tags: '태그는 10개까지 붙일 수 있습니다.', seriesCode: '없는 시리즈입니다.' } });
  assert.equal(firstInvalidField(failure.fields), 'seriesCode');
});

test('400에 입력칸이 없는 필드만 있거나 fields가 없으면 안내 상자로 간다', () => {
  assert.deepEqual(apiFailure({ status: 400, detail: '없는 상태입니다.', fields: { status: '없는 상태입니다.' } }, describe),
    { title: '입력을 확인해 주세요', body: '없는 상태입니다.' });
  assert.deepEqual(apiFailure({ status: 400, detail: '없는 카테고리입니다.' }, describe),
    { title: '입력을 확인해 주세요', body: '없는 카테고리입니다.' });
  assert.deepEqual(apiFailure({ status: 400, detail: '잘못된 요청', fields: {} }, describe),
    { title: '입력을 확인해 주세요', body: '잘못된 요청' });
});

test('400에 칸 있는 필드와 없는 필드가 섞이면 칸 오류와 안내 상자를 함께 돌려준다', () => {
  const err = { status: 400, detail: '제목은 1~200자로 써 주세요.', fields: { title: '제목은 1~200자로 써 주세요.', status: '없는 상태입니다.' } };
  const failure = apiFailure(err, describe);
  assert.deepEqual(failure, {
    fields: { title: '제목은 1~200자로 써 주세요.' }, title: '입력을 확인해 주세요', body: '없는 상태입니다.',
  });
  assert.equal(firstInvalidField(failure.fields), 'title');
});

test('발행일(publishDate) 오류는 안내 상자가 아니라 발행일 칸으로 간다', () => {
  const err = { status: 400, detail: '날짜는 YYYY-MM-DD 로 써 주세요.', fields: { publishDate: '날짜는 YYYY-MM-DD 로 써 주세요.' } };
  const failure = apiFailure(err, describe);
  assert.deepEqual(failure, { fields: { publishDate: '날짜는 YYYY-MM-DD 로 써 주세요.' } });
  assert.equal(firstInvalidField(failure.fields), 'publishDate');
});

test('발행일은 화면 순서상 본문 뒤라 다른 칸 오류가 있으면 그 칸이 먼저다', () => {
  assert.equal(FIELD_ORDER.at(-1), 'publishDate');
  assert.ok(FIELD_ORDER.indexOf('body') < FIELD_ORDER.indexOf('publishDate'));
  assert.equal(firstInvalidField({ publishDate: 'x', body: 'y' }), 'body');
  assert.equal(firstInvalidField({ publishDate: 'x', tags: 'y' }), 'tags');
});

test('발행일 칸 오류와 칸 없는 오류가 함께 오면 포커스는 발행일, 안내 상자도 함께 보인다', () => {
  const err = { status: 400, detail: '없는 상태입니다.', fields: { publishDate: '날짜는 YYYY-MM-DD 로 써 주세요.', status: '없는 상태입니다.' } };
  const failure = apiFailure(err, describe);
  assert.deepEqual(failure, {
    fields: { publishDate: '날짜는 YYYY-MM-DD 로 써 주세요.' }, title: '입력을 확인해 주세요', body: '없는 상태입니다.',
  });
  assert.equal(firstInvalidField(failure.fields), 'publishDate');
  const s = editorReducer(initialEditorState, { type: 'failed', failure });
  assert.equal(s.errors.publishDate, '날짜는 YYYY-MM-DD 로 써 주세요.');
  assert.deepEqual(s.notice, { title: '입력을 확인해 주세요', body: '없는 상태입니다.' });
});

test('발행일을 다시 고르면 발행일 칸 오류가 지워진다', () => {
  const failed = { ...initialEditorState, errors: { publishDate: 'x', title: 'y' } };
  const s = editorReducer(failed, { type: 'publishDate', value: '2026-12-01' });
  assert.equal(s.publishDate, '2026-12-01');
  assert.deepEqual(s.errors, { title: 'y' });
});

test('칸 없는 오류만 오면 칸 오류 없이 안내 상자만 보이고 포커스할 칸이 없다', () => {
  const failure = apiFailure({ status: 400, detail: '없는 상태입니다.', fields: { status: '없는 상태입니다.' } }, describe);
  assert.equal(failure.fields, undefined);
  const s = editorReducer(initialEditorState, { type: 'failed', failure });
  assert.deepEqual(s.errors, {});
  assert.deepEqual(s.notice, { title: '입력을 확인해 주세요', body: '없는 상태입니다.' });
});

test('불러온 글은 저장된 기준이 되어 바뀐 것이 없다', () => {
  const s = editorReducer(editorReducer(initialEditorState, { type: 'load' }), { type: 'loaded', post });
  assert.equal(s.loading, false);
  assert.equal(isDirty(s.form, s.saved), false);
  const changed = editorReducer(s, { type: 'change', field: 'title', value: '새 제목' });
  assert.equal(isDirty(changed.form, changed.saved), true);
});

test('칸을 고치면 그 칸의 문제만 지운다', () => {
  const s = editorReducer(initialEditorState, { type: 'invalid', errors: { title: 'x', slug: 'y' } });
  const next = editorReducer(s, { type: 'change', field: 'title', value: '제목' });
  assert.deepEqual(next.errors, { slug: 'y' });
});

test('저장 중에 더 고친 내용은 저장 결과로 덮지 않는다', () => {
  const loaded = editorReducer(initialEditorState, { type: 'loaded', post });
  const sent = { ...loaded.form, title: '보낸 제목' };
  const typing = editorReducer({ ...loaded, form: sent }, { type: 'change', field: 'body', value: '저장 중에 쓴 본문' });
  const after = editorReducer(typing, { type: 'saved', post: { ...post, title: '보낸 제목' }, sent });
  assert.equal(after.form.body, '저장 중에 쓴 본문');
  assert.equal(after.saved.title, '보낸 제목');
  assert.equal(isDirty(after.form, after.saved), true);
});

test('저장이 끝나면 대기를 풀고 안내를 보이며, 실패하면 칸 또는 안내 상자에 오류를 단다', () => {
  const pending = editorReducer(editorReducer(initialEditorState, { type: 'publishDate', value: '2026-12-01' }), { type: 'request', kind: 'publish' });
  assert.equal(pending.pending, 'publish');
  const done = editorReducer(pending, { type: 'done', message: '발행했어요.' });
  assert.equal(done.pending, '');
  assert.equal(done.publishDate, '');
  assert.equal(done.message, '발행했어요.');

  const slugTaken = editorReducer(pending, { type: 'failed', failure: { fields: { slug: '이미 쓰고 있는 주소입니다.' } } });
  assert.equal(slugTaken.errors.slug, '이미 쓰고 있는 주소입니다.');
  assert.equal(slugTaken.notice, null);
  const several = editorReducer({ ...pending, errors: { summary: '요약 오류' } },
    { type: 'failed', failure: { fields: { tags: '태그 오류', seriesCode: '시리즈 오류' } } });
  assert.deepEqual(several.errors, { summary: '요약 오류', tags: '태그 오류', seriesCode: '시리즈 오류' });
  assert.equal(several.notice, null);
  assert.equal(several.pending, '');
  const mixed = editorReducer(pending, { type: 'failed', failure: { fields: { title: '제목 오류' }, title: '입력을 확인해 주세요', body: '날짜 오류' } });
  assert.equal(mixed.errors.title, '제목 오류');
  assert.deepEqual(mixed.notice, { title: '입력을 확인해 주세요', body: '날짜 오류' });
  const server = editorReducer(pending, { type: 'failed', failure: { title: '저장하지 못했어요', body: '서버 오류' } });
  assert.deepEqual(server.notice, { title: '저장하지 못했어요', body: '서버 오류' });
});

test('날짜는 로컬 날짜 그대로 YYYY-MM-DD 로 오간다', () => {
  assert.equal(dateToIso(new Date(2026, 0, 5)), '2026-01-05');
  assert.equal(dateToIso(null), '');
  assert.equal(dateToIso(isoToDate('2026-12-14')), '2026-12-14');
  assert.equal(isoToDate('nope'), null);
});

test('문제가 있는 칸은 aria-invalid 와 오류 문구를, 없는 칸은 안내 문구를 가리킨다', () => {
  assert.deepEqual(fieldAria('slug', { error: '주소를 확인해 주세요.', hint: '영문 소문자' }),
    { 'aria-invalid': 'true', 'aria-describedby': 'slug-error' });
  assert.deepEqual(fieldAria('slug', { hint: '영문 소문자' }), { 'aria-invalid': undefined, 'aria-describedby': 'slug-hint' });
  assert.deepEqual(fieldAria('title'), { 'aria-invalid': undefined, 'aria-describedby': undefined });
});

test('저장이 막히면 화면에서 가장 위에 있는 문제 칸으로 포커스를 옮긴다', () => {
  const errors = validate({ ...emptyForm, slug: 'Bad Slug', seriesCode: 'go', seriesOrder: '0' });
  assert.equal(firstInvalidField(errors), 'title');
  assert.equal(firstInvalidField({ body: 'x', categoryCode: 'y' }), 'categoryCode');
  assert.equal(firstInvalidField({ tags: 'x', prNumber: 'y' }), 'prNumber');
  assert.equal(firstInvalidField({}), null);
});

test('공개된 글만 발행일로 보이고, 내린 글은 처음 발행한 날짜로 보인다', () => {
  const dated = { publishDate: '2026-12-10', publishDateText: '2026년 12월 10일' };
  assert.equal(publishDateLabel({ ...dated, status: 'PUBLISHED' }), '발행 2026년 12월 10일');
  assert.equal(publishDateLabel({ ...dated, status: 'DRAFT' }), '처음 발행 2026년 12월 10일');
  assert.equal(publishDateLabel({ ...dated, status: 'HIDDEN' }), '처음 발행 2026년 12월 10일');
  assert.equal(publishDateLabel({ status: 'DRAFT', publishDateText: '날짜 없음' }), '발행 전');
});

test('실패 뒤 포커스: 칸 오류가 하나라도 있으면 첫 오류 칸, 안내 상자가 같이 와도 칸이 먼저다', () => {
  const err = { status: 400, detail: '없는 상태입니다.', fields: { status: '없는 상태입니다.', body: '본문을 써 주세요.', publishDate: 'x' } };
  assert.equal(failureFocusTarget(apiFailure(err, describe)), 'body');
});

test('실패 뒤 포커스: 칸 없는 오류만 오면 안내 상자로 간다', () => {
  const statusOnly = { status: 400, detail: '없는 상태입니다.', fields: { status: '없는 상태입니다.' } };
  assert.equal(failureFocusTarget(apiFailure(statusOnly, describe)), NOTICE_ID);
  for (const status of [500, 403, 404]) {
    assert.equal(failureFocusTarget(apiFailure({ status, detail: 'x' }, describe)), NOTICE_ID);
  }
});

test('실패 뒤 포커스: 칸 오류도 안내도 없으면 옮기지 않는다', () => {
  assert.equal(failureFocusTarget({}), null);
  assert.equal(failureFocusTarget(undefined), null);
});
