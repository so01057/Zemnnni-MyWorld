package inbox

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

/*
The counts of one user's send requests: myworld:notify:send:{userId} is gone when its window ends,
myworld:notify:send-day:{userId}:{yyyymmdd} is one calendar day's.
*/
const (
	sendKeyPrefix    = "myworld:notify:send:"
	sendDayKeyPrefix = "myworld:notify:send-day:"
)

/* A request waits this long for Redis at most, so a Redis that does not answer is a quick 503. */
const (
	sendRedisTimeout = 2 * time.Second
	sendRedisIO      = time.Second
)

/* A day's count outlives its day a little, so pods whose clocks differ still share it around midnight. */
const sendDayGrace = time.Hour

/* The daily limit follows the Korean day. A fixed zone needs no time zone data, and Korea has no daylight saving. */
var kst = time.FixedZone("KST", 9*60*60)

type redisSendLimiter struct {
	rdb *redis.Client
	/* How many requests a user may make in one day. */
	daily int
	now   func() time.Time
}

// NewRedisSendLimiter counts in Redis, so the limits hold over all pods. daily is how many
// requests a user may make in one day (Asia/Seoul).
func NewRedisSendLimiter(rdb *redis.Client, daily int) sendLimiter {
	return redisSendLimiter{rdb: rdb.WithTimeout(sendRedisIO), daily: daily, now: time.Now}
}

/*
Take counts one request in the user's minute and, when the minute has room, in the user's day. A
request the minute refused is not counted in the day, so trying too fast does not use the day up.
*/
func (l redisSendLimiter) Take(ctx context.Context, userID string) (refusal, error) {
	ctx, cancel := context.WithTimeout(ctx, sendRedisTimeout)
	defer cancel()
	n, left, err := l.count(ctx, sendKeyPrefix+userID, SendWindow)
	if err != nil {
		return refusal{}, err
	}
	if n > SendLimit {
		return refusal{wait: max(left, time.Millisecond)}, nil
	}
	now := l.now().In(kst)
	untilMidnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, kst).Sub(now)
	n, _, err = l.count(ctx, sendDayKeyPrefix+userID+":"+now.Format("20060102"), untilMidnight+sendDayGrace)
	if err != nil {
		return refusal{}, err
	}
	if n > int64(l.daily) {
		return refusal{wait: untilMidnight, daily: true}, nil
	}
	return refusal{}, nil
}

/*
count adds one to a fixed window that opens with its first request, and returns the count and the
time left. The three commands run as one transaction: the key is made with its expiry, so no
failure can leave a count that never ends. A later request does not move the end of the window.
*/
func (l redisSendLimiter) count(ctx context.Context, key string, window time.Duration) (int64, time.Duration, error) {
	var n *redis.IntCmd
	var left *redis.DurationCmd
	_, err := l.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.SetNX(ctx, key, 0, window)
		n = p.Incr(ctx, key)
		left = p.PTTL(ctx, key)
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return n.Val(), left.Val(), nil
}
