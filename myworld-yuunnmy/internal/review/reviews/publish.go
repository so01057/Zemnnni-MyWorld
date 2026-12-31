package reviews

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

// Who published a PUBLISHED review: the desktop app pressed publish, Naver did at the time the app
// scheduled (taken for granted once that time passed), or the owner did and marked it here.
const (
	PublishedByApp      = "APP"
	PublishedBySchedule = "SCHEDULE"
	PublishedByManual   = "MANUAL"
)

// PublishClaimFor is how long one publish claim keeps every other one out.
const PublishClaimFor = 10 * time.Minute

/* publishDueHour is the hour of the day in Korea when the schedules that passed are written to their rows. */
const publishDueHour = 4

// Errors of the publishing state, after the address search's REVIEW049.
var (
	ErrPublished = &response.Error{Status: http.StatusConflict, Code: "REVIEW028",
		Detail: "이미 예약하거나 발행한 리뷰입니다. 취소했다면 발행 표시를 먼저 되돌려 주세요."}
	ErrPublishClaimed = &response.Error{Status: http.StatusConflict, Code: "REVIEW050",
		Detail: "앱이 이 리뷰를 발행하는 중입니다. 10분 안에 결과가 오지 않으면 풀립니다."}
)

/*
resultOwner closes a claim whose app never told the outcome: the owner said what became of the post
(mark, unmark). It is a claim's result only, no report carries it.
*/
const resultOwner = "OWNER"

/* errClaim answers a report that needs a claim of this review and has none, or names one it never gave. */
var errClaim = badRequest(map[string]string{"claimId": "이 리뷰의 publish-claims가 준 claimId를 넣어 주세요."})

/*
publishClaim is one time an app took the review to publish it, and what came of it. result is empty
until the app reports with the claim's id or the owner decides (resultOwner), at resultAt. undone is
true once the owner took the review back after this claim's post went out, so that post no longer
counts; twice once this claim's post went out while another claim's was, until the owner has looked.
*/
type publishClaim struct {
	id        string
	claimedAt time.Time
	result    string
	resultAt  *time.Time
	undone    bool
	twice     bool
}

/* holds reports whether the claim keeps others out at now. */
func (c publishClaim) holds(now time.Time) bool {
	return c.result == "" && now.Before(c.claimedAt.Add(PublishClaimFor))
}

/* lapsed reports whether the claim ran out before now without a word. */
func (c publishClaim) lapsed(now time.Time) bool { return c.result == "" && !c.holds(now) }

/* out reports whether the app said the post went out with this claim. */
func (c publishClaim) out() bool { return c.result == ResultScheduled || c.result == ResultPublished }

/* standing is what the review's own row says of its post. */
type standing struct {
	status      string
	scheduledAt *time.Time
	publishedAt *time.Time
	publishedBy *string
}

/*
publication is where a review stands with Naver: its row and every publish claim on it. Every change
goes through its methods under the review's lock, so the rules are here and nowhere else. A method
returns a changed copy and leaves the claims it was called on alone.
*/
type publication struct {
	standing
	claims []publishClaim
}

/* at is p as it stands at now: a schedule whose time has come is published. */
func (p publication) at(now time.Time) publication {
	if p.status == StatusScheduled && p.scheduledAt != nil && !p.scheduledAt.After(now) {
		p.status, p.publishedAt, p.publishedBy = StatusPublished, p.scheduledAt, new(PublishedBySchedule)
	}
	return p
}

/* claimed reports whether a publish claim holds the review at now. */
func (p publication) claimed(now time.Time) bool {
	return slices.ContainsFunc(p.claims, func(c publishClaim) bool { return c.holds(now) })
}

/*
publishUnknown reports whether the owner should look at the blog: an app took a claim and never told
the outcome in time, or two claims both went out. While the owner's own mark stands (MANUAL) a claim
without an outcome says nothing new: every one was taken before the mark.
*/
func (p publication) publishUnknown(now time.Time) bool {
	marked := p.publishedBy != nil && *p.publishedBy == PublishedByManual
	return slices.ContainsFunc(p.claims, func(c publishClaim) bool { return c.twice || (c.lapsed(now) && !marked) })
}

