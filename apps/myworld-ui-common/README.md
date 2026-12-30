# @myworld/ui-common

모든 프론트엔드 앱이 workspace 의존성으로 쓰는 공통 UI 패키지다. 아래 요소가 필요하면 직접 만들거나 새 라이브러리를 붙이지 말고 여기 것을 쓴다. 없는 것이 여러 앱에서 필요해지면 여기에 추가한다.

## `AppHeader` (`src/Header.jsx`)

서비스 전환 메뉴, 로고, 다크 모드 토글이 들어간 공통 헤더다. 새 서비스를 메뉴에 보이게 하려면 `SERVICES` 배열에 항목(`key`, 한 글자 `mark`, `name`, `href`)을 추가한다.

서비스 전환 메뉴는 꾸밈 없이 둔다. 중립 테두리 아이콘 버튼, 이름과 단색 글자 표시만 있는 목록, 현재 서비스는 굵은 글자와 체크다. 그라디언트, 이모지, 소개 문구, 튀는 애니메이션을 넣지 않는다. 버튼은 `aria-haspopup`, `aria-expanded`를 갖고, Escape로 닫으면 포커스가 버튼으로 돌아온다. 열려 있으면 위아래 화살표, Home, End로 항목 사이를 옮기고(버튼에서 ArrowDown이면 첫 항목), Tab으로 메뉴 밖으로 나가면 닫힌다. 항목 높이는 44px이다. 전환 버튼은 데스크톱에서 보이는 크기 32px를 두고 누르는 영역만 44px로 넓히며, 720px 이하에서는 보이는 크기도 44px이다. 로고 글자는 `line-height: 1`이라 글자를 200%로 키워도 32px 칸 안에서 잘리지 않는다.

`center`에 탭(`.header-nav-tabs` 안의 `.nav-tab`)을 넣으면 보이는 탭 줄은 `AppHeader`가 감싸는 `.header-center`가 그린다. 스크롤하는 `.header-nav-tabs`는 위아래로 6px 더 커서(음수 margin으로 되돌림) 탭의 `::before`가 누를 곳을 44px로 넓힐 수 있다. 앱은 `className="header-nav-tabs"`와 `nav-tab`만 주면 된다.

더보기(⋯) 메뉴는 설정(다크 모드 토글, `moreChildren`: 테마, 강조색, 알림 등)이 위, 구분선, 계정 동작(`moreActions`: 로그아웃, 회원 탈퇴)이 아래다. 되돌리기 어려운 동작은 메뉴 끝에 두고 오류색 글자로 그린다(`danger: true`, 주지 않으면 key `withdraw`). 계정 동작을 `moreChildren` 안에 직접 그리지 말고 `moreActions`로 넘긴다. 글자 버튼(다크 모드 토글, `moreActions`)의 높이는 44px 이상이고 키보드 포커스는 2px 윤곽선으로 보인다. 더보기 버튼은 `aria-expanded`와 열린 동안 `aria-controls`(메뉴 id)를 갖고, 열린 메뉴는 Escape로 닫히며 포커스가 더보기 버튼으로 돌아온다. 판단은 `src/moreMenu.js`의 `handleMoreMenuKey`에 있다. 메뉴 바깥을 누르면 닫히지만, 열린 `aria-modal` 대화상자나 그 바탕(`data-modal-layer`) 안의 누름은 바깥으로 보지 않는다(`isOutsidePress`). 그래서 메뉴에서 연 모달을 마우스로 닫아도 메뉴는 남고 포커스는 연 자리로 돌아온다. 더보기 묶음은 `data-menu-root`라, 창을 연 항목이 메뉴와 함께 사라졌으면 `Dialog`를 닫을 때 포커스가 더보기 버튼으로 간다. ui-common의 모든 `<button>`은 `type`(`button`, 실제 제출만 `submit`)을 가져 폼 안에서도 뜻하지 않게 제출하지 않는다(`header.test.js`가 확인).

## `TableWrap` (`src/TableWrap.jsx`)

표를 감싸는 공통 컨테이너다. 앱마다 만든 `.table-wrap { overflow-x: auto }` 대신 이것을 쓴다.

```jsx
import { TableWrap } from '@myworld/ui-common';

<TableWrap label="서비스 목록">
  <table className="user-table">…</table>
</TableWrap>
```

- 표가 넓으면 가로로 스크롤하고, 더 볼 내용이 있는 가장자리에만 그림자를 보인다. 끝까지 넘기면 그 쪽 그림자가 사라진다.
- 720px 이하에서는 첫 열이 고정된다. 고정 칸 배경은 `--color-bg-surface`이고, 앱이 `th`에 배경을 줬으면 그것을 쓴다. 고정을 끄려면 `stickyFirst={false}`.
- `label`을 주면 스크롤 영역이 이름 있는 region이 되어 키보드로 포커스해 화살표로 넘길 수 있다(WCAG 1.4.10, 2.1.1). 표가 넓어질 수 있으면 준다.
- 그림자 색과 폭은 `--mw-edge-shadow`, `--mw-edge-shadow-size`로 바꾼다.

## `ScrollFade` (`src/ScrollFade.jsx`)와 `useScrollEdges`

카테고리 탭이나 다이어그램처럼 가로로 넘기는 영역에 쓴다. 뒤에 내용이 남아 있으면 오른쪽 가장자리를 흐리게 하고, 끝까지 넘기면 흐림을 없앤다. 앞으로 넘긴 뒤에는 왼쪽도 흐린다. 마스크로 흐리므로 배경색과 상관없이 맞는다.

```jsx
import { ScrollFade } from '@myworld/ui-common';

<ScrollFade as="nav" className="category-tabs" aria-label="카테고리">
  {tabs}
</ScrollFade>
```

이미 스크롤 요소가 있으면 감싸지 말고 클래스와 훅만 붙인다.

```jsx
import { useScrollEdges } from '@myworld/ui-common';

const ref = useRef(null);
useScrollEdges(ref);
<div ref={ref} className="mermaid-scroll mw-scroll-fade">…</div>
```

- `useScrollEdges(ref)`는 요소에 `data-more-start`, `data-more-end`를 붙이고 뗀다. 스크롤, 크기 변화, 내용 변화 때 다시 잰다. 다시 렌더링하지 않고 자리도 밀지 않는다.
- `.mw-scroll-fade` CSS는 `useScrollEdges`와 함께 들어오므로 따로 import하지 않는다.
- 흐림 폭은 `--mw-fade-size`(기본 32px)로 바꾼다.

## `ProgressBar` (`src/ProgressBar.jsx`)

카드나 영역 맨 위에 붙는 3px 불확정 진행 막대다. 불러오는 동안 내용을 가리지 않고 보여 줄 때 쓴다. 앱마다 만든 `.plan-progress` 같은 막대 대신 이것을 쓴다.

```jsx
import { ProgressBar } from '@myworld/ui-common';

<section className="calendar-card" style={{ position: 'relative', overflow: 'hidden' }}>
  {loading && <ProgressBar label="일정 불러오는 중" />}
  …
</section>
```

