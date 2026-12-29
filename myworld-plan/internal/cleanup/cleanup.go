// Package cleanup removes a withdrawn user's plan data when auth publishes the withdrawal. It
// gives the same result when run twice. Calendars go through calendar.ReleaseCalendarsOf
// (ownership moves on, lone calendars are deleted, memberships end); personal data
// (notifications, settings, push subscriptions, period records and links, assignments,
// membership) is deleted. Events and comments in shared calendars stay; auth shows their author
// as a withdrawn member, and so do day photos and gifticons in shared calendars (uploader stays in
// the rows and history). A calendar deleted here loses its stored files once the transaction commits.
// The user's event extractions, their candidates and their stored sources are deleted; events
// already made from them are events like any other.
//
// Java counterpart: com.zemnnni.plan.domain.membership.service.UserWithdrawalCleanupService.
package cleanup

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/calendar"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

// Service runs the cleanup in one transaction.
type Service struct {
	pool     *pgxpool.Pool
	files    calendar.Files
	extracts Extractions
}

// Extractions is what the cleanup needs of event extractions. LockUser runs first in the
// transaction, so the cleanup locks extractions, calendars and candidates in the order saving a
// candidate does. RemoveUser removes the stored sources after the rows are committed away.
type Extractions interface {
	LockUser(ctx context.Context, tx platform.DB, userID string) error
	RemoveUser(ctx context.Context, userID string)
}

func NewService(pool *pgxpool.Pool, files calendar.Files, extracts Extractions) *Service {
	return &Service{pool: pool, files: files, extracts: extracts}
}

// personal lists the per-user deletes in order, with a name for the log. Assignments are
// deleted again here to catch ones left in calendars the user no longer belongs to.
var personal = []struct{ name, sql string }{
	{"assignees", `DELETE FROM pl_event_assignees WHERE user_id = $1`},
	{"ruleAssignees", `DELETE FROM pl_recurrence_rule_assignees WHERE user_id = $1`},
	{"eventLogs", `DELETE FROM pl_event_notification_logs WHERE user_id = $1`},
	{"notifications", `DELETE FROM pl_notifications WHERE user_id = $1`},
	{"pushes", `DELETE FROM pl_push_subscriptions WHERE user_id = $1`},
	{"settings", `DELETE FROM pl_user_settings WHERE user_id = $1`},
	{"markers", `DELETE FROM pl_period_markers WHERE user_id = $1`},
	{"shares", `DELETE FROM pl_period_shares WHERE owner_id = $1 OR viewer_id = $1`},
	{"extractionItems", `DELETE FROM pl_event_extraction_items WHERE extraction_id IN (SELECT id FROM pl_event_extractions WHERE user_id = $1)`},
	{"extractions", `DELETE FROM pl_event_extractions WHERE user_id = $1`},
	{"members", `DELETE FROM pl_service_member WHERE user_id = $1`},
}

// RemoveUser is the withdrawal.Handler for the "plan" consumer group.
func (s *Service) RemoveUser(ctx context.Context, userID string) error {
	var purged []string
	var attrs []any
	err := platform.InTxRetry(ctx, s.pool, func(tx platform.DB) error {
		if err := s.extracts.LockUser(ctx, tx, userID); err != nil {
			return err
		}
		release, err := calendar.ReleaseCalendarsOf(ctx, tx, userID)
		purged = release.PurgedIDs
		if err != nil {
			return err
		}
		attrs = []any{"userId", userID, "transferred", release.Transferred, "purged", release.Purged, "left", release.Left}
		for _, p := range personal {
			n, err := platform.Affected(ctx, tx, p.sql, userID)
			if err != nil {
				return err
			}
			attrs = append(attrs, p.name, n)
		}
		return nil
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "[UserWithdrawalCleanupService] 탈퇴 회원 데이터 삭제", attrs...)
	for _, id := range purged {
		s.files.RemoveCalendar(ctx, id)
	}
	s.extracts.RemoveUser(ctx, userID)
	return nil
}
