// Package withdrawal consumes the user-withdrawn events auth publishes on a Redis Stream, so
// each service removes that user's data. Every service reads with its own consumer group.
//
// Java counterpart: com.zemnnni.common.withdrawal (UserWithdrawal, UserWithdrawalConsumer).
package withdrawal

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// Stream contract shared with the Java UserWithdrawal class.
const (
	Stream      = "myworld:events:user-withdrawn"
	FieldUserID = "userId"
	batch       = 50
)

// Handler removes one user's data. It must give the same result when called twice: a message
// is acknowledged only after Handler succeeds, so a failure means it runs again next round.
type Handler func(ctx context.Context, userID string) error

// Consume reads the stream with consumer group group until ctx ends. Each round it first
// re-reads messages this consumer took but never acknowledged, then new ones, and waits
// every between rounds. Redis being down only delays the work.
func Consume(ctx context.Context, rdb *redis.Client, group, consumer string, every time.Duration, handle Handler) {
	slog.Info("[withdrawal.Consume] 탈퇴 이벤트 소비 시작", "group", group, "every", every.String())
	groupReady := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
		if !groupReady {
			/* From 0 so withdrawals queued before the service first started are handled too. */
			err := rdb.XGroupCreateMkStream(ctx, Stream, group, "0").Err()
			if err == nil || strings.Contains(err.Error(), "BUSYGROUP") {
				groupReady = true
			} else if !errors.Is(err, context.Canceled) {
				slog.Warn("[withdrawal.Consume] 소비자 그룹 준비 실패, 다음 주기에 다시 시도", "group", group, "error", err.Error())
				continue
			}
		}
		if err := readOnce(ctx, rdb, group, consumer, handle); err != nil && !errors.Is(err, context.Canceled) {
			slog.Warn("[withdrawal.Consume] 탈퇴 이벤트 읽기 실패, 다음 주기에 다시 시도", "group", group, "error", err.Error())
			if strings.Contains(err.Error(), "NOGROUP") {
				groupReady = false
			}
		}
	}
}

func readOnce(ctx context.Context, rdb *redis.Client, group, consumer string, handle Handler) error {
	for _, start := range []string{"0", ">"} {
		res, err := rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group: group, Consumer: consumer, Streams: []string{Stream, start}, Count: batch, Block: -1,
		}).Result()
		if errors.Is(err, redis.Nil) {
			continue
		}
		if err != nil {
			return err
		}
		for _, s := range res {
			for _, m := range s.Messages {
				userID, _ := m.Values[FieldUserID].(string)
				if strings.TrimSpace(userID) == "" {
					slog.Warn("[withdrawal.Consume] userId 없는 메시지는 건너뜀", "group", group, "id", m.ID)
				} else if err := handle(ctx, userID); err != nil {
					/* Left unacknowledged: the "0" read picks it up next round. */
					slog.Error("[withdrawal.Consume] 탈퇴 회원 데이터 정리 실패, 다음 주기에 다시 시도", "group", group, "userId", userID, "error", err.Error())
					continue
				} else {
					slog.Info("[withdrawal.Consume] 탈퇴 회원 데이터 정리 완료", "group", group, "userId", userID)
				}
				if err := rdb.XAck(ctx, Stream, group, m.ID).Err(); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