- `role="progressbar"`와 `aria-busy="true"`를 갖는다. `label`이 스크린 리더 이름이다(기본 `불러오는 중`).
- 기본 `placement="top"`은 부모 맨 위에 겹쳐 붙으므로 부모에 `position: relative`를 준다. 부모 모서리가 둥글면 `overflow: hidden`도 줘야 막대 끝이 모서리 밖으로 나오지 않는다. 흐름 안에 놓으려면 `placement="inline"`.
- `prefers-reduced-motion: reduce`면 움직이지 않는 막대로 보인다. 설정이 바뀌면 바로 따라간다(`data-motion="static"|"animated"`).
- 막대 색은 `--mw-progress-color`(기본: 앱 `--color-primary`, 없으면 `--mw-color-text-secondary`), 높이는 `--mw-progress-height`로 바꾼다. 바탕은 막대 색을 `--mw-color-border`에 옅게 섞는다. `transform`만 움직여 레이아웃을 건드리지 않는다.

## `SegmentedControl` (`src/SegmentedControl.jsx`)

보기 전환이나 상태 필터처럼 하나만 고르는 칸 묶음이다. 앱마다 만든 `.kanban-segments`, 전체/활성/비활성 필터, 카드/간트 전환 대신 이것을 쓴다.

```jsx
import { SegmentedControl } from '@myworld/ui-common';

<SegmentedControl
  label="일정 상태"
  options={[
    { value: 'TODO', label: '할 일', count: 3 },
    { value: 'DOING', label: '진행 중', count: 1 },
    { value: 'DONE', label: '완료', count: 12 },
  ]}
  value={status}
  onChange={setStatus}
/>

<SegmentedControl
  label="보기"
  options={[{ value: 'card', label: '카드' }, { value: 'gantt', label: '간트' }]}
  value={view}
  onChange={setView}
  stretch
/>
```

- `radiogroup`과 `radio`(`aria-checked`)로 그린다. `ThemeModeControl`과 같은 방식이다. 고른 칸만 Tab으로 들어오고, 좌우(위아래) 화살표, Home, End로 옮기면 바로 고른다. 끝에서 넘기면 반대쪽 끝으로 돈다.
- `count`를 주면 이름 옆에 흐린 글자로 개수를 보인다. 개수는 화면 글자에 들어가므로 스크린 리더도 함께 읽는다. 개수 값은 서버나 상위에서 센 값을 그대로 넘긴다.
- 칸 높이는 44px이다. 칸이 많아 넘치면 묶음 안에서 가로로 넘긴다. `stretch`면 칸을 같은 폭으로 부모 폭에 채운다.
- 색은 `--mw-color-*` 토큰을 따라 라이트와 다크에서 함께 바뀐다. 고른 칸 글자색은 `--mw-segmented-accent`(기본: `--mw-color-primary-text`, 라이트 5.19:1·다크 5.58:1)로 바꾼다. 앱의 `--color-primary`(사용자 강조색)는 작은 글자라 쓰지 않는다.
- 글자를 키워 칸이 글보다 좁아질 것 같으면 글을 줄이거나 말줄임하지 않고 칸을 지킨 채 묶음 안에서 가로로 넘기며, 고른 칸이 보이는 자리로 온다(`src/segmentScroll.js`).
- 키 처리는 `rovingIndex(key, index, length, orientation)`(`src/rovingIndex.js`)에 있다. 직접 만드는 칸 묶음도 이 함수를 쓴다.

## `useMediaQuery` (`src/useMediaQuery.js`)

CSS 미디어 쿼리가 지금 맞는지를 boolean으로 돌려주는 훅이다. 화면 폭에 따라 prop을 바꿔야 할 때 앱마다 `matchMedia` 훅을 새로 만들지 않고 이것을 쓴다. CSS만으로 되는 일은 CSS 미디어 쿼리로 한다.

```jsx
import { SegmentedControl, useMediaQuery } from '@myworld/ui-common';

/* 480px 이하에서는 상태 필터를 폭에 채워 같은 폭 칸으로 놓는다 */
const narrow = useMediaQuery('(max-width: 480px)');

<SegmentedControl label="상태" options={STATUS_OPTIONS} value={filter} onChange={setFilter} stretch={narrow} />
```

- 첫 값은 `window.matchMedia(query).matches`이고, `matchMedia`가 없으면 `false`다.
- `change` 이벤트로 값을 바꾸고, 컴포넌트가 사라지면 구독을 뗀다. `query`가 바뀌면 다시 읽고 다시 구독한다.
- 구독 부분은 순수 함수 `matchesMediaQuery(query)`, `subscribeMediaQuery(query, onChange)`(해제 함수를 돌려준다, `src/mediaQuery.js`)에 있다. `prefersReducedMotion`, `watchReducedMotion`도 이 함수를 쓴다.

## `DatePicker` (`src/DatePicker.jsx`)

날짜와 시간 입력은 모두 이것을 쓴다. 네이티브 `<input type="date|datetime-local">`은 lint(`web-use-common-datepicker`)가 막는다.

```jsx
import { DatePicker } from '@myworld/ui-common';

<DatePicker
  mode="date"          /* 'date' 또는 'datetime'(30분 간격 시간 선택 포함) */
  selected={dateObj}   /* Date 또는 null */
  onChange={(date) => setDate(date)}   /* 조각을 모두 지우면 null */
  minDate={...}
  maxDate={...}
  locale="ko"          /* 생략하면 navigator.language로 판단. ko/en/ja/zh */
/>
```

- 색, 글꼴, 다크 모드는 각 앱 `index.css`의 `--color-*`, `--radius-*`, `--shadow-*` 토큰을 따른다(`src/datepicker.css`). 앱마다 토큰을 다르게 정의하면 DatePicker도 그 톤을 따른다.
- 언어를 추가하려면 `DatePicker.jsx`의 `LOCALE_OBJECTS`, `TIME_CAPTION_BY_LOCALE` 두 맵과 `src/datePickerLabels.js`의 `DATE_PICKER_LABELS_BY_LOCALE`에 항목을 넣는다.
- 달력 안팎의 접근성 이름(`aria-label`)은 모두 `locale`을 따른다. 이름은 `src/datePickerLabels.js` 한 표에 있고, 없는 로케일은 en이다.
  - 칸 밖: 조각 이름(ko `연도`·`월`·`일`·`시`·`분`, en `Year`·`Month`·`Day`·`Hour`·`Minute`), 달력 열기 버튼(ko `달력 열기`, en `Open calendar`).
  - 달력 안: 팝업 dialog(ko `날짜 선택`·`날짜와 시간 선택`, en `Choose Date`·`Choose Date and Time`), 이전·다음 달 버튼(ko `이전 달`·`다음 달`), 날짜 칸 앞말(ko `선택`·`선택 불가`), 날짜 목록 앞말(ko `달력`). 날짜 칸의 날짜 글자와 요일 이름은 date-fns 로케일로 적힌다.
  - react-datepicker의 dialog 이름은 바꿀 prop이 없어 `calendarContainer`로 같은 div를 다시 그린다.
  - 선택 알림과 달 넘김 알림은 로케일 문구의 `role="status"`(`aria-live="polite"`)다. 처음 그릴 때는 비어 있고, 달력에서 고른 뒤 ko `선택한 날짜: 2026년 11월 15일`(`datetime`이면 `… 15:00`까지, `formatSelectedAnnouncement`)을 읽는다. react-datepicker의 영어 `Selected date: …` 알림은 숨긴다.
  - 시각은 모든 로케일에서 24시간제다. 시간 목록(`timeFormat`, `TIME_LIST_FORMAT` `HH:mm`), 시 조각(0~23), 선택 알림(`hourCycle: 'h23'`)이 같다.
  - 같은 날짜를 다시 고르면 알림을 비웠다가 100ms 뒤 다시 채워 또 읽힌다. 조각 입력으로 값을 고치거나 지우면 알림을 비운다(조각은 자기 이름으로 읽힌다). 날짜만 칸은 react-datepicker가 같은 날짜에 `onChange`를 부르지 않아 공식 prop `allowSameDay`(`SAME_DAY_PICK_PROPS`)를 넘긴다. 규칙은 `src/selectedAnnouncer.js`(+ `selectedAnnouncer.test.js`, `sameDayPick.test.js`)에 있다.
  - 달력 머리와 달 넘김 알림의 연월은 로케일 어순을 따른다(`formatYearMonth`, `Intl.DateTimeFormat`: ko `2026년 11월`, en `November 2026`, ja·zh `2026年11月`). react-datepicker의 달 넘김 알림은 순서가 고정이라 숨기고 같은 자리에 다시 그린다. 날짜 목록(`role="listbox"`) 이름 뒤 연월(`달력 11월, 2026`)은 react-datepicker가 `MMMM, yyyy`로 고정해 아직 바꾸지 못한다.
