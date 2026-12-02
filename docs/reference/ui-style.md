# 구글 & 토스 스타일 통합 디자인 가이드 (Google & Toss Style Guide)

> [!NOTE]
> 본 가이드는 **Google(Material Design)의 직관성/신뢰성**과 **Toss(극단적 미니멀리즘)의 친근함/여백**을 융합하여 `myworld` 프로젝트 전반(Web 및 Mobile)에 일관되게 적용할 수 있도록 정리한 디자인 시스템 규격서입니다.

---

## 1. 디자인 코어 가치 (Design Core Values)

| 브랜드 | 핵심 철학 | 핵심 UI 특징 |
| :--- | :--- | :--- |
| **Google** | **Material Design** | 명확한 레이어(계층구조), 정돈된 그리드, 직관적인 아이콘, 높은 가독성 |
| **Toss** | **Extreme Minimalism** | 압도적인 여백(Spacing), 둥글둥글하고 친근한 모서리(Radius 16px~24px), 텍스트 중심의 시원한 정보 전달 |

---

## 2. 디자인 토큰 시스템 (Design Tokens)

### 2.1. 컬러 팔레트 (Color Palette)

배경은 완전한 화이트 또는 매우 밝은 그레이를 베이스로 하며, 중요 포인트 요소에만 브랜드 메인 컬러를 적용합니다.

```ini
# Primary / Point Colors
--color-toss-blue:    #3182F6    /* 선명하고 신뢰감을 주는 토스 대표 블루 */
--color-google-blue:  #1A73E8    /* 격식 있고 안정적인 구글 대표 블루 */

# Base Backgrounds
--color-bg-base:      #F9FAFB    /* 토스 스타일의 밝고 부드러운 회색 배경 */
--color-bg-surface:   #FFFFFF    /* 카드, 컨테이너 등의 순백색 표면 */

# Text Colors (Toss Cool Gray Scale)
--color-text-primary:   #191F28  /* 가독성이 뛰어난 짙은 먹색 */
--color-text-secondary: #4E5968  /* 설명 및 부제목용 부드러운 회색 */
--color-text-muted:     #8B95A1  /* 비활성 텍스트 및 캡션용 */

# Borders & Dividers
--color-border-subtle:  #E5E8EB  /* 토스 피드 스타일의 아주 연한 회색 테두리 */
--color-border-hover:   #D1D6DB  /* 마우스 오버 시 테두리 피드백 */

# System Status Colors
--color-success:      #23C96E    /* 토스 그린 */
--color-danger:       #F04438    /* 토스 레드 */
--color-warning:      #F2AB28    /* 토스 옐로우 */
```

### 2.2. 타이포그래피 (Typography)

* **추천 폰트**: `Pretendard` 또는 `Inter` (Sans-serif 계열 고딕)
* **글자 두께 (Weight)**:
  * **Bold (`700`)**: 대제목, 강조 타이틀
  * **SemiBold (`600`)**: 카드 타이틀, 버튼 텍스트, 중간 강조
  * **Medium/Regular (`400/500`)**: 본문, 일반 문구
* **CSS 자간 설정**: `letter-spacing: -0.02em;` (자간을 미세하게 줄여 시각적인 단단함을 부여함)
* **행간 (Line Height)**: 본문 기준 `1.5` ~ `1.6` 수준 확보

### 2.3. 여백 & 라운딩 (Spacing & Border Radius)

* **시원한 여백**: 컴포넌트 내부 패딩 및 외부 마진을 넓게 설정합니다.
  * 카드 내부 여백: `24px` ~ `32px`
  * 컴포넌트 간 간격: `24px`, `32px`, `48px`
* **둥근 모서리 (Border Radius)**:
  * 버튼 / 소형 입력 필드: `12px` 또는 `16px`
  * 토스풍 대형 카드 / 레이아웃: `24px`

### 2.4. 그림자 & 입체감 (Elevation / Shadows)

인위적인 진한 그림자는 배제하고, 부드럽고 가벼운 그림자를 사용합니다.

```css
/* 토스 스타일 부드러운 카드 그림자 */
--shadow-toss-card: 0 4px 16px 0 rgba(0, 0, 0, 0.04);

/* 구글 스타일 살짝 플랫한 그림자 */
--shadow-google-flat: 0 1px 2px 0 rgba(60, 64, 67, 0.1), 0 2px 6px 2px rgba(60, 64, 67, 0.15);
```

### 2.5. 다크 모드 표준 기준 (Dark Mode Standards)

구글과 토스는 다크 모드에서 단순 검은색(`black`)이 아닌 입체감이 느껴지는 **어두운 그레이/블루 톤**을 활용하여 시각적 완성도와 피로감을 최적화합니다.

1. **배경색 대비 (Elevation)**
   - 가장 낮은 밑바탕 배경은 더 어둡게(`#0F172A` 등) 처리하고, 그 위에 올라가는 카드/서페이스 영역은 한 단계 밝은 색(`#1E293B` 등)을 써서 계층 구조(Elevation)를 보장합니다.
