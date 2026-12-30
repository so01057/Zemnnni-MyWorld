package live

import (
	"context"
	"math"
	"strconv"

	"github.com/redis/go-redis/v9"
)

// Channel is the Redis Pub/Sub channel signals travel on. Pub/Sub keeps nothing: a pod that is
// not subscribed at that moment misses the signal, which is why a reconnect makes screens read again.
const Channel = "myworld:notify:live"

type redisTransport struct {
	rdb *redis.Client
	/* Shares rdb's connections, and stops waiting for an answer when the ctx ends. go-redis does not by itself. */
	pub *redis.Client
}

// NewRedisTransport carries signals over Redis Pub/Sub.
func NewRedisTransport(rdb *redis.Client) Transport {
	/* WithTimeout gives the copy its own options, so this changes nothing for rdb. */
	pub := rdb.WithTimeout(rdb.Options().ReadTimeout)
	pub.Options().ContextTimeoutEnabled = true
	return redisTransport{rdb: rdb, pub: pub}
}

func (t redisTransport) Publish(ctx context.Context, payload string) error {
	return t.pub.Publish(ctx, Channel, payload).Err()
}

/*
Listen subscribes and stays subscribed: go-redis reconnects and subscribes again by itself, also
when Redis was not up at the start. Every subscription after the first means there was a gap.
*/
func (t redisTransport) Listen(ctx context.Context, on func(string), lost func()) {
	ps := t.rdb.Subscribe(ctx, Channel)
	defer func() { _ = ps.Close() }()
	ch := ps.ChannelWithSubscriptions()
	subscribed := false
	for {
		select {
		case <-ctx.Done():
			return
		case m, ok := <-ch:
			if !ok {
				return
			}
			switch v := m.(type) {
			case *redis.Subscription:
				if v.Kind != "subscribe" {
					continue
				}
				if subscribed {
					lost()
				}
				subscribed = true
			case *redis.Message:
				on(v.Payload)
			}
		}
	}
}

/*
The logout time auth writes and the gateway reads (AuthConstants.logoutKey on the Java side):
key auth:logout:{userId}, value the logout time in Unix milliseconds as digits, kept for as long
as a token can live.
*/
const logoutKeyPrefix = "auth:logout:"

/* One MGET asks for this many users at most. */
const logoutBatch = 500

type redisLogouts struct {
	rdb *redis.Client
}

// NewRedisLogouts reads the logout times auth keeps in Redis.
func NewRedisLogouts(rdb *redis.Client) Logouts { return redisLogouts{rdb: rdb} }

func (l redisLogouts) LoggedOutAt(ctx context.Context, userIDs []string) (map[string]int64, error) {
	found := map[string]int64{}
	for start := 0; start < len(userIDs); start += logoutBatch {
		batch := userIDs[start:min(start+logoutBatch, len(userIDs))]
		keys := make([]string, len(batch))
		for i, id := range batch {
			keys[i] = logoutKeyPrefix + id
		}
		values, err := l.rdb.MGet(ctx, keys...).Result()
		if err != nil {
			return nil, err
		}
		for i, v := range values {
			raw, ok := v.(string)
			if !ok {
				continue
			}
			at, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				/* The gateway cannot read this value either and lets none of the user's requests through. */
				at = math.MaxInt64
			}
			found[batch[i]] = at
		}
	}
	return found, nil
}