- `withPortal`이 기본 `true`라 `overflow`가 걸린 모달 안에서도 잘리지 않는다.
- 입력은 연·월·일(`datetime`이면 시·분까지) 조각 input 여러 개다. 조각마다 `aria-label`로 로케일에 맞는 이름(ko `연도`·`월`·`일`·`시`·`분`)이 붙는다(placeholder는 이름이 되지 않는다).
- 손으로 고칠 때의 규칙(`src/segmentValue.js`, `segmentedDateInput.test.js`):
  - 조각이 다 차고 있는 날짜면 `onChange(Date)`, 모두 비면(스페이스나 글자로 지워도) `onChange(null)`이 불린다. 앱이 조각의 글자를 직접 읽지 않는다.
  - 값이 꼭 있어야 하는 칸은 `null`을 무시한다(`onChange={(d) => d && setDate(d)}`). 칸을 떠날 때 조각이 `selected`로 되돌아온다.
  - 덜 적었거나 없는 날짜인 채 칸을 떠나거나 Enter를 누르면 조각이 `selected`로 되돌아온다(이때 Enter는 폼을 보내지 않는다). 화면에 반쯤 빈 날짜가 남은 채 옛 값이 저장되지 않는다.
  - `onIncomplete`를 넘긴 칸만 되돌리지 않는다. 조각이 덜 적은 상태가 될 때마다 인자 없이 불린다. 넘기는 쪽이 덜 적었다고 알리고 그동안 저장을 막는다(plan 기프티콘 만료일 `ExpiryField.jsx`).
  - 찬 조각을 누르고 바로 숫자를 적으면 값이 바뀐다. 브라우저가 마우스를 떼며 고른 글자를 풀어도 다시 고른다.
- 키보드: Tab으로 달력 단추에 닿고 Enter나 Space로 연다. 포커스는 고른 날짜(없으면 오늘)로 가고, 화살표로 날짜, Home·End로 주의 처음과 끝, PageUp·PageDown으로 달(Shift와 함께면 해)을 옮기며 Enter나 Space로 고른다. Tab은 달력 안에서 돈다. 고르거나 Escape를 누르거나 바깥을 누르면 포커스가 달력 단추로 돌아온다. `datetime`은 날짜를 골라도 달력이 남으므로 Escape로 닫는다.
- 달력 단추와 달력 안 이전 달·다음 달 단추는 보이는 크기(28·30px, 480px 이하 40px)를 두고 `::before`로 누를 곳만 44px로 넓힌다. 조각이 달력 단추에 붙는 칸(넓은 화면의 plan 기프티콘·앨범)에서는 조각이 먼저라 달력 단추의 누를 곳이 그만큼 좁다. 조각(`.myworld-seg`)의 `z-index`를 없애면 조각의 끝을 눌렀을 때 달력이 열린다. 달력 단추 옆에 다른 단추를 놓을 때는 4px 이상 띄운다.
- 칸 이름과 오류는 아래 속성으로 붙인다. 넘기지 않은 속성은 붙지 않는다.
  - `aria-labelledby`: 칸 제목 `<label>`의 id. 조각을 감싼 div가 그 이름의 `role="group"`이 된다.
  - `aria-label`: 보이는 제목이 없을 때 쓰는 칸 이름. 역시 group 이름이 된다. 둘 다 없으면 group 역할도 붙지 않는다.
  - `id`: 첫 조각(연도) input에만 붙는다. `<label htmlFor={id}>`를 누르거나 `getElementById(id).focus()`를 부르면 연도 조각으로 간다.
  - `aria-invalid`: 모든 조각 input에 붙는다. 오류가 있으면 `'true'`(또는 `true`)를 넘긴다. 어느 조각에 포커스가 있어도 오류 상태가 읽힌다. 화면에는 조각마다가 아니라 칸 전체에 앰버(`--mw-color-warning`) 테두리 하나가 그려진다.
  - `aria-describedby`: 모든 조각 input에 붙는다. 오류 문구나 도움 문구의 id를 넘긴다.
  - `aria-invalid`·`aria-describedby`는 group에 달지 않는다. ARIA 1.2에서 group 역할의 `aria-invalid` 지원이 약하다. 앱에서 칸을 `role="group"`으로 따로 감싸지 않는다.
- 제목 연결 예. `htmlFor`는 라벨을 누르면 연도 조각으로 가게, `aria-labelledby`는 칸 묶음의 이름이 되게 한다.

  ```jsx
  <label id="due-label" htmlFor="due">마감일</label>
  <DatePicker
    id="due"
    aria-labelledby="due-label"
    aria-invalid={error ? 'true' : undefined}
    aria-describedby={error ? 'due-error' : undefined}
    selected={due}
    onChange={setDue}
  />
  ```

  사용 예: `apps/myworld-blog-ui-web/src/components/admin/PostEditor.jsx`의 발행일 칸.
- 달력이 열려 있으면 Escape로 닫히고 포커스가 달력을 연 자리(달력 버튼, 없으면 연도 조각)로 돌아온다. 감싼 모달은 같은 Escape로 닫히지 않는다. 판단은 `src/calendarEscape.js`에 있다.
- 실제 사용 예: `apps/myworld-plan-ui-web/src/App.jsx`의 `EventModal`.

## `SettingsPanel` (`src/SettingsPanel.jsx`)

서비스 설정 화면은 모두 이것을 쓴다. 서비스마다 같은 규격으로 설정을 내주고([`docs/reference/service-settings.md`](../../docs/reference/service-settings.md)), 각 앱의 운영 관리 화면과 관리자 포털이 같은 컴포넌트로 그린다.

```jsx
import { SettingsPanel } from '@myworld/ui-common';

<SettingsPanel
  title="댓글 설정"
  load={() => api.get('/api/v1/blog/admin/settings')}
  save={(key, value) => api.put(`/api/v1/blog/admin/settings/${key}`, { value })}
/>
```

- 항목의 `valueType`이 `INT`면 숫자 칸과 허용 범위, `YN`이면 누르면 바로 저장되는 스위치, 그 밖에는 글자 칸이다.
- 값 검사는 서버가 한다. 저장이 거절되면 서버 메시지를 그 항목 아래에 그대로 보인다.