2. **명도 조정**
   - 텍스트 색상은 눈부심이 덜하도록 완전한 순백색(`#FFFFFF`) 대신 미세하게 톤다운된 밝은 회색(`#F8FAF0` 또는 `#E2E8F0`)을 사용합니다.
3. **포인트 컬러 생동감 유지**
   - 토스 블루(`#3182F6`)는 다크 모드에서도 원색의 활력을 유지하되, 지나치게 눈이 부시지 않도록 배경과의 명도 대조를 조율합니다.
```

---

## 3. Web CSS 구현 방법 (React/CSS Variables)

웹 앱([myworld-auth-ui-web](../../apps/myworld-auth-ui-web))에 적용하는 CSS 기초 템플릿입니다.

### 3.1. 전역 CSS 정의 (`src/index.css`)

```css
@import url('https://cdn.jsdelivr.net/gh/orioncactus/pretendard@v1.3.9/dist/web/static/pretendard.css');

:root {
  /* 컬러 */
  --color-primary: #3182F6;       /* Toss Blue 기본 설정 */
  --color-primary-hover: #1b64da;
  --color-bg-base: #F9FAFB;
  --color-bg-surface: #FFFFFF;
  
  --text-primary: #191F28;
  --text-secondary: #4E5968;
  --text-muted: #8B95A1;
  
  --border-subtle: #E5E8EB;
  
  --color-success: #23C96E;
  --color-danger: #F04438;
  
  /* 여백 & 라운딩 */
  --radius-lg: 16px;
  --radius-xl: 24px;
  
  /* 그림자 */
  --shadow-card: 0 4px 16px 0 rgba(0, 0, 0, 0.04);
  --shadow-hover: 0 8px 24px 0 rgba(0, 0, 0, 0.08);
  
  /* 폰트 */
  --font-sans: 'Pretendard', -apple-system, BlinkMacSystemFont, system-ui, sans-serif;
  
  --transition-smooth: all 0.2s cubic-bezier(0.4, 0, 0.2, 1);
}

* {
  box-sizing: border-box;
  margin: 0;
  padding: 0;
}

body {
  background-color: var(--color-bg-base);
  color: var(--text-primary);
  font-family: var(--font-sans);
  letter-spacing: -0.02em;
  line-height: 1.5;
  -webkit-font-smoothing: antialiased;
}
```

### 3.2. 대표 컴포넌트 스타일 예시

#### 1. 토스 스타일 대형 카드 (`toss-card`)
```css
.toss-card {
  background-color: var(--color-bg-surface);
  border-radius: var(--radius-xl);
  padding: 28px 32px;
  border: 1px solid var(--border-subtle);
  box-shadow: var(--shadow-card);
  transition: var(--transition-smooth);
}

.toss-card:hover {
  transform: translateY(-2px);
  box-shadow: var(--shadow-hover);
}
```

#### 2. 구글/토스 공통 세련된 버튼 (`btn-brand`)
```css
.btn-brand {
  background-color: var(--color-primary);
  color: #FFFFFF;
  border: none;
  border-radius: var(--radius-lg);
  padding: 16px 24px;
  font-size: 16px;
  font-weight: 600;
  cursor: pointer;
  width: 100%;
  transition: var(--transition-smooth);
}

.btn-brand:hover {
  background-color: var(--color-primary-hover);
}

.btn-brand:active {
  transform: scale(0.98);
}
```

### 3.3. 다크 모드 대응 및 자동 전환 (CSS Variables)

CSS Custom Properties(변수)를 사용하여 사용자 시스템의 다크 모드 설정(`prefers-color-scheme`) 또는 특정 클래스(`.dark`) 부여 방식에 맞추어 실시간으로 테마를 전환합니다.

```css
/* 시스템 설정에 따른 자동 다크 모드 대응 */
@media (prefers-color-scheme: dark) {
  :root {
    --color-bg-base: #0F172A;       /* 깊은 다크 슬레이트 블루 */
    --color-bg-surface: #1E293B;    /* 카드를 위한 조금 더 밝은 블루그레이 */
    
    --text-primary: #F8FAF0;        /* 눈부심 방지용 고대비 화이트 */
    --text-secondary: #CBD5E1;      /* 서브 문구용 밝은 그레이 */
    --text-muted: #64748B;
    
    --border-subtle: #334155;       /* 다크 모드용 미세 경계선 */
    --shadow-card: 0 4px 20px 0 rgba(0, 0, 0, 0.25);
    --shadow-hover: 0 8px 30px 0 rgba(0, 0, 0, 0.4);
  }
}

