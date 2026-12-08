# @myworld/ui-common

모든 프론트엔드 앱이 workspace 의존성으로 쓰는 공통 UI 패키지다. 아래 요소가 필요하면 직접 만들거나 새 라이브러리를 붙이지 말고 여기 것을 쓴다. 없는 것이 여러 앱에서 필요해지면 여기에 추가한다.

## `AppHeader` (`src/Header.jsx`)

서비스 전환 메뉴, 로고, 다크 모드 토글이 들어간 공통 헤더다. 새 서비스를 메뉴에 보이게 하려면 `SERVICES` 배열에 항목을 추가한다.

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