## `useThemePreference`와 `ThemeModeControl` (`src/useThemePreference.js`, `src/ThemeModeControl.jsx`)

화면 테마(시스템/라이트/다크)는 계정 단위 설정이다. `GET /api/v1/users/me/preferences`의 `themeModeCd`(`SYSTEM`|`LIGHT`|`DARK`, 기본 `SYSTEM`)를 읽고, 바꾸면 `PUT`으로 `{ themeModeCd }`만 저장한다. 응답의 `darkModeYn`은 쓰지 않는다. 모든 앱이 이 훅으로 같은 값을 읽는다.

```jsx
import { useThemePreference, ThemeModeControl } from '@myworld/ui-common';

/* api: createApiClient 결과. 없으면 gatewayUrl로 직접 fetch한다 */
const { mode, resolved, setMode } = useThemePreference({ accessToken, api });
/* 또는 useThemePreference({ accessToken, gatewayUrl: GATEWAY_URL }) */

<ThemeModeControl mode={mode} onChange={setMode} />
```

- 반환값: `mode`는 계정 설정(`SYSTEM`|`LIGHT`|`DARK`), `resolved`는 실제 화면 값(`'light'`|`'dark'`), `setMode(mode)`는 바로 적용하고 서버에 저장한다.
- `<html>`에 늘 실제 값 `data-theme="light|dark"`와 `color-scheme`을 붙인다. 앱 CSS는 `[data-theme="dark"]`로 다크 토큰을 바꾼다. 앱이 따로 `data-theme`를 붙이던 코드는 이 훅을 쓰면 지운다.
- `SYSTEM`이면 `prefers-color-scheme`을 따르고, 시스템 설정이 바뀌면 바로 따라간다.
- 로그인 전(`accessToken`이 비어 있음)에는 서버를 부르지 않고 마지막 캐시 값(없으면 `SYSTEM`)으로 동작한다. 서버 호출이 실패하거나 `themeModeCd`가 없으면 `SYSTEM`으로 동작하고, 오류를 화면에 띄우지 않는다. 실패한 응답은 캐시를 바꾸지 않는다.
- 마지막 모드는 `localStorage`의 `mwThemeMode`에 캐시해, 다음 방문 때 서버 응답 전에 먼저 칠한다.
- 브라우저가 사이트 저장소를 막아 `window.localStorage` 접근이 `SecurityError`를 던지면(쿠키 전체 차단 등) 캐시 없이 `SYSTEM`으로 동작한다. 앱 코드에서 저장소를 읽을 때도 `window.localStorage`를 바로 쓰지 말고 `getSafeLocalStorage()`처럼 게터까지 `try`로 감싼다.
- `ThemeModeControl`은 시스템/라이트/다크 세 칸 `radiogroup`이다. 고른 칸만 Tab으로 들어오고 좌우 화살표, Home, End로 옮기면 바로 고른다. 칸 높이는 44px이다. `label`로 묶음 이름을 바꾼다.

### 첫 화면 깜빡임 줄이기

번들이 뜨기 전에 캐시 값으로 칠하려면 앱 `index.html`의 `<head>`, 스타일시트 앞에 인라인 스크립트를 넣는다. 내용은 `THEME_BOOT_SCRIPT`(키를 바꿨으면 `themeBootScript(storageKey)`)와 같다.

```html
<script>(function(){var m=null;try{m=localStorage.getItem("mwThemeMode");}catch(e){}try{var d=m==='DARK'||(m!=='LIGHT'&&window.matchMedia&&window.matchMedia('(prefers-color-scheme: dark)').matches);var t=d?'dark':'light';var r=document.documentElement;r.setAttribute('data-theme',t);r.style.colorScheme=t;}catch(e){}})();</script>
```

Vite 설정에서 넣고 싶으면 `transformIndexHtml`로 `THEME_BOOT_SCRIPT`를 `<head>`에 끼운다. CSP를 쓰는 앱은 이 스크립트의 해시를 허용 목록에 넣는다.

### 공통 색 토큰 (`src/themeTokens.css`)

훅이나 `ThemeModeControl`을 import하면 함께 들어온다. 앱 `index.css`의 `--color-*`와 겹치지 않게 `--mw-color-` 접두어를 쓴다. `data-theme`를 따르고, 속성이 아직 없으면 시스템 설정을 따른다. 대비는 WCAG 2.1 기준이다.

| 변수 | 쓰임 | 라이트 | 다크 |
|---|---|---|---|
| `--mw-color-bg-base` | 페이지 바탕 | `#f6f8fa` | `#0d1117` |
| `--mw-color-bg-surface` | 카드, 패널 | `#ffffff` | `#161b22` |
| `--mw-color-bg-raised` | 카드 안 강조 칸, 세그먼트 바탕 | `#eff2f5` | `#1c2128` |
| `--mw-color-border` | 테두리, 구분선 | `#d0d7de` | `#30363d` |
| `--mw-color-border-strong` | 테두리로 모양을 알려야 하는 조작 요소(입력칸, ui-common 대화상자의 보조 버튼)의 테두리. 앱 화면의 보조 버튼은 대부분 `border`(장식 구분선도 `border`) | `#818b98` (`bg-surface` 위 3.5:1, `bg-raised` 위 3.1:1) | `#6e7681` (`bg-surface` 위 3.8:1, `bg-raised` 위 3.5:1) |
| `--mw-color-text-primary` | 본문, 제목 | `#1f2328` | `#e6edf3` |
| `--mw-color-text-secondary` | 본문 보조 | `#424a53` | `#adbac7` |
| `--mw-color-text-muted` | 보조 글자, 캡션 | `#59636e` (흰 카드 위 6.1:1) | `#8b949e` (카드 `#161b22` 위 5.6:1, `#1c2128` 위 5.3:1) |
| `--mw-color-primary` | 주 버튼 바탕(글자는 `on-primary`) | `#0969da` (흰 글자 5.2:1) | `#1f6feb` (흰 글자 4.6:1) |
| `--mw-color-primary-hover` | 주 버튼 바탕, 마우스 올림 | `#0860ca` (흰 글자 5.9:1) | `#1158c7` (흰 글자 6.5:1) |
| `--mw-color-primary-active` | 주 버튼 바탕, 누름 | `#0550ae` (흰 글자 7.6:1) | `#0550ae` (흰 글자 7.6:1) |
| `--mw-color-on-primary` | primary 바탕 위 글자, 아이콘 | `#ffffff` | `#ffffff` |
| `--mw-color-primary-text` | 바탕 위 링크, 강조 글자 | `#0969da` (`bg-raised` 위 4.6:1, `bg-base` 위 4.9:1) | `#4493f8` (`bg-raised` 위 5.2:1, `bg-base` 위 6.1:1) |
| `--mw-color-warning` | 오류·실패 안내 글자, 테두리(앰버, 시세 상승 빨강과 구분) | `#8a5c00` (`bg-raised` 위 5.2:1) | `#d29922` (`bg-raised` 위 6.4:1) |
| `--mw-color-danger` | 삭제·탈퇴 같은 위험 동작 글자, 위험 버튼 바탕(글자는 `on-danger`) | `#cf222e` (`bg-raised` 위 4.8:1, 흰 글자 5.4:1) | `#ff7b72` (`bg-raised` 위 6.4:1, `#0d1117` 글자 7.5:1) |
| `--mw-color-danger-hover` | 위험 버튼 바탕, 마우스 올림 | `#a40e26` | `#ffa198` |
| `--mw-color-on-danger` | danger 바탕 위 글자. 다크 danger는 밝아서 흰 글자가 2.5:1이라 어두운 색 | `#ffffff` | `#0d1117` |

