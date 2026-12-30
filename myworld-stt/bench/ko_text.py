"""한국어 글 견주기: 숫자 표기 맞추기, 글자 오류율, 날짜·시각·숫자 뽑기. 표준 라이브러리만 쓴다."""
import re
import unicodedata

SINO = {"영": 0, "공": 0, "일": 1, "이": 2, "삼": 3, "사": 4, "오": 5, "육": 6, "륙": 6, "칠": 7, "팔": 8, "구": 9}
SMALL = {"십": 10, "백": 100, "천": 1000}
BIG = {"만": 10**4, "억": 10**8}
NATIVE_ONES = {"한": 1, "하나": 1, "두": 2, "둘": 2, "세": 3, "셋": 3, "네": 4, "넷": 4, "다섯": 5, "여섯": 6,
               "일곱": 7, "여덟": 8, "아홉": 9}
NATIVE_TENS = {"열": 10, "스물": 20, "스무": 20, "서른": 30, "마흔": 40, "쉰": 50}

SINO_UNITS = ("년|월(?!요일)|일(?!요일)|분|초|시|원|호|층|번|개월|주년|주|퍼센트|프로|킬로|미터|센티|도|인분|학년|쪽|페이지|회|명|인|배|세기|세|"
              "달러|유로|톤|그램|리터|위|차|대|개|권|장|마리|살")
NATIVE_UNITS = "시|명|개|번|살|달|분|잔|권|장|마리|곳|가지|주|대|사람|팀|건|배|자리|군데"
_BOUND = r"(?:(?<![가-힣0-9])|(?<=[년월일시분전후]))"
_DIGITS = r"\d[\d,]*(?:\.\d+)?"
_NUM = rf"(?:{_DIGITS}|[영공일이삼사오육륙칠팔구십백천만억])(?:\s?(?:(?<!\d)(?<!\d\s){_DIGITS}|[영공일이삼사오육륙칠팔구십백천만억]))*"
RE_SINO = re.compile(_BOUND + rf"({_NUM})\s?(?=(?:{SINO_UNITS}))")
_ONES = "하나|다섯|여섯|일곱|여덟|아홉|한|두|둘|세|셋|네|넷"
RE_NATIVE = re.compile(_BOUND + rf"((?:열|스물|서른|마흔|쉰)\s?(?:{_ONES})?|스무|{_ONES})\s?(?=(?:{NATIVE_UNITS}))")
RE_SPELLED = re.compile(r"(?<![가-힣])[영공일이삼사오육륙칠팔구]{3,}(?![가-힣])")


def parse_number(s):
    """'이천십칠', '3만 5천', '35,000' 을 수로. 못 읽으면 None."""
    s = re.sub(r"[\s,]", "", s)
    if re.fullmatch(r"\d+(\.\d+)?", s):
        return float(s) if "." in s else int(s)
    if re.fullmatch(r"[영공일이삼사오육륙칠팔구]{2,}", s):
        return int("".join(str(SINO[c]) for c in s))
    total = section = 0
    cur = None
    for tok in re.findall(r"\d+(?:\.\d+)?|.", s):
        if tok[0].isdigit() or tok in SINO:
            if cur is not None:
                return None
            cur = SINO[tok] if tok in SINO else float(tok) if "." in tok else int(tok)
        elif tok in SMALL:
            section += (1 if cur is None else cur) * SMALL[tok]
            cur = None
        elif tok in BIG:
            section += cur or 0
            total += (section or 1) * BIG[tok]
            section, cur = 0, None
        else:
            return None
    n = total + section + (cur or 0)
    return int(n) if n == int(n) else n


def _sino_sub(m):
    n = parse_number(m.group(1))
    return m.group(0) if n is None else str(n)


def _native_sub(m):
    s = m.group(1).replace(" ", "")
    for t, v in NATIVE_TENS.items():
        if s.startswith(t):
            return str(v + NATIVE_ONES.get(s[len(t):], 0))
    return str(NATIVE_ONES[s])


def digitize(text):
    """말로 쓴 수를 숫자로 맞춘다. 정답과 받아쓴 글에 똑같이 쓴다."""
    t = unicodedata.normalize("NFC", text)
    t = re.sub(r"(?<![가-힣])유월(?=\s?[0-9일이삼사오육칠팔구십])", "6월", t)
    t = re.sub(r"(?<![가-힣])시월(?=\s?[0-9일이삼사오육칠팔구십])", "10월", t)
    t = re.sub(r"(?<=\d),(?=\d{3})", "", t)
    t = RE_NATIVE.sub(_native_sub, t)
    for _ in range(2):  # '삼월십오일' 처럼 붙은 것은 앞이 바뀐 뒤에 뒤가 잡힌다
        t = RE_SINO.sub(_sino_sub, t)
    return RE_SPELLED.sub(lambda m: "".join(str(SINO[c]) for c in m.group(0)), t)


