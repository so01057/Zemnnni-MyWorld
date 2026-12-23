package live

import (
	"context"

	"github.com/redis/go-redis/v9"
)

// Channel is the Redis Pub/Sub channel signals travel on. Pub/Sub keeps nothing: a pod that is
// not subscribed at that moment misses the signal, which is why a reconnect makes screens read again.
const Channel = "myworld:notify:live"

type redisTransport struct {
	rdb *redis.Client
}

// NewRedisTransport carries signals over Redis Pub/Sub.
func NewRedisTransport(rdb *redis.Client) Transport { return redisTransport{rdb: rdb} }

func (t redisTransport) Publish(ctx context.Context, payload string) error {
	return t.rdb.Publish(ctx, Channel, payload).Err()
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