primary, primary-hover, primary-active는 버튼 바탕에만 쓰고 그 위 글자는 `on-primary`로 칠한다. 위험 버튼도 같아서 danger·danger-hover 바탕 위 글자는 `on-danger`다. 링크나 강조 글자처럼 바탕 위에 primary 색 글자를 쓸 때는 `primary-text`를 쓴다. 다크 `#1f6feb`를 어두운 바탕 위 글자로 쓰면 4.08:1이라 4.5:1에 모자란다. 대비는 `src/themeTokens.test.js`가 확인한다.

공통 입력칸 규칙: 공통 대화상자의 입력칸은 `border-strong` 테두리(입력 바탕 `bg-base` 위 라이트 3.24:1, 다크 4.12:1. 카드 `bg-surface` 위 라이트 3.45:1, 다크 3.77:1), `bg-base` 바탕, `text-primary` 글자, 라벨·안내는 `text-secondary`, `::placeholder`는 `text-muted`에 `opacity: 1`(`bg-base` 위 라이트 5.74:1, 다크 6.15:1)이고 포커스는 `primary-text` 2px 윤곽선을 2px 띄운다. 제출이 실패해 `aria-invalid="true"`인 입력칸은 테두리를 앰버 `warning`으로 바꾼다(`bg-base` 위 라이트 5.46:1, 다크 7.50:1. `bg-surface` 위 라이트 5.81:1, 다크 6.85:1). 앱 토큰(`--color-*`)은 쓰지 않는다. 아이콘 업로더 같은 다른 대화상자에 입력칸이 생기면 같은 규칙을 따른다.

## `Dialog` (`src/Dialog.jsx`)

앱 모달의 공통 틀. 앱마다 모달 틀을 새로 만들지 말고 이것을 쓴다(plan `PlanModal`, yuunnmy `Modal`은 이것을 감싼 얇은 래퍼다).

```jsx
import { Dialog } from '@myworld/ui-common';

<Dialog
  title="사진 지우기"
  onClose={close}
  busy={deleting}
  actions={(
    <>
      <button type="button" className="btn btn-secondary" disabled={deleting} onClick={close}>취소</button>
      <button type="button" className="btn btn-danger" disabled={deleting} onClick={remove}>지우기</button>
    </>
  )}
>
  <p>이 사진을 지울까요?</p>
</Dialog>
```

`describedBy`(선택): 본문 요소의 `id`를 주면 `role="dialog"`에 `aria-describedby`로 붙어, 화면 읽기가 열 때 제목과 본문을 함께 읽는다(확인 창처럼 본문이 짧은 경고일 때, WCAG 1.3.1·4.1.2). 주지 않으면 붙지 않아 지금과 같다. 본문 요소의 `id`는 `useId`로 만든다. 확인은 `src/dialogAria.test.js`.

- Props: `title`, `onClose`, `busy`, `actions`(오른쪽 정렬 버튼 줄. 폼 안에 버튼을 둘 때는 주지 않고 `children`에 그린다), `wide`, `closeButton`(머리 줄 ✕), `portal`(기본 `true`), `escapeCapture`(기본 `true`).
- 동작: `document.body`에 포털로 그리고 뒤 화면을 `inert`·`aria-hidden`으로 막는다. 열면 첫 입력칸(없으면 첫 포커스 대상)으로 포커스를 옮기고(자식이 `autoFocus`로 옮겼으면 그대로), Tab은 안에서 돌고, Escape·바탕 누름(누름과 뗌이 둘 다 바탕일 때만)·✕로 닫으면 연 자리로 돌아간다. 연 메뉴 항목이 사라졌으면 메뉴 묶음(`data-menu-root`)의 첫 버튼으로 간다.
- `busy`면 Escape·바탕 누름·✕로 닫지 않고(`closeUnlessBusy`), 빠진 포커스를 대화상자 자체에 두며, 숨은 `role="status"`가 "처리 중…"을 읽는다. 취소 버튼은 앱이 같이 막는다(`disabled` 또는 `aria-disabled`와 `closeUnlessBusy(onClose, busy)?.()`).
- 겹친 창: 열린 모달 겉 틀은 한 목록(`src/modalLayer.js`)에 쌓이고 맨 위만 Escape·바탕 누름에 반응하며, 맨 위의 형제를 막는다. `Dialog`로 그리지 않는 시트(plan 그날 창·사진 창)는 같은 훅 `useModalLayer`, `useModalEscape`, `useBackdropPress`, `trapTabIn`을 써서 같은 목록에 오른다. 공통 DatePicker의 팝업 칸(`#myworld-datepicker-portal`)은 형제여도 막지 않는다.
- `portal={false}`: 그 자리에 그리고 같은 부모의 형제만 막는다. 앱 루트 요소에 둔 CSS 변수(plan의 포인트 색 `--color-primary`)를 물려받아야 할 때 쓴다.
- `escapeCapture={false}`: Escape를 capture가 아니라 버블 단계에서 받고, 창 안 팝업(달력 등)이 먼저 쓴 Escape(`defaultPrevented`)로는 닫지 않는다. 창 안에 DatePicker가 있으면 준다.
- 모양: `src/dialog.css`의 `myworld-dialog-*` 클래스와 `--mw-color-*` 토큰. 바탕 `z-index`는 200(공통 헤더 100 위, DatePicker 팝업 300 아래). 앱마다 다른 크기는 변수로 바꾼다: `--mw-dialog-width`(440px), `--mw-dialog-wide-width`(540px), `--mw-dialog-padding`(22px), `--mw-dialog-padding-compact`(720px 이하, 18px), `--mw-dialog-border`(없음), `--mw-dialog-title-gap`(16px). 그림자는 앱의 `--shadow-modal`을 따르고 없으면 그리지 않는다. 글자색은 물려받는다.
- 확인: `src/modalLayer.test.js`(층 쌓기, busy, z-index), `src/modalFocus.test.js`(포커스·Escape·바탕 누름 판단).

`WithdrawalDialog`와 `IconUploader`는 아직 `Dialog`를 쓰지 않는다. 폼 자체가 대화상자이고(`<form role="dialog">`), 제출 실패 뒤 포커스(`focusAfterFailure`)·처리 뒤 포커스(`needsFocusAfterBusy`)와 버튼 모양이 `Dialog`와 달라 옮기면 7개 앱의 탈퇴·아이콘 창 동작이 바뀔 수 있다. 같은 modalFocus 도우미를 쓴다.

## `AuthorizedImage`와 `useAuthorizedImage` (`src/AuthorizedImage.jsx`, `src/useAuthorizedImage.js`)

`Authorization` 헤더가 필요한 이미지. `<img src>`는 헤더를 못 붙이고 `createApiClient`는 JSON이 아닌 응답을 `null`로 돌려주므로 이것을 쓴다.

```jsx
import { AuthorizedImage } from '@myworld/ui-common';

<AuthorizedImage url={`${GATEWAY_URL}${photo.url}`} accessToken={accessToken} alt={photo.caption} className="photo-thumb" />
```