def normalize(text, spaces):
    t = digitize(re.sub(r"\([^)]*\)", " ", text)).lower().replace("%", "퍼센트")
    t = re.sub(r"[^0-9a-z가-힣\s]", " ", t)
    return re.sub(r"\s+", " " if spaces else "", t).strip()


def edit_distance(a, b):
    if len(a) < len(b):
        a, b = b, a
    prev = list(range(len(b) + 1))
    for i, x in enumerate(a, 1):
        cur = [i]
        for j, y in enumerate(b, 1):
            cur.append(min(prev[j] + 1, cur[-1] + 1, prev[j - 1] + (x != y)))
        prev = cur
    return prev[-1]


def substring_distance(needle, hay):
    """needle 과 가장 비슷한 hay 의 부분 글자열까지의 편집 거리."""
    if needle in hay:
        return 0
    prev = [0] * (len(hay) + 1)
    for i, x in enumerate(needle, 1):
        cur = [i]
        for j, y in enumerate(hay, 1):
            cur.append(min(prev[j] + 1, cur[-1] + 1, prev[j - 1] + (x != y)))
        prev = cur
    return min(prev)


def _clock(part, h, m):
    h, m = int(h), int(m or 0)
    if h > 24 or m > 59:
        return None
    part = (part or "").lower()
    if part in ("오후", "저녁", "낮", "pm") and h < 12:
        h += 12
    if part == "밤" and 6 <= h < 12:
        h += 12
    if part in ("오전", "밤", "새벽", "am") and h == 12:
        h = 0
    return f"t:{h % 24}:{m:02d}"


RE_YMD = re.compile(r"(?<!\d)(?:20)?\d{2}\s?[.\-/년]\s?(\d{1,2})\s?[.\-/월]\s?(\d{1,2})(?!\d)")
RE_MD = re.compile(r"(?<!\d)(\d{1,2})월\s?(\d{1,2})일")
RE_SLASH = re.compile(r"(?<![\d./\-])(\d{1,2})/(\d{1,2})(?![\d/])")
RE_KTIME = re.compile(r"(오전|오후|아침|낮|저녁|밤|새벽)?\s?(?<!\d)(\d{1,2})시(?!간)(?:\s?(\d{1,2})분|\s?(반)(?![가-힣]{2}))?")
RE_CTIME = re.compile(r"(오전|오후|AM|PM|am|pm)?\s?(?<![\d:])(\d{1,2}):(\d{2})(?![\d:])")
RE_PHONE = re.compile(r"(?<!\d)(0\d{1,2})[\s\-.)]{0,2}(\d{3,4})[\s\-.]{0,2}(\d{4})(?!\d)")
RE_MONEY = re.compile(r"(?<![\d,])(\d[\d,]*)\s?원")
RE_COUNT = re.compile(r"(?<!\d)(\d+)\s?(명|호|층|번|개|시간)")
RE_WEEK = re.compile(r"[월화수목금토일]요일")


def entities(text, counts=True):
    """글에 있는 날짜(d:), 시각(t:), 전화번호(p:), 금액(w:), 요일(k:), 수(n:)의 집합."""
    t = digitize(text)
    out = set()
    for rx in (RE_YMD, RE_MD, RE_SLASH):
        for m in rx.finditer(t):
            a, b = int(m.group(1)), int(m.group(2))
            if 1 <= a <= 12 and 1 <= b <= 31:
                out.add(f"d:{a}/{b}")
    for m in RE_KTIME.finditer(t):
        out.add(_clock(m.group(1), m.group(2), 30 if m.group(4) else m.group(3)))
    for m in RE_CTIME.finditer(t):
        out.add(_clock(*m.groups()))
    if "정오" in t:
        out.add("t:12:00")
    if "자정" in t:
        out.add("t:0:00")
    out |= {"p:" + "".join(m.groups()) for m in RE_PHONE.finditer(t)}
    out |= {"w:" + m.group(1).replace(",", "") for m in RE_MONEY.finditer(t)}
    out |= {"k:" + m.group(0) for m in RE_WEEK.finditer(t)}
    if counts:
        out |= {f"n:{int(m.group(1))}{m.group(2)}" for m in RE_COUNT.finditer(t)}
    out.discard(None)
    return out