/* claim takes the review for one publish as id. A claim that ran out gives way and stays as it is. */
func (p publication) claim(id string, now time.Time) (publication, error) {
	if err := exportable(p.at(now).status); err != nil {
		return p, err
	}
	if p.claimed(now) {
		return p, ErrPublishClaimed
	}
	p.claims = append(slices.Clone(p.claims), publishClaim{id: id, claimedAt: now})
	return p, nil
}

/*
report applies the desktop app's result. SAVED, and a FAILED without a claim (the apps up to 0.1.15,
which only save), are about saving in the editor: they touch no claim, and are refused once the post
is out. The rest is about the one claim it names, however late it comes and whoever holds the review
by then (settle).
*/
func (p publication) report(claimID *string, result string, scheduledAt *time.Time, now time.Time) (publication, error) {
	refused := exportable(p.at(now).status)
	if refused == ErrNotExportable {
		return p, refused
	}
	of := -1
	if claimID != nil {
		of = slices.IndexFunc(p.claims, func(c publishClaim) bool { return c.id == *claimID })
	}
	if of < 0 && (claimID != nil || result == ResultScheduled || result == ResultPublished) {
		return p, errClaim
	}
	if of >= 0 && result != ResultSaved {
		return p.settle(of, result, scheduledAt, now), nil
	}
	if refused != nil {
		return p, refused
	}
	if result == ResultSaved {
		p.status = StatusSaved
	}
	return p, nil
}

/*
settle writes the outcome of claim i. The same outcome again changes nothing. Once the post is out,
only PUBLISHED after SCHEDULED is news. The review itself follows a post that went out unless it is
out already, and then PUBLISHED still takes the place of a schedule to come.
*/
func (p publication) settle(i int, result string, scheduledAt *time.Time, now time.Time) publication {
	was := p.claims[i]
	if result == was.result || (was.out() && result != ResultPublished) {
		return p
	}
	p.claims = slices.Clone(p.claims)
	c := &p.claims[i]
	c.result, c.resultAt = result, &now
	if result == ResultFailed {
		return p
	}
	if !was.out() || was.undone {
		c.undone = false
		for j, other := range p.claims {
			c.twice = c.twice || (j != i && other.out() && !other.undone)
		}
	}
	status := p.at(now).status
	switch {
	case result == ResultPublished && status != StatusPublished:
		p.standing = standing{status: StatusPublished, publishedAt: &now, publishedBy: new(PublishedByApp)}
	case result == ResultScheduled && exportable(status) == nil:
		p.standing = standing{status: StatusScheduled, scheduledAt: scheduledAt}
	}
	return p
}

/*
looked is p after the owner said how the post stands: claims that ran out without a word are closed
as the owner's, and two posts out are no news any more. A claim that still holds is the app's.
*/
func (p publication) looked(now time.Time) publication {
	p.claims = slices.Clone(p.claims)
	for i := range p.claims {
		c := &p.claims[i]
		if c.lapsed(now) {
			c.result, c.resultAt = resultOwner, &now
		}
		c.twice = false
	}
	return p
}

/* mark is the owner saying they published it. One that is published already keeps its time and by whom. */
func (p publication) mark(now time.Time) (publication, error) {
	status := p.at(now).status
	if exportable(status) == ErrNotExportable {
		return p, ErrNotExportable
	}
	p = p.looked(now)
	if status != StatusPublished {
		p.standing = standing{status: StatusPublished, publishedAt: &now, publishedBy: new(PublishedByManual)}
	}
	return p, nil
}

/*
unmark is the owner saying it is not out: the schedule or the publish was cancelled, the mark was a
slip, or an unknown outcome turned out to be nothing. The review is SAVED again when the app ever
saved it (saved), else CONFIRMED. It is refused while an app is publishing, marked or not.
*/
func (p publication) unmark(saved bool, now time.Time) (publication, error) {
	if exportable(p.at(now).status) == ErrNotExportable {
		return p, ErrNotExportable
	}
	if p.claimed(now) {
		return p, ErrPublishClaimed
	}
	p = p.looked(now)
	for i := range p.claims {
		p.claims[i].undone = p.claims[i].out()
	}
	p.standing = standing{status: StatusConfirmed}
	if saved {
		p.status = StatusSaved
	}
	return p, nil
}