- `useAuthorizedImage(url, accessToken)`은 fetch → blob URL로 받아 `{ src, type, failed }`를 준다. url·토큰이 바뀌거나 화면에서 사라지면 요청을 중단(`AbortController`)하고 blob URL을 revoke한다. 401이어도 재발급하지 않는다(같은 화면의 JSON 호출이 토큰을 갱신하면 `accessToken`이 바뀌어 다시 받는다). 실패해도 예외를 던지지 않는다.
- `AuthorizedImage`는 받는 중이면 빈 자리, HEIC·HEIF면 "이 브라우저에서는 미리보기를 볼 수 없는 형식(HEIC)이에요", 받지 못했거나 그리지 못하면(img `onError`) "사진을 불러오지 못했어요" 자리를 보인다. 자리에는 짧은 글(`myworld-photo-placeholder-short`)과 긴 글(`-long`)이 함께 있고 기본은 짧은 글만 보인다. 넓은 칸은 앱 CSS가 긴 글로 바꾼다. 긴 글은 `aria-label`·`title`로도 준다. 크기는 `className`으로 앱이 정한다(자리에도 같은 클래스가 붙는다).
- `placeholder="blank"`: 글 없이 빈 자리(`aria-hidden`)만 보인다. 달력 칸처럼 작은 장식 사진에 쓴다.
- 판단(`fetchAuthorizedBlob`, `previewState`, `isHeifType`)은 `src/authorizedImage.js`, 확인은 `authorizedImage.test.js`.

## `WithdrawalDialog` (`src/WithdrawalDialog.jsx`)

회원 탈퇴 확인 창. `document.body`에 포털로 그리고, 열린 동안 뒤 화면(body의 다른 자식)에 `inert`와 `aria-hidden="true"`를 붙였다가 닫으면 원래대로 되돌린다. 포커스는 열 때 안으로(안내를 받으면 첫 입력칸) 들어가고, Tab·Shift+Tab은 안에서 돌고, Escape(처리 중이 아닐 때)·취소로 닫으면 연 자리로 돌아간다. 연 메뉴 항목이 사라졌으면 남은 가장 가까운 조상의 첫 버튼(더보기 버튼)으로 간다. 포커스·inert 판단은 `src/modalFocus.js`(+ `modalFocus.test.js`)에 있다. `FOCUSABLE`, `initialFocusIndex`, `trapTabIndex`, `inertSiblings`, `returnFocusTarget`, `handleModalEscape`, `createBackdropPress`, `focusableIn`, `trapTabIn`은 `index.js`로 내보내 `Dialog`와 앱 시트(plan 그날 창, 사진 창)도 같은 규칙을 쓴다. 바탕 누르기 규칙: 누름(mousedown)과 뗌(mouseup)이 둘 다 바탕 자체에서 일어난 뒤의 click에서만 닫는다. 카드 안에서 시작해 바탕에서 떼거나 바탕에서 시작해 카드에서 떼는 끌기, 처리 중(제출·업로드)의 누름은 닫지 않는다(`createBackdropPress`, 모달마다 `useState(createBackdropPress)`로 하나). Escape는 window capture에서 받아 `stopImmediatePropagation`으로 멈추므로, 겹친 창은 맨 위 창만 `handleModalEscape`를 부르면 리스너 등록 순서와 상관없이 맨 위 한 겹만 닫힌다.

오류 문구는 앰버(`--mw-color-warning`) 글자 앞에 `aria-hidden` ! 아이콘을 붙이고, 탈퇴 버튼은 `--mw-color-danger` 바탕에 `--mw-color-on-danger` 글자다(비활성은 흐리게 하지 않고 `bg-raised` 바탕·`text-muted` 글자). 입력칸은 위 공통 입력칸 규칙을 따른다(`border-strong` 테두리, `text-muted` placeholder). 입력칸 포커스는 `primary-text` 2px 윤곽선을 2px 띄워 보인다. 버튼은 `IconUploader`와 같은 규칙이다: 누름 영역 높이 44px 이상(`min-height`, 글자 크기는 그대로), 보조 버튼(취소)은 `bg-surface` 바탕·`border-strong` 테두리(3:1 이상)·`text-primary` 글자에 마우스 올림 `bg-raised`, 키보드 포커스는 `primary-text` 2px 윤곽선. 카드 바탕도 `--mw-color-bg-surface`라 두 창의 보조 버튼이 같아 보인다(`src/dialogButtons.test.js`). 제출이 실패하면 처리 중 비활성으로 body에 빠졌던 포커스를 비밀번호 입력(없으면 확인 문구 입력, 그것도 없으면 `tabIndex=-1` 오류 문구)으로 되돌린다(`modalFocus.js`의 `focusAfterFailure`). 제출 오류 문구는 `role="alert"`로 읽히고, 그 입력은 `aria-invalid`와 오류 문구를 가리키는 `aria-describedby`를 갖는다. 입력을 고치면 `aria-invalid`는 바로 풀리고 오류 문구는 다음 제출까지 남는다. 제목·오류 문구 `id`는 `useId`로 만든다. 처리 중에는 대화상자에 포커스를 둔다: 제출 직전 입력·버튼이 disabled가 되기 전에 포커스를 `tabIndex=-1`인 대화상자 자체로 옮기고(`holdFocusOnDialog`), 화면에 안 보이는 `role="status"`가 "처리 중…"을 읽는다. 확인은 `src/withdrawalDialog.test.js`.

Escape는 `handleModalEscape`가 window capture 단계에서 받아 전파를 멈춘다. 그래서 모달 안에 Escape를 스스로 받는 요소(드롭다운 등)를 넣으면 그 요소는 Escape를 받지 못한다. 넣을 때는 그 요소가 열려 있는지 먼저 보고 부른다.

## `IconUploader` (`src/IconUploader.jsx`)

앱 아이콘 업로드 창. 바탕·카드·헤더·버튼 스타일을 `src/iconUploader.css`의 `myworld-icon-uploader-*` 클래스와 `--mw-color-*` 토큰으로 스스로 가지므로 앱 CSS(`.modal`, `.btn-*`)가 필요 없고, 대화상자 동작(포털, 뒤 화면 `inert`, 포커스 가두기·복귀, Escape, `aria-labelledby`, ✕의 `aria-label`)과 앰버 오류 문구는 `WithdrawalDialog`와 같다. 처리(업로드·삭제) 중에는 대화상자에 포커스를 둔다: 시작 직전 포커스를 대화상자 자체로 옮기고, 끝나면 이미지 선택 버튼으로 보낸다(`needsFocusAfterBusy`). 처리 중에는 Escape·바탕 누름·✕로 닫히지 않고 ✕도 disabled다. ✕ 누름 영역은 44x44px이고, 비활성 버튼은 탈퇴 창과 같이 보조 버튼은 `opacity: 0.5`, 적용하기는 흐리지 않고 `bg-raised` 바탕·`text-muted` 글자다. 확인은 `src/iconUploader.test.js`.

## `createApiClient`와 `ApiError` (`src/api/client.js`)

실패 응답은 `ApiError`(`status`, `code`, `detail`, `traceId`, `fields`)로 던진다. `fields`는 ProblemDetail의 필드별 오류(`errors` 또는 `fields`)를 `{ 필드: 메시지 }`로 맞춘 객체이고, 없으면 빈 객체다. Go의 맵과 Spring의 `[{ field, message }]` 배열을 모두 받는다(예: `err.fields.title`을 입력칸 아래에 보인다).

