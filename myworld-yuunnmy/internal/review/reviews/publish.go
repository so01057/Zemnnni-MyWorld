package reviews

import (
	"context"
	"log/slog"
	"net/http"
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
publication is where a review stands with Naver, as its row holds it. Every change goes through its
methods under the review's lock, so the rules are here and nowhere else. claimedAt is the last
publish claim whose outcome was not reported; unknown is true once an earlier claim ended that way
and nobody has said since whether that post went out.
*/
type publication struct {
	status      string
	scheduledAt *time.Time
	publishedAt *time.Time
	publishedBy *string
	claimedAt   *time.Time
	unknown     bool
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
	return p.claimedAt != nil && now.Before(p.claimedAt.Add(PublishClaimFor))
}

/* publishUnknown reports whether an app took a claim, never told the outcome and lost the claim. */
func (p publication) publishUnknown(now time.Time) bool {
	return p.unknown || (p.claimedAt != nil && !p.claimed(now))
}

/*
claim takes the review for one publish. A claim that ran out gives way, but its unknown outcome
stays known: the first post may be out there even if this attempt fails.
*/
func (p publication) claim(now time.Time) (publication, error) {
	if err := exportable(p.at(now).status); err != nil {
		return p, err
	}
	if p.claimed(now) {
		return p, ErrPublishClaimed
	}
	p.unknown, p.claimedAt = p.publishUnknown(now), &now
	return p, nil
}

/*
report applies the desktop app's result. On a review that is out already only the report that says
the same again is taken, and changes nothing. SAVED leaves a claim alone: saving in the editor is
not the outcome of a publish. FAILED ends it, since the app says the post did not go out.
*/
func (p publication) report(result string, scheduledAt *time.Time, now time.Time) (publication, error) {
	if err := exportable(p.at(now).status); err != nil {
		again := (result == ResultPublished && p.at(now).status == StatusPublished) ||
			(result == ResultScheduled && p.scheduledAt != nil && p.scheduledAt.Equal(*scheduledAt))
		if again {
			return p, nil
		}
		return p, err
	}
	switch result {
	case ResultSaved:
		p.status = StatusSaved
	case ResultFailed:
		p.claimedAt = nil
	case ResultScheduled:
		p = publication{status: StatusScheduled, scheduledAt: scheduledAt}
	case ResultPublished:
		p = publication{status: StatusPublished, publishedAt: &now, publishedBy: new(PublishedByApp)}
	}
	return p, nil
}

/* mark is the owner saying they published it. One that is published already stays as it is. */
func (p publication) mark(now time.Time) (publication, error) {
	switch p.at(now).status {
	case StatusPublished:
		return p, nil
	case StatusConfirmed, StatusSaved, StatusScheduled:
		return publication{status: StatusPublished, publishedAt: &now, publishedBy: new(PublishedByManual)}, nil
	}
	return p, ErrNotExportable
}

/*
unmark is the owner saying it is not out: the schedule or the publish was cancelled, the mark was a
slip, or an unknown outcome turned out to be nothing. The review is SAVED again when the app ever
saved it (saved), else CONFIRMED. It is refused while an app is publishing.
*/
func (p publication) unmark(saved bool, now time.Time) (publication, error) {
	switch p.at(now).status {
	case StatusPublished, StatusScheduled:
	case StatusConfirmed, StatusSaved:
		if p.claimed(now) {
			return p, ErrPublishClaimed
		}
	default:
		return p, ErrNotExportable
	}
	if saved {
		return publication{status: StatusSaved}, nil
	}
	return publication{status: StatusConfirmed}, nil
}

/* setPublication shows p in the review as it stands at now. */
func (r *Review) setPublication(p publication, now time.Time) {
	r.PublishUnknownYn = ids.YN(p.publishUnknown(now))
	p = p.at(now)
	r.Status, r.ScheduledAt, r.PublishedAt, r.PublishedBy = p.status, p.scheduledAt, p.publishedAt, p.publishedBy
}

// PublishClaim is a claim the desktop app holds: until ExpiresAt no other one is given for the review.
type PublishClaim struct {
	ReviewID  string    `json:"reviewId"`
	ClaimedAt time.Time `json:"claimedAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

/*
ClaimPublish gives the desktop app the review for PublishClaimFor, right before it presses publish
or schedule. Of many at the same time one gets it and the others 409 REVIEW050; a review that is
not confirmed, or is scheduled or published, answers 409 REVIEW028. The app ends the claim by
reporting SCHEDULED, PUBLISHED or FAILED (ReportSave). One it never ends runs out, and the review
shows publishUnknownYn Y until someone says what became of it.
*/
func (s *Service) ClaimPublish(ctx context.Context, a Actor, id string) (PublishClaim, error) {
	if _, err := s.own(ctx, a, id); err != nil {
		return PublishClaim{}, err
	}
	at, err := s.store.ClaimPublish(ctx, id, a.ID)
	if err != nil {
		return PublishClaim{}, err
	}
	slog.InfoContext(ctx, "[Service] 발행 잡음", "reviewId", id)
	return PublishClaim{ReviewID: id, ClaimedAt: at, ExpiresAt: at.Add(PublishClaimFor)}, nil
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
