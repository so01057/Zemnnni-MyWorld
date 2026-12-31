package comment

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// Withdrawal stream contract, shared with myworld-common's UserWithdrawal (Java).
const (
	withdrawalStream = "myworld:events:user-withdrawn"
	withdrawalGroup  = "myworld-blog"
	withdrawalField  = "userId"
	consumerName     = "blog-1"
	withdrawalBatch  = 50
)

// ConsumeWithdrawals reads user-withdrawn events with the blog's own consumer group and
// calls remove for each user, which must be safe to run twice. A user it fails for is tried again
// next round and does not hold up the others. It goes on until ctx ends, like the Java consumer.
func ConsumeWithdrawals(ctx context.Context, rdb *redis.Client, remove func(ctx context.Context, userID string) error, every time.Duration) {
	slog.Info("[ConsumeWithdrawals] 탈퇴 이벤트 소비 시작", "group", withdrawalGroup, "every", every.String())
	groupReady := false
	for {
		if !groupReady {
			err := rdb.XGroupCreateMkStream(ctx, withdrawalStream, withdrawalGroup, "0").Err()
			if err == nil || strings.Contains(err.Error(), "BUSYGROUP") {
				groupReady = true
			} else {
				slog.Warn("[ConsumeWithdrawals] 소비자 그룹 준비 실패, 다음 주기에 다시 시도", "error", err.Error())
			}
		}
		if groupReady {
			if err := readOnce(ctx, rdb, remove); err != nil && !errors.Is(err, context.Canceled) {
				slog.Warn("[ConsumeWithdrawals] 탈퇴 이벤트 읽기 실패, 다음 주기에 다시 시도", "error", err.Error())
				if strings.Contains(err.Error(), "NOGROUP") {
					groupReady = false
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// readOnce first re-reads every message this consumer took but never acknowledged, batch by batch
// from "0", so any number of failing ones cannot hide the ones after them. Then ">" reads new ones.
func readOnce(ctx context.Context, rdb *redis.Client, remove func(ctx context.Context, userID string) error) error {
	for start := "0"; start != ""; {
		last, err := readBatch(ctx, rdb, remove, start)
		if err != nil {
			return err
		}
		start = last
	}
	_, err := readBatch(ctx, rdb, remove, ">")
	return err
}

// readBatch handles one batch after start and returns its last message ID, empty when there was none.
func readBatch(ctx context.Context, rdb *redis.Client, remove func(ctx context.Context, userID string) error, start string) (string, error) {
	res, err := rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group: withdrawalGroup, Consumer: consumerName, Streams: []string{withdrawalStream, start}, Count: withdrawalBatch, Block: -1,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	last := ""
	for _, s := range res {
		for _, m := range s.Messages {
			last = m.ID
			userID, _ := m.Values[withdrawalField].(string)
			if userID != "" {
				if err := remove(ctx, userID); err != nil {
					/* Left unacknowledged: the read from "0" picks it up next round. The others go on. */
					slog.Error("[ConsumeWithdrawals] 탈퇴 회원 데이터 정리 실패, 다음 주기에 다시 시도", "userId", userID, "error", err.Error())
					continue
				}
			}
			if err := rdb.XAck(ctx, withdrawalStream, withdrawalGroup, m.ID).Err(); err != nil {
				return "", err
			}
		}
	}
	return last, nil
}

// ForgetOldIPsDaily clears expired IP hashes now and then once a day.
func ForgetOldIPsDaily(ctx context.Context, svc *Service) {
	for {
		if n, err := svc.ForgetOldIPs(ctx); err != nil && !errors.Is(err, context.Canceled) {
			slog.Warn("[ForgetOldIPsDaily] IP 해시 정리 실패", "error", err.Error())
		} else if n > 0 {
			slog.Info("[ForgetOldIPsDaily] 오래된 IP 해시 정리", "rows", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(24 * time.Hour):
		}
	}
}