## 로그인 세션 (`useAuthSession`, `LoginRequired`)

`useAuthSession(gatewayUrl)`은 `{ accessToken, checking, isLoggedIn, loginStalled, loginUnverified, retryLogin, api, refresh, expire, logout }`을 돌려준다. 토큰은 SSO silent 로그인(`/api/v1/auth/silent`, refresh 쿠키)으로 받아 메모리에만 둔다. 로그인 화면(auth-ui)은 돌려보내는 주소에 토큰을 붙이지 않는다. 옛 auth-ui와 섞여 배포되는 동안을 위해 주소에 `accessToken`이 있으면 아직 읽고 바로 지운다(없애는 때와 할 일은 `docs/explanation/jwt-security.md` 4.4).

`logout()`은 서버 로그아웃(`serverLogout`)이 됐을 때만(2xx, 이미 로그아웃된 401) 토큰을 비우고 `true`를 돌려준다. 503은 `Retry-After`(없으면 1초, 길어도 5초) 뒤 한 번 다시 보낸다. 그래도 안 되거나, 네트워크 오류거나, 요청 하나가 20초 안에 응답하지 않아 끊으면 토큰을 그대로 두고 `showToast(LOGOUT_FAILED_MESSAGE, { persist: true })`("로그아웃하지 못했어요. 다시 시도해 주세요.")를 띄운 뒤 `false`를 돌려준다. 요청 중에 다시 부르면 새로 보내지 않고 같은 결과를 기다린다. 다시 시도하면 앞의 실패 안내를 치운다.

`AppHeader`의 `moreActions`는 `onClick`이 돌려준 Promise가 끝날 때까지 메뉴를 연 채로 두고 그 버튼의 글자를 `pendingLabel`(로그아웃은 "로그아웃하는 중…")로 바꾼다. `disabled`가 아니라 `aria-disabled`·`aria-busy`라 포커스는 버튼에 남고, 다시 눌러도 요청은 한 번이다. 기다리는 동안 메뉴를 닫아도 요청은 이어지고, 다시 열면 진행 중으로 보인다. `false`로 끝나거나 실패하면 버튼이 풀리고 메뉴와 포커스는 그대로다. 그 밖에는 메뉴를 닫는다. 공통 헤더가 없는 화면의 버튼은 `usePendingActions()`(`pendingKeys`, `isRunning(key)`, `run(key, action)`)와 `PendingStatus`(늘 그려 두는 숨은 `role="status"` 칸)로 같은 동작을 만든다(yuunnmy `LogoutButton`). 확인은 `src/pendingActions.test.js`, `src/auth/logout.test.js`.

### 로그인을 확인하지 못하면

silent의 결과는 셋이고, 로그아웃으로 보는 것은 "끝남"뿐이다(`src/silentAuth.js`).

| 결과 | 언제 | `refresh()` |
|---|---|---|
| 토큰 | 2xx와 `accessToken` | 토큰으로 풀린다 |
| 끝남 | 401, 그리고 408과 429를 뺀 다른 4xx | `null`로 풀린다 |
| 확인 못 함 | 408, 429, 5xx, 네트워크 오류, 10초 넘게 답 없음, 깨진 본문, 토큰 없는 2xx | `ApiError`(`code` `LOGIN_UNVERIFIED`)로 거절된다 |

- 쓰던 중(토큰이 있음)에 확인하지 못하면 토큰과 화면을 그대로 둔다. 401을 받은 요청은 "로그인을 확인하지 못했어요. 잠시 뒤 다시 시도해 주세요."가 든 `ApiError`로 끝나고, 다음 요청 때 다시 확인한다. 이 오류의 `status`는 서버가 준 값이 아니라 잠깐의 실패를 뜻하는 503이다.
- 처음 열 때 확인하지 못하면 `loginUnverified`가 `true`다. 망이 돌아오거나(`online`) 화면으로 돌아오면(`visibilitychange`) 스스로 다시 확인하고, `retryLogin()`으로도 다시 확인한다. 그동안 `loginUnverified`와 `checking`이 함께 `true`다. 확인이 25초를 넘기면(429의 `Retry-After`를 기다리는 때 등) 답을 받기 전에도 `loginUnverified`가 되고, 확인은 뒤에서 이어져 늦게 온 답을 그대로 받는다. 로그인 없이 보는 화면(home, 블로그 글)은 이 값을 보지 않는다.
- 스스로 다시 보내는 것은 1초, 3초, 8초 뒤(저마다 최대 30% 늘려 흩는다)이고, 첫 요청을 보낸 때부터 25초 안에만 한다. 25초가 지나면 분명한 답을 받을 때까지 부를 때마다 한 번씩만 보낸다. 429는 그 대신 `Retry-After`만큼(읽을 수 없으면 10초, 길어도 60초) 기다린다.
- 429를 받고 `Retry-After`가 지나기 전에 다시 부르면 요청을 보내지 않고 바로 거절된다.
- 안내: 확인이 4초를 넘기면 "로그인 확인 중…"이 "연결이 늦어지고 있어요. 조금만 기다려 주세요."가 된다(`useSlowCheck`). "다시 시도"를 누른 동안 단추는 "확인 중"이고(요청 없이 바로 실패해도 적어도 0.5초, 확인이 되면 기다리지 않는다), 또 안 되면 본문이 "아직 연결되지 않아요. 잠시 뒤 다시 시도해 주세요."가 되며 실패할 때마다 `PendingStatus`가 읽어 준다(`useRetryNotice`). `LoginRequired`를 쓰지 않는 화면도 두 훅을 쓴다.
- 동시에 여러 곳(API 요청, 화면 첫 확인, 실시간 연결)이 불러도 나가는 요청은 하나다.
- 앱이 직접 여는 연결은 `refresh()`가 거절되면 연결만 끊긴 것으로 다루어 다시 붙고, `null`일 때만 멈춘다. 거절을 `null`로 바꿔 삼키지 않는다.

확인은 `src/silentAuth.test.js`(분류, 재시도, 쓰던 중)와 `src/auth/loginUnverified.test.js`(처음 열 때).

### 잠깐 뜨는 안내 (`showToast`)

`showToast`는 화면 위에 잠깐 뜨는 안내이고, notify·auth-ui의 `Notice`는 칸 옆이나 본문 안에 자리를 차지하고 남는 안내 줄이다. 칸을 고쳐야 하는 오류는 안내 줄에, 화면의 어느 칸에도 속하지 않는 알림은 toast에 쓴다.

- `showToast(message, { persist })`(`src/toast.js`)는 `role="alert"` 안내를 하나 띄우고 8초 뒤나 닫기 버튼으로 지운다. `persist: true`면 닫을 때까지 남는다(다시 해야 하는 실패). `dismissToast()`는 떠 있는 것을 지운다.
- 자리: 넓은 화면은 아래 가운데, 720px 이하는 위쪽(헤더나 열린 더보기 메뉴 바로 아래)이라 아래에 붙은 버튼을 가리지 않는다.
- 모달이 열려 있으면 맨 위 대화상자 안에 그려(`hostToastIn`) Tab으로 닿는다. Escape와 포커스 복귀는 모달의 것 그대로다. 닫기 버튼에 포커스가 오면 안내 글도 읽힌다. `useModalLayer`를 쓰지 않는 새 모달은 뒤 화면을 막기 전에 `hostToastIn`을 부른다.
- 마우스나 포커스가 안내 위에 있는 동안은 지우지 않고, 벗어나면 8초를 다시 센다. 지울 때 포커스가 안내 안에 있으면 띄울 때 포커스가 있던 요소로 돌려준다(없어졌거나 disabled면 헤더의 더보기 버튼, 그것도 없으면 화면의 첫 포커스 대상). 확인은 `src/toastElement.test.js`.