/* setPublication shows p in the review as it stands at now. */
func (r *Review) setPublication(p publication, now time.Time) {
	r.PublishUnknownYn = ids.YN(p.publishUnknown(now))
	p = p.at(now)
	r.Status, r.ScheduledAt, r.PublishedAt, r.PublishedBy = p.status, p.scheduledAt, p.publishedAt, p.publishedBy
}

// PublishClaim is a claim the desktop app holds: until ExpiresAt no other one is given for the review.
// ClaimID is random and known to that app alone: its reports carry it. It is kept out of the logs.
type PublishClaim struct {
	ClaimID   string    `json:"claimId"`
	ReviewID  string    `json:"reviewId"`
	ClaimedAt time.Time `json:"claimedAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

/*
ClaimPublish gives the desktop app the review for PublishClaimFor, right before it presses publish
or schedule. Of many at the same time one gets it and the others 409 REVIEW050; a review that is
not confirmed, or is scheduled or published, answers 409 REVIEW028. The app ends the claim by
reporting SCHEDULED, PUBLISHED or FAILED with its ClaimID (ReportSave), and may do so after it ran
out. One that ran out shows the review as publishUnknownYn Y until then, or until the owner says
what became of the post.
*/
func (s *Service) ClaimPublish(ctx context.Context, a Actor, id string) (PublishClaim, error) {
	if _, err := s.own(ctx, a, id); err != nil {
		return PublishClaim{}, err
	}
	claimID := rand.Text()
	at, err := s.store.ClaimPublish(ctx, id, claimID, a.ID)
	if err != nil {
		return PublishClaim{}, err
	}
	slog.InfoContext(ctx, "[Service] 발행 잡음", "reviewId", id)
	return PublishClaim{ClaimID: claimID, ReviewID: id, ClaimedAt: at, ExpiresAt: at.Add(PublishClaimFor)}, nil
}

// MarkPublished marks a confirmed review as published by the owner's own hand (MANUAL). A scheduled
// one is published from now; one that is published already stays as it is.
func (s *Service) MarkPublished(ctx context.Context, a Actor, id string) (Review, error) {
	if _, err := s.own(ctx, a, id); err != nil {
		return Review{}, err
	}
	if err := s.store.MarkPublished(ctx, id, a.ID); err != nil {
		return Review{}, err
	}
	slog.InfoContext(ctx, "[Service] 발행했다고 표시함", "reviewId", id)
	return s.Get(ctx, a, id)
}

// UnmarkPublished takes a schedule, a publish or an unknown outcome back (publication.unmark), so
// the review can be exported again.
func (s *Service) UnmarkPublished(ctx context.Context, a Actor, id string) (Review, error) {
	if _, err := s.own(ctx, a, id); err != nil {
		return Review{}, err
	}
	if err := s.store.UnmarkPublished(ctx, id, a.ID); err != nil {
		return Review{}, err
	}
	slog.InfoContext(ctx, "[Service] 발행 표시를 되돌림", "reviewId", id)
	return s.Get(ctx, a, id)
}

/* nextPublishDue is the first publishDueHour o'clock in Korea after t. */
func nextPublishDue(t time.Time) time.Time {
	t = t.In(post.KST)
	due := time.Date(t.Year(), t.Month(), t.Day(), publishDueHour, 0, 0, 0, post.KST)
	if !due.After(t) {
		due = due.AddDate(0, 0, 1)
	}
	return due
}

/*
publishDaily writes the schedules that passed to their rows once a day until the server ends. Every
read works them out by itself (publication.at), so a day it is missed changes nothing anyone sees.
*/
func (s *Service) publishDaily() {
	for {
		t := time.NewTimer(time.Until(nextPublishDue(now())))
		select {
		case <-s.base.Done():
			t.Stop()
			return
		case <-t.C:
		}
		n, err := s.store.PublishDue(s.base)
		if err != nil {
			slog.WarnContext(s.base, "[Service] 예약 시각이 지난 리뷰를 발행으로 적지 못함, 내일 다시 함", "err", err)
			continue
		}
		slog.InfoContext(s.base, "[Service] 예약 시각이 지난 리뷰를 발행으로 적음", "count", n)
	}
}
