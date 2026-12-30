//! 알림과, 알림을 주는 곳.
//!
//! 진짜 앱은 [`NoticeSource`]를 하나 더 만들어 `win::run`에서 [`FakeSource`] 자리에 넣는다.
//! 화면은 어디서 온 알림인지 모른다.

/// 말풍선이 떠 있는 시간(초)
pub const BUBBLE_SECONDS: f64 = 6.0;
/// 목록에 두는 알림 수. 넘으면 옛것부터 버린다
const KEEP: usize = 50;

#[derive(Clone, Debug, PartialEq)]
pub struct Notice {
    /// 알림을 보낸 서비스의 한글 이름
    pub room: String,
    pub title: String,
    pub body: String,
    /// 온 때. 앱을 켠 때가 0이고, 그 전에 온 것은 음수다(초)
    pub at: f64,
    pub read: bool,
}

/// 알림을 주는 곳. 시각은 앱을 켠 때부터의 초다
pub trait NoticeSource {
    /// 켰을 때 이미 있던 알림. 새것부터
    fn existing(&mut self) -> Vec<Notice>;
    /// 앞서 부른 뒤로 새로 온 알림. 온 순서대로
    fn arrived(&mut self, now: f64) -> Vec<Notice>;
    /// `arrived`를 다시 불러야 하는 때. 없으면 기다릴 것이 없다
    fn next_at(&self) -> Option<f64>;
    /// 메뉴의 "가짜 알림 보내기". 진짜 알림을 주는 곳은 만들지 않는다
    fn send_fake(&mut self, _now: f64, _count: usize) {}
}

/// 받은 알림. 새것이 앞이다
pub struct Inbox {
    items: Vec<Notice>,
}

impl Inbox {
    pub fn new(mut items: Vec<Notice>) -> Inbox {
        items.truncate(KEEP);
        Inbox { items }
    }

    pub fn items(&self) -> &[Notice] {
        &self.items
    }

    pub fn unread(&self) -> usize {
        self.items.iter().filter(|n| !n.read).count()
    }

    pub fn add(&mut self, notice: Notice) {
        self.items.insert(0, notice);
        self.items.truncate(KEEP);
    }

    pub fn read(&mut self, index: usize) {
        if let Some(notice) = self.items.get_mut(index) {
            notice.read = true;
        }
    }

    pub fn read_all(&mut self) {
        self.items.iter_mut().for_each(|n| n.read = true);
    }
}

/// 말풍선에 쓸 글
#[derive(Clone, Debug, PartialEq)]
pub enum Words {
    /// 제목 한 줄과 본문 두 줄까지
    One { title: String, body: String },
    /// 여러 개가 몰렸다: 개수와 가장 새 제목 둘
    Many { count: usize, titles: Vec<String> },
}

/// 말풍선 하나. 떠 있는 동안 온 알림을 모은다
#[derive(Default)]
pub struct Bubble {
    batch: Vec<Notice>,
    until: Option<f64>,
}

impl Bubble {
    /// 띄울 알림을 더한다. 떠 있으면 그 말풍선에 모으고 시간을 다시 센다
    pub fn push(&mut self, notices: Vec<Notice>, now: f64) {
        if !notices.is_empty() {
            self.batch.extend(notices);
            self.until = Some(now + BUBBLE_SECONDS);
        }
    }

    pub fn until(&self) -> Option<f64> {
        self.until
    }

    pub fn close(&mut self) {
        self.batch.clear();
        self.until = None;
    }

    pub fn words(&self) -> Option<Words> {
        let last = self.batch.last()?;
        if self.batch.len() == 1 {
            return Some(Words::One {
                title: last.title.clone(),
                body: last.body.clone(),
            });
        }
        let newest = self.batch.iter().rev().take(2);
        Some(Words::Many {
            count: self.batch.len(),
            titles: newest.map(|n| n.title.clone()).collect(),
        })
    }
}

/// 캐릭터 곁의 숫자
pub fn badge(unread: usize) -> Option<String> {
    match unread {
        0 => None,
        1..=99 => Some(unread.to_string()),
        _ => Some("99+".into()),
    }
}