### 로그인한 사용자가 바뀌면

`refresh()`(API 클라이언트의 401 처리와 앱의 실시간 연결이 함께 쓴다)로 받은 토큰의 사용자(`sub`)가 앞 토큰과 다르면 앱의 첫 화면(`/`)을 새로 불러온다. 앱이 따로 할 일은 없다.

- 새 토큰은 쓰지 않고 토큰을 비운다. `accessToken`은 빈 값, `checking`은 `true`가 되어 앱은 화면을 거두고, `isLoggedIn`에 묶인 실시간 연결은 끊긴다. 그 뒤로 `refresh()`는 새 토큰을 주지 않는다.
- 401을 받은 요청은 읽기든 쓰기든 다시 보내지 않는다. 성공이나 오류로 끝나지 않고 페이지와 함께 사라지므로 앱의 오류 안내도 뜨지 않는다. 동시에 401을 받은 요청이 여럿이어도 새로 불러오기는 한 번이다.
- 저장하지 않은 내용이 있을 때 앱이 띄우는 떠나기 확인(`beforeunload`)은 이 이동에서만 묻지 않는다.
- 새로 연 화면은 "다른 계정으로 로그인되어 화면을 새로 열었어요."를 `showToast`로 한 번 알린다. "다시 로그인" 안내(`LoginRequired`의 `stalled`, 블로그 운영 관리)가 보이면 치운다.
- 10초 안에 또 바뀌면 새로 불러오지 않는다. 401을 받은 요청은 `ApiError`(401)로 끝난다. 토큰을 비우고 주소를 `/`로 바꾼 뒤 `loginStalled`를 `true`로 두어 `LoginRequired`의 "다시 로그인" 안내를 보인다.
- 표시는 sessionStorage의 `myworld.userChangedAt`(시각)과 `myworld.userChangedNotice`(값 `1`)다. 토큰이나 사용자 정보는 넣지 않는다. sessionStorage를 쓸 수 없으면 알림과 10초 막음 없이 새로 불러온다.
- 앞 토큰이 없거나 어느 한쪽의 `sub`를 읽지 못하면 바뀐 것으로 보지 않는다. 같은 사용자의 갱신은 화면을 새로 불러오지 않아 쓰던 글이 그대로 남는다.
- 한계: 탭은 토큰을 갱신할 때에야 사용자가 바뀐 것을 안다. 그때까지는 앞 화면이 그대로 보인다.

판단은 `src/auth/session.js`(`createRefresh`, `reopenForChangedUser`)와 `src/auth/jwt.js`(`isDifferentUser`), 확인은 `src/auth/userChanged.test.js`.

### `LoginRequired`

로그인이 필요한 앱은 토큰이 없을 때 `LoginRequired`를 그린다.

```jsx
if (checking || !isLoggedIn) {
  return (
    <LoginRequired checking={checking} stalled={loginStalled} unverified={loginUnverified} onRetry={retryLogin}
                   onLogin={() => redirectToLogin(AUTH_UI_URL, returnTo)} />
  );
}
```

- `checking`: "로그인 확인 중…"(`role="status"`). silent는 보통 금방 끝나므로 0.4초 뒤에 나타난다.
- `stalled`(`loginStalled`): 로그인 화면에서 막 돌아왔는데도 silent가 분명히 거절되었거나(쿠키를 막은 브라우저 등), 10초 안에 사용자가 두 번 바뀌었다. 로그인 화면으로 다시 보내지 않고 안내와 "다시 로그인" 버튼(44px 이상, `primary` 바탕·`on-primary` 글자)만 보인다. 자동으로 보내면 로그인 화면과 끝없이 오간다.
- `unverified`(`loginUnverified`): 로그인했는지 모른다. 로그인 화면으로 보내지 않고 "연결하지 못했어요"와 "다시 시도" 버튼(`onRetry`)을 보인다. 다시 확인하는 동안에는 안내를 둔 채 버튼만 "확인 중"(`aria-disabled`)이 된다.
- 셋 다 아니면 `onLogin`을 한 번 부른다.

"막 돌아왔다"는 `redirectToLogin`이 떠나기 전에 sessionStorage에 남기는 표시(`myworld.loginReturn`, 값 `1`. 토큰이나 사용자 정보 없음)로 안다. 표시는 한 번 읽으면 지운다. sessionStorage를 쓸 수 없으면(쿠키를 막은 브라우저) 표시가 있는 것으로 본다. 판단은 `src/auth/session.js`, 확인은 `src/auth/session.test.js`. 로그인이 필요 없는 화면(home, 블로그 글)은 `LoginRequired`를 쓰지 않고, 화면 일부만 막는 곳(블로그 운영 관리)은 `loginUnverified`와 `loginStalled`를 보고 자기 안내를 그린다. 문구는 `LOGIN_UNVERIFIED_TITLE`·`LOGIN_UNVERIFIED_BODY`와 `LOGIN_STALLED_TITLE`·`LOGIN_STALLED_BODY`를 같이 쓰고, `loginStalled` 안내를 보일 때 `dismissToast()`를 부른다.

## 그 밖의 컴포넌트

`OnboardingGuide`(말풍선 폭과 자리는 `src/onboardingPosition.js`가 화면(visualViewport) 좌우·위아래 여백 12px 안으로 자른다. 480px 이하는 화면 폭 - 24px, 넘으면 300px. 확인은 `onboardingPosition.test.js`), `SegmentedDateInput`, `ThemeColorPicker`, `useAccentColor`, `silentAuth`, `theme`가 있다. 쓰기 전에 `index.js`의 export와 소스를 읽는다.

## 의존성을 추가할 때

특정 컴포넌트만 쓰는 무거운 라이브러리를 넣으면 그 컴포넌트를 안 쓰는 앱 번들에도 딸려 갈 수 있다. `package.json`의 `sideEffects`(CSS와 `src/toast.js`만) 덕분에 지금은 트리셰이킹되지만, 새 컴포넌트를 추가한 뒤에는 관련 없는 앱(예: `myworld-invest-ui-web`)을 빌드하고 번들 JS에 그 라이브러리 문자열이 없는지 `grep`으로 확인한다.

CSS를 부르면서 다른 파일을 다시 내보내기만 하는 js(지금은 `src/toast.js`)는 `sideEffects`에 이름을 적는다. 적지 않으면 Rollup이 그 파일을 건너뛰어 프로덕션 빌드에서만 CSS가 빠지고, dev 서버에서는 드러나지 않는다. `verify.sh web`이 빌드 바로 뒤에 `scripts/check-built-css.mjs`로 본다: 빌드한 JS가 이 패키지 CSS의 클래스를 쓰는데 빌드한 CSS에 규칙이 없으면 떨어진다. 짝은 CSS 파일에서 읽으므로 새 CSS 파일을 더해도 고칠 목록이 없다.
