package inbox

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

/* The count of one user's send requests: key myworld:notify:send:{userId}, gone when its window ends. */
const sendKeyPrefix = "myworld:notify:send:"

/* A request waits this long for Redis at most, so a Redis that does not answer is a quick 503. */
const (
	sendRedisTimeout = 2 * time.Second
	sendRedisIO      = time.Second
)

type redisSendLimiter struct {
	rdb *redis.Client
}

// NewRedisSendLimiter counts in Redis, so the limit holds over all pods.
func NewRedisSendLimiter(rdb *redis.Client) sendLimiter {
	return redisSendLimiter{rdb: rdb.WithTimeout(sendRedisIO)}
}

/*
Take counts one request in a fixed window that opens with the user's first request. The three
commands run as one transaction: the key is made with its expiry, so no failure can leave a count
that never ends. A refused request does not move the end of the window.
*/
func (l redisSendLimiter) Take(ctx context.Context, userID string) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, sendRedisTimeout)
	defer cancel()
	key := sendKeyPrefix + userID
	var n *redis.IntCmd
	var left *redis.DurationCmd
	_, err := l.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.SetNX(ctx, key, 0, SendWindow)
		n = p.Incr(ctx, key)
		left = p.PTTL(ctx, key)
		return nil
	})
	if err != nil {
		return 0, err
	}
	if n.Val() <= SendLimit {
		return 0, nil
	}
	return max(left.Val(), time.Millisecond), nil
}
