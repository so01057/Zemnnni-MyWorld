import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

/* 처리 중 닫기 규칙(closeUnlessBusy)과 Dialog의 busy 판단 자체는 @myworld/ui-common modalLayer.test.js가 확인한다 */
const source = (file) => readFileSync(new URL(`./${file}`, import.meta.url), 'utf8');

/* 컴포넌트 본문(function Name(...) 부터 다음 최상위 function 앞까지) */
function component(text, name) {
  const start = text.indexOf(`function ${name}(`);
  assert.ok(start >= 0, `${name}이 있어야 한다`);
  const next = text.slice(start + 1).search(/\n(export )?(default )?function /);
  return next < 0 ? text.slice(start) : text.slice(start, start + 1 + next);
}

test('PlanModal은 ui-common Dialog에 busy를 넘기고, ✕를 두고, 앱 안에 그리며, 달력 팝업이 쓴 Escape로 닫지 않는다', () => {
  const body = component(source('PlanModal.jsx'), 'PlanModal');
  assert.match(body, /<Dialog [^>]*busy=\{busy\}/);
  assert.match(body, /<Dialog [^>]*closeButton/);
  assert.match(body, /<Dialog [^>]*portal=\{false\}/);
  assert.match(body, /<Dialog [^>]*escapeCapture=\{false\}/);
});

test('뒤로 가기는 PlanModal이 한 번만 받고, 처리 중에는 닫지 않는다. PlanModal을 쓰는 창은 따로 받지 않는다', () => {
  assert.match(component(source('PlanModal.jsx'), 'PlanModal'), /useBackClose\(\(\) => \(busy \? false : onBack\(\)\)\)/);
  for (const file of ['App.jsx', 'GifticonEdit.jsx', 'UploadDialog.jsx', 'useUploadRun.js']) {
    assert.doesNotMatch(source(file), /useBackClose\(/, file);
  }
  assert.match(source('UploadDialog.jsx'), /<PlanModal[^>]*onBack=\{run\.onBack\}/);
  assert.match(source('DayDetailSheet.jsx'), /useBackClose\(onClose\)/);
});

test('일정 창의 ✕·바탕 누름·Escape·뒤로 가기는 적은 것이 있으면 묻고, "취소"는 바로 닫는다', () => {
  const body = component(source('App.jsx'), 'EventModal');
  assert.match(body, /<PlanModal\s+onClose=\{requestClose\}/);
  assert.match(body, /closeUnlessBusy\(onClose, saving\)/);
  assert.match(body, /<DiscardDraftDialog unsure=\{unsure\} onKeep=\{\(\) => setAsking\(false\)\} onDiscard=\{onClose\}/);
});

for (const [name, busy] of [
  ['EventModal', 'saving'],
  ['AddCalendarModal', 'saving'],
  ['PeriodMarkerModal', 'saving \\|\\| cycleSaving'],
  ['PeriodShareModal', 'redeeming \\|\\| creating'],
]) {
  test(`${name}은 처리 중에 PlanModal을 busy로 열어 둔다`, () => {
    const body = component(source('App.jsx'), name);
    assert.match(body, new RegExp(`<PlanModal[^>]*busy=\\{${busy}\\}`));
    assert.doesNotMatch(body, /onClick=\{onClose\}/, '취소·닫기 버튼도 처리 중에는 닫지 않아야 한다');
  });
}

test('DayPhotoSheet는 올리는 중의 Escape·바탕 누름·✕는 그만둘지 묻고, 대표로·삭제 중에는 닫지 않는다', () => {
  const text = source('DayPhotoSheet.jsx');
  assert.match(text, /const close = uploading \? askStop : closeUnlessBusy\(onClose, busy && !rereading\)/);
  assert.match(text, /useBackdropPress\(overlayRef, close\)/);
  assert.match(text, /useModalEscape\(overlayRef, \(\) => \(viewing \? \(\) => setViewing\(null\) : close\)\)/);
  assert.doesNotMatch(text, /onClick=\{onClose\}/);
});

test('그날 창·사진 창도 PlanModal과 같은 ui-common 층 목록에 올라 맨 위 창만 닫힌다', () => {
  for (const file of ['DayPhotoSheet.jsx', 'DayDetailSheet.jsx']) {
    assert.match(source(file), /useModalLayer\(overlayRef\);/, file);
  }
});

test('plan 사진은 글 없는 빈 자리로 둔다(달력 칸·썸네일이 작다)', () => {
  for (const file of ['App.jsx', 'DayPhotoSheet.jsx', 'DayDetailSheet.jsx']) {
    const text = source(file);
    const tags = text.match(/<AuthorizedImage[\s\S]*?\/>/g) ?? [];
    assert.ok(tags.length > 0, file);
    for (const tag of tags) assert.match(tag, /placeholder="blank"/, file);
  }
});