/* 수동 토글 대응 (HTML 태그에 .dark 가 붙었을 때) */
html.dark {
  --color-bg-base: #0F172A;
  --color-bg-surface: #1E293B;
  
  --text-primary: #F8FAF0;
  --text-secondary: #CBD5E1;
  --text-muted: #64748B;
  
  --border-subtle: #334155;
  --shadow-card: 0 4px 20px 0 rgba(0, 0, 0, 0.25);
  --shadow-hover: 0 8px 30px 0 rgba(0, 0, 0, 0.4);
}
```

---

## 4. Mobile React Native 구현 방법 (StyleSheet)

모바일 앱([myworld-auth-ui-mobile](../../apps/myworld-auth-ui-mobile))에 적용하는 공통 테마 객체입니다.

### 4.1. 디자인 토큰 JS 객체 선언

```javascript
export const theme = {
  colors: {
    primary: '#3182F6',        // Toss Blue
    bgBase: '#F9FAFB',         // 연한 회색 배경
    bgSurface: '#FFFFFF',      // 흰색 카드 표면
    borderSubtle: '#E5E8EB',   // 연한 경계선
    textPrimary: '#191F28',    // 주 텍스트 (짙은 회색)
    textSecondary: '#4E5968',  // 부 텍스트
    textMuted: '#8B95A1',      // 연한 회색 텍스트
    success: '#23C96E',
    danger: '#F04438',
  },
  spacing: {
    xs: 8,
    sm: 12,
    md: 16,
    lg: 24,
    xl: 32,
  },
  radius: {
    sm: 8,
    md: 12,
    lg: 16,
    xl: 24,
  }
};
```

### 4.2. React Native 스타일 정의 예시

```javascript
import { StyleSheet } from 'react-native';

const styles = StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: theme.colors.bgBase,
    paddingHorizontal: theme.spacing.lg,
  },
  card: {
    backgroundColor: theme.colors.bgSurface,
    borderRadius: theme.radius.xl,
    padding: theme.spacing.xl,
    borderWidth: 1,
    borderColor: theme.colors.borderSubtle,
    shadowColor: '#000000',
    shadowOffset: { width: 0, height: 4 },
    shadowOpacity: 0.04,
    shadowRadius: 12,
    elevation: 3, // 안드로이드 호환성 그림자
  },
  title: {
    color: theme.colors.textPrimary,
    fontSize: 20,
    fontWeight: '700',
    letterSpacing: -0.4,
    marginBottom: theme.spacing.xs,
  },
  button: {
    backgroundColor: theme.colors.primary,
    borderRadius: theme.radius.lg,
    paddingVertical: theme.spacing.md,
    alignItems: 'center',
    justifyContent: 'center',
  },
  buttonText: {
    color: '#FFFFFF',
    fontSize: 16,
    fontWeight: '600',
  }
});
```

### 4.3. 다크 모드 대응 및 동적 렌더링 (React Native)

React Native 환경에서는 `useColorScheme` 훅을 사용해 시스템의 다크모드 여부를 판단하고, 상태에 맞춰 동적으로 테마 색상을 대입해 렌더링합니다.

```javascript
import { useColorScheme } from 'react-native';

// 1. 테마별 컬러 리소스 정의
const lightColors = {
  bgBase: '#F9FAFB',
  bgSurface: '#FFFFFF',
  borderSubtle: '#E5E8EB',
  textPrimary: '#191F28',
  textSecondary: '#4E5968',
  textMuted: '#8B95A1',
  primary: '#3182F6',
};

const darkColors = {
  bgBase: '#0F172A',
  bgSurface: '#1E293B',
  borderSubtle: '#334155',
  textPrimary: '#F8FAF0',
  textSecondary: '#CBD5E1',
  textMuted: '#64748B',
  primary: '#3182F6',
};

// 2. 컴포넌트 내부에서 동적 적용
export default function App() {
  const isDark = useColorScheme() === 'dark';
  const colors = isDark ? darkColors : lightColors;

  return (
    <View style={[styles.container, { backgroundColor: colors.bgBase }]}>
      <View style={[styles.card, { backgroundColor: colors.bgSurface, borderColor: colors.borderSubtle }]}>
        <Text style={[styles.title, { color: colors.textPrimary }]}>
          다크 모드 지원 카드
        </Text>
      </View>
    </View>
  );
}
```
```

---

## 5. UI 가이드라인 준수 사항 (Best Practices)

1. **여백 아끼지 말기**: 요소끼리 다닥다닥 붙어있으면 완성도가 낮아 보입니다. 제목과 본문 사이는 `8px` ~ `12px`, 큰 블록 간 간격은 `24px` ~ `32px` 이상 유지하세요.
2. **텍스트 계층 구조(Typography Hierarchy)**: 폰트 사이즈보다 굵기(`font-weight`)의 차이를 주어 주목도를 조율하는 것이 최신 트렌드입니다. 중요 제목은 `700`으로 두껍게 하고 보조 설명은 크기를 많이 줄이지 말고 색상만 `var(--text-secondary)`로 흐리게 만드세요.
3. **인터랙션 피드백**: 버튼이나 카드 컴포넌트 마우스 오버(`:hover`) 및 클릭 시점(`:active` / 터치 피드백)에 부드러운 스케일 업/다운이나 색상 변화를 줘서 동적으로 살아 움직이는 느낌을 만드세요.