pub fn ago(now: f64, at: f64) -> String {
    let minutes = ((now - at).max(0.0) / 60.0) as u64;
    match minutes {
        0 => "방금".into(),
        1..=59 => format!("{minutes}분 전"),
        60..=1439 => format!("{}시간 전", minutes / 60),
        _ => format!("{}일 전", minutes / 1440),
    }
}

/// 지어낸 알림: (방, 제목, 본문)
type Sample = (&'static str, &'static str, &'static str);

/// 켰을 때 목록에 있는 것
const SAMPLES: [Sample; 8] = [
    (
        "일정",
        "30분 뒤 회의가 있어요",
        "주간 계획 맞추기. 회의실 2에서 만나요. 지난주에 정한 것을 먼저 훑어보고 와 주세요.",
    ),
    (
        "투자",
        "관심 종목이 목표가에 닿았어요",
        "가나전자가 정해 둔 가격 72,000원을 넘었어요.",
    ),
    (
        "블로그",
        "새 댓글이 달렸어요",
        "\"그림이 있어서 이해하기 쉬웠어요. 다음 글도 기다릴게요!\"",
    ),
    (
        "시스템",
        "백업이 끝났어요",
        "파일 128개를 옮겼고 실패한 것은 없어요.",
    ),
    (
        "노트",
        "예약한 글이 올라갔어요",
        "아침 9시에 맞춰 둔 글이 올라갔어요.",
    ),
    (
        "포트폴리오",
        "이번 달 요약이 나왔어요",
        "지난달보다 기록이 3건 늘었어요.",
    ),
    (
        "일정",
        "오늘 할 일이 2개 남았어요",
        "화분에 물 주기, 책 반납하기",
    ),
    (
        "시스템",
        "새 버전이 준비됐어요",
        "다음에 켤 때 바뀐 것이 적용돼요.",
    ),
];

/// 켠 뒤에 오는 것. 다 쓰면 처음부터
const FRESH: [Sample; 6] = [
    (
        "일정",
        "저녁 약속까지 1시간 남았어요",
        "7시에 역 앞에서 만나요. 비가 올 수 있으니 우산을 챙기면 좋아요. 늦으면 미리 알려 주세요.",
    ),
    (
        "블로그",
        "글에 좋아요가 10개 모였어요",
        "\"작은 앱을 가볍게 만들기\"를 사람들이 좋아해요.",
    ),
    (
        "투자",
        "오늘 장이 끝났어요",
        "관심 종목 5개 가운데 3개가 올랐어요.",
    ),
    (
        "노트",
        "모아 둔 글 2개가 기다려요",
        "올릴 시간을 정하면 그때 올라가요.",
    ),
    (
        "시스템",
        "다른 기기에서 로그인했어요",
        "내가 한 것이 아니면 비밀번호를 바꿔 주세요.",
    ),
    (
        "포트폴리오",
        "방문자가 100명을 넘었어요",
        "지난주보다 두 배로 늘었어요.",
    ),
];

/// 시제품이 쓰는 가짜 알림. 네트워크를 쓰지 않는다
pub struct FakeSource {
    /// 켠 뒤에 보낸 수
    sent: usize,
    first_at: Option<f64>,
    waiting: Vec<Notice>,
}

impl FakeSource {
    /// 켜고 `first_at`초 뒤에 하나를 스스로 보낸다
    pub fn new(first_at: Option<f64>) -> FakeSource {
        FakeSource {
            sent: 0,
            first_at,
            waiting: Vec::new(),
        }
    }
}

fn notice((room, title, body): Sample, at: f64, read: bool) -> Notice {
    Notice {
        room: room.into(),
        title: title.into(),
        body: body.into(),
        at,
        read,
    }
}

impl NoticeSource for FakeSource {
    fn existing(&mut self) -> Vec<Notice> {
        let minutes = [4, 26, 71, 190, 420, 1500, 1720, 4400];
        SAMPLES
            .into_iter()
            .zip(minutes)
            .enumerate()
            .map(|(i, (sample, m))| notice(sample, -60.0 * f64::from(m), i >= 3))
            .collect()
    }

    fn arrived(&mut self, now: f64) -> Vec<Notice> {
        if self.first_at.is_some_and(|at| now >= at) {
            self.first_at = None;
            self.send_fake(now, 1);
        }
        std::mem::take(&mut self.waiting)
    }

    fn next_at(&self) -> Option<f64> {
        if self.waiting.is_empty() {
            self.first_at
        } else {
            Some(0.0)
        }
    }

    fn send_fake(&mut self, now: f64, count: usize) {
        for _ in 0..count {
            let sample = FRESH[self.sent % FRESH.len()];
            self.waiting.push(notice(sample, now, false));
            self.sent += 1;
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn titled(title: &str) -> Notice {
        Notice {
            room: "시스템".into(),
            title: title.into(),
            body: "본문".into(),
            at: 0.0,
            read: false,
        }
    }

    #[test]
    fn starts_with_eight_and_some_unread() {
        let inbox = Inbox::new(FakeSource::new(None).existing());
        assert_eq!(inbox.items().len(), 8);
        assert_eq!(inbox.unread(), 3);
        assert!(inbox.items().windows(2).all(|w| w[0].at > w[1].at));
    }

    #[test]
    fn the_first_fake_comes_once_at_its_time() {
        let mut source = FakeSource::new(Some(15.0));
        assert_eq!(source.next_at(), Some(15.0));
        assert!(source.arrived(14.9).is_empty());
        assert_eq!(source.arrived(15.0).len(), 1);
        assert!(source.arrived(16.0).is_empty());
        assert_eq!(source.next_at(), None);
        source.send_fake(20.0, 5);
        assert!(source.next_at().is_some());
        assert_eq!(source.arrived(20.0).len(), 5);
    }

    #[test]
    fn a_new_notice_goes_on_top_and_reading_lowers_the_count() {
        let mut inbox = Inbox::new(FakeSource::new(None).existing());
        inbox.add(titled("새것"));
        assert_eq!(inbox.items()[0].title, "새것");
        assert_eq!(inbox.unread(), 4);
        inbox.read(0);
        inbox.read(0);
        inbox.read(999);
        assert_eq!(inbox.unread(), 3);
        inbox.read_all();
        assert_eq!(inbox.unread(), 0);
        for _ in 0..200 {
            inbox.add(titled("많다"));
        }
        assert_eq!(inbox.items().len(), KEEP);
    }

    #[test]
    fn notices_that_pile_up_share_one_bubble() {
        let mut bubble = Bubble::default();
        assert_eq!((bubble.words(), bubble.until()), (None, None));
        bubble.push(vec![], 1.0);
        assert_eq!(bubble.until(), None);
        bubble.push(vec![titled("하나")], 10.0);
        assert_eq!(bubble.until(), Some(16.0));
        assert!(matches!(bubble.words(), Some(Words::One { title, .. }) if title == "하나"));
        bubble.push(vec![titled("둘"), titled("셋")], 12.0);
        assert_eq!(bubble.until(), Some(18.0));
        assert_eq!(
            bubble.words(),
            Some(Words::Many {
                count: 3,
                titles: vec!["셋".into(), "둘".into()]
            })
        );
        bubble.close();
        assert_eq!((bubble.words(), bubble.until()), (None, None));
    }

    #[test]
    fn short_words_for_counts_and_times() {
        assert_eq!(badge(0), None);
        assert_eq!(badge(99).as_deref(), Some("99"));
        assert_eq!(badge(100).as_deref(), Some("99+"));
        assert_eq!(ago(10.0, 0.0), "방금");
        assert_eq!(ago(0.0, 5.0), "방금");
        assert_eq!(ago(0.0, -60.0 * 59.0), "59분 전");
        assert_eq!(ago(0.0, -60.0 * 60.0), "1시간 전");
        assert_eq!(ago(0.0, -86400.0 * 3.0), "3일 전");
    }
}
