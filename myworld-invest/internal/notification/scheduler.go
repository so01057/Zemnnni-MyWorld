package notification

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
)

var kst = mustZone("Asia/Seoul")

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// Scheduler is MorningBriefScheduler: every minute it sends the active settings whose notify
// time is the current KST HH:mm.
type Scheduler struct {
	settings *SettingService
	repo     *Repository
	brief    *BriefBuilder
	mail     *Mailer
	kakao    *KakaoClient
}

func NewScheduler(settings *SettingService, repo *Repository, brief *BriefBuilder, mail *Mailer, kakao *KakaoClient) *Scheduler {
	return &Scheduler{settings: settings, repo: repo, brief: brief, mail: mail, kakao: kakao}
}

// Run ticks at second 0 of every minute until ctx ends.
func (s *Scheduler) Run(ctx context.Context) {
	for {
		now := time.Now()
		next := now.Truncate(time.Minute).Add(time.Minute)
		select {
		case <-ctx.Done():
			return
		case <-time.After(next.Sub(now)):
		}
		s.Tick(ctx, next)
	}
}

// Tick sends the briefs due at the given minute. A failing setting does not stop the others.
func (s *Scheduler) Tick(ctx context.Context, at time.Time) {
	hhmm := at.In(kst).Format("15:04")
	targets, err := s.repo.ActiveAt(ctx, hhmm)
	if err != nil {
		slog.ErrorContext(ctx, "[MorningBriefScheduler] 대상 조회 실패", "time", hhmm, "error", logsafe.Error(err))
		return
	}
	if len(targets) == 0 {
		return
	}
	slog.InfoContext(ctx, "[MorningBriefScheduler] 브리핑 발송 시작", "time", hhmm, "targets", len(targets))
	for _, t := range targets {
		if err := s.dispatch(ctx, t); err != nil {
			slog.ErrorContext(ctx, "[MorningBriefScheduler] 브리핑 발송 오류", "userId", t.UserID, "error", logsafe.Error(err))
		}
	}
}

// DispatchNow is the test send of one of the user's settings. Coded errors (not found, not
// yours) pass through; anything else is INV009.
func (s *Scheduler) DispatchNow(ctx context.Context, userID, settingID string) error {
	setting, err := s.settings.Owned(ctx, userID, settingID)
	if err == nil {
		err = s.dispatch(ctx, *setting)
	}
	if err == nil {
		return nil
	}
	if _, ok := err.(*response.Error); ok {
		return err
	}
	slog.ErrorContext(ctx, "[NotificationController] 테스트 발송 실패", "userId", userID, "settingId", logsafe.Number(settingID), "error", logsafe.Error(err))
	return httpx.ErrNotificationSendErr
}

func (s *Scheduler) dispatch(ctx context.Context, setting Setting) error {
	userID := setting.UserID
	watchList, err := s.settings.IncludedWatches(ctx, setting.ID)
	if err != nil {
		return err
	}
	/* one brief asks the brokers once: the e-mail and the KakaoTalk text share what it collected */
	brief := sync.OnceValue(func() Brief { return s.brief.Collect(ctx, userID, watchList) })
	if setting.EmailYn == ids.Yes && !jv.BlankOrNil(setting.EmailAddress) {
		label := "모닝 브리핑"
		if setting.Label != nil {
			label = *setting.Label
		}
		html := brief().HTMLEmail()
		subject := "📊 " + label + " · " + time.Now().In(kst).Format(time.DateOnly)
		s.mail.Send(ctx, *setting.EmailAddress, subject, html)
	}
	if setting.KakaoYn == ids.Yes {
		auth, err := s.settings.KakaoAuth(ctx, userID)
		if err != nil {
			return err
		}
		if auth != nil && auth.AccessToken != nil {
			text := brief().KakaoText()
			if err := s.kakao.SendToMe(ctx, auth, text); err != nil {
				slog.ErrorContext(ctx, "[MorningBriefScheduler] 카카오 발송 실패", "userId", userID, "error", logsafe.Error(err))
			}
		}
	}
	return nil
}
