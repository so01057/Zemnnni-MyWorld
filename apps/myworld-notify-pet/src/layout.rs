//! 글을 주어진 폭에 맞춰 자른다. 글자 폭은 부르는 쪽이 재어 준다.

/// 폭을 넘으면 끝을 `…`로 줄인다
pub fn ellipsize(text: &str, max: i32, measure: &mut dyn FnMut(&str) -> i32) -> String {
    let text = text.replace(['\r', '\n'], " ");
    if measure(&text) <= max {
        return text;
    }
    let chars: Vec<char> = text.chars().collect();
    let cut = |n: usize| head(&chars, n).trim_end().to_string() + "…";
    cut(longest(chars.len(), |n| measure(&cut(n)) <= max))
}

/// 많아야 `lines`줄로 나눈다. 띄어쓰기에서 끊고, 한 낱말이 한 줄보다 길면 글자에서 끊는다
pub fn wrap(
    text: &str,
    max: i32,
    lines: usize,
    measure: &mut dyn FnMut(&str) -> i32,
) -> Vec<String> {
    let text = text.replace(['\r', '\n'], " ");
    let mut rest: Vec<char> = text.trim().chars().collect();
    let mut out = Vec::new();
    while !rest.is_empty() && out.len() < lines {
        let all: String = rest.iter().collect();
        if out.len() + 1 == lines || rest.len() == 1 || measure(&all) <= max {
            out.push(ellipsize(&all, max, measure));
            break;
        }
        let fit = longest(rest.len() - 1, |n| measure(&head(&rest, n)) <= max).max(1);
        let space = rest[..=fit].iter().rposition(|c| *c == ' ');
        let cut = space.filter(|at| *at > 0).unwrap_or(fit);
        out.push(head(&rest, cut).trim_end().to_string());
        rest = rest.split_off(cut);
        let blank = rest.iter().take_while(|c| **c == ' ').count();
        rest.drain(..blank);
    }
    out
}

fn head(chars: &[char], n: usize) -> String {
    chars[..n].iter().collect()
}

/// `ok(n)`이 참인 가장 큰 n (0..=len). 폭은 글자 수에 따라 늘기만 한다
fn longest(len: usize, mut ok: impl FnMut(usize) -> bool) -> usize {
    let (mut low, mut high) = (0, len);
    while low < high {
        let mid = (low + high).div_ceil(2);
        if ok(mid) {
            low = mid;
        } else {
            high = mid - 1;
        }
    }
    low
}

#[cfg(test)]
mod tests {
    use super::*;

    fn ten(s: &str) -> i32 {
        s.chars().count() as i32 * 10
    }

    #[test]
    fn short_text_stays() {
        assert_eq!(ellipsize("알림", 100, &mut ten), "알림");
        assert_eq!(wrap("알림", 100, 2, &mut ten), ["알림"]);
        assert!(wrap("", 100, 2, &mut ten).is_empty());
    }

    #[test]
    fn long_text_ends_with_an_ellipsis_inside_the_width() {
        let cut = ellipsize("가나다라마바사", 40, &mut ten);
        assert_eq!(cut, "가나다…");
        assert!(ten(&cut) <= 40);
    }

    #[test]
    fn wraps_at_spaces_and_cuts_the_last_line() {
        assert_eq!(
            wrap("하나 둘셋 넷다섯 여섯", 50, 2, &mut ten),
            ["하나 둘셋", "넷다섯…"]
        );
    }

    #[test]
    fn a_word_longer_than_a_line_breaks_inside() {
        assert_eq!(wrap("가나다라마바", 40, 2, &mut ten), ["가나다라", "마바"]);
    }

    #[test]
    fn newlines_do_not_make_extra_lines() {
        assert_eq!(wrap("가\n나\n다", 100, 2, &mut ten), ["가 나 다"]);
    }
}
