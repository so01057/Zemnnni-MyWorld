# @myworld/ui-common

모든 프론트엔드 앱이 workspace 의존성으로 쓰는 공통 UI 패키지다. 아래 요소가 필요하면 직접 만들거나 새 라이브러리를 붙이지 말고 여기 것을 쓴다. 없는 것이 여러 앱에서 필요해지면 여기에 추가한다.

## `AppHeader` (`src/Header.jsx`)

서비스 전환 메뉴, 로고, 다크 모드 토글이 들어간 공통 헤더다. 새 서비스를 메뉴에 보이게 하려면 `SERVICES` 배열에 항목(`key`, 한 글자 `mark`, `name`, `href`)을 추가한다.

서비스 전환 메뉴는 꾸밈 없이 둔다. 중립 테두리 아이콘 버튼, 이름과 단색 글자 표시만 있는 목록, 현재 서비스는 굵은 글자와 체크다. 그라디언트, 이모지, 소개 문구, 튀는 애니메이션을 넣지 않는다. 버튼은 `aria-haspopup`, `aria-expanded`를 갖고, Escape로 닫으면 포커스가 버튼으로 돌아온다. 항목 높이는 44px이다.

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

## `DatePicker` (`src/DatePicker.jsx`)

날짜와 시간 입력은 모두 이것을 쓴다. 네이티브 `<input type="date|datetime-local">`은 lint(`web-use-common-datepicker`)가 막는다.

```jsx
import { DatePicker } from '@myworld/ui-common';

<DatePicker
  mode="date"          /* 'date' 또는 'datetime'(30분 간격 시간 선택 포함) */
  selected={dateObj}   /* Date 또는 null */
  onChange={(date) => setDate(date)}
  minDate={...}
  maxDate={...}
  locale="ko"          /* 생략하면 navigator.language로 판단. ko/en/ja/zh */
/>
```

- 색, 글꼴, 다크 모드는 각 앱 `index.css`의 `--color-*`, `--radius-*`, `--shadow-*` 토큰을 따른다(`src/datepicker.css`). 앱마다 토큰을 다르게 정의하면 DatePicker도 그 톤을 따른다.
- 언어를 추가하려면 `DatePicker.jsx`의 `LOCALE_OBJECTS`, `HEADER_PATTERN_BY_LOCALE`, `TIME_CAPTION_BY_LOCALE` 세 맵에 항목을 넣는다.
- `withPortal`이 기본 `true`라 `overflow`가 걸린 모달 안에서도 잘리지 않는다.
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

## 그 밖의 컴포넌트

`IconUploader`, `OnboardingGuide`, `SegmentedDateInput`, `ThemeColorPicker`, `useAccentColor`, `silentAuth`, `theme`가 있다. 쓰기 전에 `index.js`의 export와 소스를 읽는다.

## 의존성을 추가할 때

특정 컴포넌트만 쓰는 무거운 라이브러리를 넣으면 그 컴포넌트를 안 쓰는 앱 번들에도 딸려 갈 수 있다. `package.json`의 `"sideEffects": ["*.css"]` 덕분에 지금은 트리셰이킹되지만, 새 컴포넌트를 추가한 뒤에는 관련 없는 앱(예: `myworld-invest-ui-web`)을 빌드하고 번들 JS에 그 라이브러리 문자열이 없는지 `grep`으로 확인한다.
