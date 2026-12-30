"""날짜와 시각이 든 지어낸 문장. ref 는 적는 글(정답), say 는 TTS 가 읽을 글이다."""
import random

ONES = ["", "일", "이", "삼", "사", "오", "육", "칠", "팔", "구"]
NATIVE = ["", "한", "두", "세", "네", "다섯", "여섯", "일곱", "여덟", "아홉", "열", "열한", "열두"]
DAYS = "월화수목금토일"


def sino(n):
    if n >= 10000:
        head = "" if n // 10000 == 1 else sino(n // 10000)
        return head + "만" + (" " + sino(n % 10000) if n % 10000 else "")
    out = ""
    for unit, name in ((1000, "천"), (100, "백"), (10, "십")):
        d, n = divmod(n, unit)
        if d:
            out += ("" if d == 1 else ONES[d]) + name
    return out + ONES[n]


def month(m):
    return {6: "유월", 10: "시월"}.get(m, sino(m) + "월")


def _date(r):
    m, d = r.randint(1, 12), r.randint(1, 28)
    return f"{m}월 {d}일", f"{month(m)} {sino(d)}일"


def _time(r):
    part = r.choice(["오전", "오후", "오후", "저녁"])
    h = {"오전": r.randint(7, 11), "오후": r.randint(1, 9), "저녁": r.randint(6, 9)}[part]
    mi = r.choice([0, 0, 10, 15, 20, 30, 40, 45, 50])
    if mi == 0:
        return f"{part} {h}시", f"{part} {NATIVE[h]} 시"
    if mi == 30 and r.random() < 0.6:
        return f"{part} {h}시 반", f"{part} {NATIVE[h]} 시 반"
    return f"{part} {h}시 {mi}분", f"{part} {NATIVE[h]} 시 {sino(mi)} 분"


def _week(r):
    w = r.choice(DAYS) + "요일"
    return w, w


def _people(r):
    n = r.randint(2, 12)
    return f"{n}명", f"{NATIVE[n]} 명"


def _room(r):
    n = r.choice([101, 203, 305, 412, 507, 618, 704, 1102])
    return f"{n}호", f"{sino(n)}호"


def _money(r):
    n = r.choice([5000, 12000, 15000, 25000, 35000, 48000, 70000, 120000])
    return f"{n:,}원", f"{sino(n)} 원"


MAKERS = {"date": _date, "date2": _date, "time": _time, "time2": _time, "week": _week, "people": _people, "room": _room, "money": _money}
TEMPLATES = [
    "{date} {time}에 치과 예약 잡아 줘.", "{date} {week} {time}에 팀 회의가 있어.", "{week} {time}까지 보고서를 보내야 해.",
    "{date} {time}에 {room}에서 면접을 봅니다.", "저녁 약속은 {date} {time}이고 {people} 예약했어.",
    "다음 주 {week} {time}에 병원 가는 거 잊지 마.", "아이 학교 상담이 {date} {time}으로 바뀌었어요.",
    "회비 {money}을 {date}까지 입금해 주세요.", "{date} {time} 기차표를 예매해 뒀어.",
    "이번 모임은 {week} {time}, 장소는 {room}입니다.", "{date}부터 {date2}까지 휴가를 쓰려고 합니다.",
    "택배가 {date} {time}쯤 도착한대.", "회의를 {time}에서 {time2}으로 미룰 수 있을까요?",
    "{date} {week}에 {people}이 모여서 저녁을 먹기로 했어.", "운동 수업은 매주 {week} {time}에 시작해.",
]


def date_sentences(n, seed=163):
    r = random.Random(seed)
    rows, seen = [], set()
    while len(rows) < n:
        t = TEMPLATES[len(rows) % len(TEMPLATES)]
        parts = {key: make(r) for key, make in MAKERS.items()}
        ref = t.format(**{key: v[0] for key, v in parts.items()})
        if ref in seen or parts["time"] == parts["time2"] or parts["date"] == parts["date2"]:
            continue
        seen.add(ref)
        rows.append({"ref": ref, "say": t.format(**{key: v[1] for key, v in parts.items()})})
    return rows


# 결과 예시에 쓰는 지어낸 두 사람의 대화. (말한 사람, 적는 글, 읽는 글). 읽는 글이 같으면 None.
DIALOGUE = [
    ("A", "여보세요, 지금 통화 괜찮아?", None),
    ("B", "응, 괜찮아. 무슨 일이야?", None),
    ("A", "이번 달 모임 날짜를 정해야 할 것 같아서 전화했어.", None),
    ("B", "아, 맞다. 나는 3월 14일 토요일이 좋은데 너는 어때?", "아, 맞다. 나는 삼월 십사일 토요일이 좋은데 너는 어때?"),
    ("A", "그날은 오전에 병원 예약이 있어서 오후 3시 이후에만 돼.", "그날은 오전에 병원 예약이 있어서 오후 세 시 이후에만 돼."),
    ("B", "그럼 오후 4시 30분에 만나자.", "그럼 오후 네 시 삼십 분에 만나자."),
    ("A", "좋아. 장소는 지난번에 갔던 도서관 앞 식당으로 할까?", None),
    ("B", "거기는 자리가 좁으니까 이번에는 다른 데로 하자.", None),
    ("A", "알겠어. 그러면 내가 6명으로 예약해 둘게.", "알겠어. 그러면 내가 여섯 명으로 예약해 둘게."),
    ("B", "고마워. 회비는 한 사람에 25,000원씩 걷으면 되지?", "고마워. 회비는 한 사람에 이만 오천 원씩 걷으면 되지?"),
    ("A", "응, 3월 10일까지 보내 달라고 단체방에 적어 줘.", "응, 삼월 십일까지 보내 달라고 단체방에 적어 줘."),
    ("B", "그래, 오늘 저녁에 바로 올릴게.", None),
]
