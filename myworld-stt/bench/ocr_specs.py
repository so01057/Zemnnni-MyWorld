"""합성 사진 100장의 내용. 이름, 날짜, 전화번호는 모두 지어낸 것이고 실제 앱의 화면이나 로고를 본뜨지 않는다."""
import random

from sentences import DAYS

NAMES = ["김하늘", "이도윤", "박서아", "최지안", "정우주", "한바다", "오새봄", "윤가람"]
EVENTS = ["치과 예약", "팀 회의", "수영 강습", "학부모 상담", "피아노 수업", "정기 점검", "독서 모임", "건강 검진", "조별 발표", "이사 견적",
          "가족 식사", "영어 회화", "봉사 활동", "체육 대회", "사진 촬영", "면접 연습", "요가 수업", "중간 시험", "동네 청소", "생일 파티"]
PLACES = ["본관 3층 세미나실", "시민회관 대강당", "2층 회의실", "별관 체육관", "중앙 도서관 1층", "문화센터 5강의실"]
PALETTES = [("#ffffff", "#222222", "#2f6f4f"), ("#fdf6e3", "#333333", "#a33b2c"), ("#f3f6fb", "#1d2433", "#2b4fa3"),
            ("#1f2430", "#f0f0f0", "#f2b84b")]
KINDS = ["chat", "timetable", "poster", "booking", "paper"]


def _date(r):
    m, d, w = r.randint(1, 12), r.randint(1, 28), DAYS[r.randrange(7)]
    return r.choice([f"{m}월 {d}일({w})", f"{m}/{d}({w})", f"2027.{m:02d}.{d:02d}({w})", f"{m}월 {d}일 {w}요일"])


def _clock(r):
    h, mi = r.randint(8, 20), r.choice([0, 10, 20, 30, 40, 50])
    if r.random() < 0.5:
        return f"{h}:{mi:02d}"
    p = "오전" if h < 12 else "오후"
    return f"{p} {h if h <= 12 else h - 12}시" + (f" {mi}분" if mi else "")


def _phone(r):
    return f"0{r.choice([2, 31, 51])}-{r.randint(0, 9):04d}-{r.randint(1000, 9999)}"


def _money(r):
    return f"{r.randint(5, 180) * 1000:,}원"


def _chat(r):
    who = r.sample(NAMES, 2)
    texts = [f"이번 {r.choice(EVENTS)} 언제로 할까요?", f"{_date(r)} 어떠세요?", f"좋아요. {_clock(r)}에 만나요",
             f"장소는 {r.choice(PLACES)}입니다", f"비용은 {_money(r)}이에요", f"늦으면 {_phone(r)}로 연락 주세요", "네, 그때 뵙겠습니다"]
    msgs = [{"me": i % 2 == 1, "text": t, "at": f"{r.randint(9, 11)}:{r.randint(10, 59)}"} for i, t in enumerate(texts)]
    return {"title": who[0], "msgs": msgs}, [who[0]] + [x for m in msgs for x in (m["text"], m["at"])], [], None


def _table(r, layout):
    n = 5 if layout == "col" else r.randint(5, 7)
    base = r.randint(1, 12)
    fmt = "{m}/{d}({w})" if layout == "col" else r.choice(["{m}/{d}({w})", "{m}월 {d}일({w})"])
    dates = [fmt.format(m=base, d=d, w=DAYS[r.randrange(7)]) for d in sorted(r.sample(range(1, 29), n))]
    events, times = r.sample(EVENTS, n), [_clock(r) for _ in range(n)]
    title = r.choice([f"{base}월 일정표", "주간 시간표", "강좌 시간 안내", "행사 일정"])
    lines = [title] + [x for i in range(n) for x in (dates[i], times[i], events[i])]
    return {"title": title, "rows": [list(x) for x in zip(dates, times, events)]}, lines, [list(x) for x in zip(dates, events)], layout


def _notice(r):
    title = r.choice(EVENTS) + " 안내"
    body = ["안녕하세요. 아래와 같이 알려 드립니다.", f"일시: {_date(r)} {_clock(r)}", f"장소: {r.choice(PLACES)}",
            f"참가비: {_money(r)}", f"신청 마감: {_date(r)}까지", f"문의: {_phone(r)}", f"담당: {r.choice(NAMES)}", "많은 참여 부탁드립니다."]
    return {"title": title, "body": body}, [title] + body, [], None


def _booking(r):
    fields = [["예약 번호", f"R{r.randint(10000, 99999)}"], ["예약자", r.choice(NAMES)], ["이용 날짜", _date(r)], ["이용 시간", _clock(r)],
              ["인원", f"{r.randint(1, 8)}명"], ["장소", r.choice(PLACES)], ["결제 금액", _money(r)], ["문의 전화", _phone(r)]]
    title, note = "예약이 완료되었습니다", f"{_date(r)}까지 무료로 취소할 수 있습니다"
    return {"title": title, "fields": fields, "note": note}, [title] + [x for f in fields for x in f] + [note], [], None


def build(n=100, seed=1630):
    r = random.Random(seed)
    items = []
    for i in range(n):
        kind, turn = KINDS[i % 5], i // 5
        if kind == "chat":
            shape, made = "chat", _chat(r)
        elif kind == "timetable":
            shape, made = "table", _table(r, "col" if turn % 2 else "row")
        elif kind == "booking":
            shape, made = "booking", _booking(r)
        elif kind == "paper" and turn % 2:
            shape, made = "table", _table(r, "row")
        else:
            shape, made = "notice", _notice(r)
        data, lines, pairs, layout = made
        items.append({"id": f"{i:03d}-{kind}", "kind": kind, "shape": shape, "data": data, "lines": lines, "pairs": pairs, "layout": layout,
                      "palette": ["#ffffff", "#222222", "#444444"] if kind == "paper" else list(PALETTES[r.randrange(4)]),
                      "hard": turn // 2 % 2 == 1, "serif": r.random() < 0.3, "size": r.choice([15, 17, 20]), "seed": r.randrange(10**6)})
    return items
