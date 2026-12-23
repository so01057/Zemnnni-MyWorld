package inbox

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
)

// The consumer group and consumer this service reads the notification stream with. The
// consumer name is fixed, not the host name: a restarted pod must find the messages the old
// one took and never finished. Two replicas sharing the name may both store one message, and
// the dedupe key keeps a single row.
const (
	Group        = "myworld-notify"
	ConsumerName = "main"
	batch        = 50
)

// Saver stores one received event. An error means "try again later".
type Saver interface {
	Save(ctx context.Context, e notifyevent.Event) (bool, error)
}

/* stream is the part of Redis the consumer uses, so its rules can be tested without Redis. */
type stream interface {
	/* EnsureGroup creates the stream and the group when they are missing. */
	EnsureGroup(ctx context.Context) error
	/* Read returns this consumer's unfinished messages after id start, or with start ">" new ones, waiting up to block. */
	Read(ctx context.Context, start string, block time.Duration) ([]redis.XMessage, error)
	/* Done acknowledges the messages and removes them from the stream. */
	Done(ctx context.Context, ids []string) error
}

// Consumer moves notification events from the stream into the inbox.
type Consumer struct {
	stream stream
	saver  Saver
	every  time.Duration
}

func NewConsumer(rdb *redis.Client, saver Saver, every time.Duration) *Consumer {
	return &Consumer{stream: redisStream{rdb: rdb}, saver: saver, every: every}
}

/*
Run reads until ctx ends. Redis being down, or the database, only delays the work: nothing is
acknowledged before it is stored. When the group is gone (Redis was emptied) it is made again
from the start of the stream.
*/
func (c *Consumer) Run(ctx context.Context) {
	slog.Info("[inbox.Consumer] 알림 이벤트 소비 시작", "group", Group, "every", c.every.String())
	ready := false
	for ctx.Err() == nil {
		if !ready {
			if err := c.stream.EnsureGroup(ctx); err != nil {
				if ctx.Err() == nil {
					slog.Warn("[inbox.Consumer] 소비자 그룹 준비 실패, 다음 주기에 다시 시도", "group", Group, "error", err.Error())
				}
				pause(ctx, c.every)
				continue
			}
			ready = true
		}
		failed, err := c.round(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			slog.Warn("[inbox.Consumer] 알림 이벤트 읽기 실패, 다음 주기에 다시 시도", "group", Group, "error", err.Error())
			if strings.Contains(err.Error(), "NOGROUP") {
				ready = false
				continue
			}
		}
		if err != nil || failed > 0 {
			pause(ctx, c.every)
		}
	}
}

/*
round first goes through every message this consumer took and never finished, then waits for new
ones. It returns how many messages could not be stored; those stay unacknowledged for the next round.
*/
func (c *Consumer) round(ctx context.Context) (failed int, err error) {
	start := "0"
	for {
		msgs, err := c.stream.Read(ctx, start, 0)
		if err != nil {
			return failed, err
		}
		if len(msgs) == 0 {
			break
		}
		n, err := c.handle(ctx, msgs)
		failed += n
		if err != nil {
			return failed, err
		}
		/* A full batch that all failed means the database is down, not that the messages are bad:
		   stop here and let the next round start over, so an outage costs one batch per round. */
		if n == batch {
			return failed, nil
		}
		/* Otherwise move past the ones that failed too, so they never hold back what is behind them. */
		start = msgs[len(msgs)-1].ID
	}
	msgs, err := c.stream.Read(ctx, ">", c.every)
	if err != nil {
		return failed, err
	}
	n, err := c.handle(ctx, msgs)
	return failed + n, err
}

func (c *Consumer) handle(ctx context.Context, msgs []redis.XMessage) (failed int, err error) {
	done := make([]string, 0, len(msgs))
	for _, m := range msgs {
		e, err := notifyevent.Parse(m.Values)
		if err != nil {
			/* It will never become valid. The unchecked fields are cut short before they reach the log. */
			slog.WarnContext(ctx, "[inbox.Consumer] 계약에 맞지 않는 알림 이벤트를 버림", "id", m.ID, "eventId", clip(e.EventID),
				"service", clip(e.Service), "type", clip(e.Type), "version", clip(e.Version), "reason", err.Error())
			done = append(done, m.ID)
			continue
		}
		stored, err := c.saver.Save(ctx, e)
		if err != nil {
			failed++
			if ctx.Err() == nil {
				slog.ErrorContext(ctx, "[inbox.Consumer] 알림 저장 실패, 다음 주기에 다시 시도", "id", m.ID, "eventId", e.EventID,
					"service", e.Service, "type", e.Type, "error", err.Error())
			}
			continue
		}
		slog.InfoContext(ctx, "[inbox.Consumer] 알림 이벤트 처리", "id", m.ID, "eventId", e.EventID, "service", e.Service,
			"type", e.Type, "stored", stored)
		done = append(done, m.ID)
	}
	if len(done) == 0 {
		return failed, nil
	}
	return failed, c.stream.Done(ctx, done)
}

const clipLen = 60

func clip(s string) string {
	if r := []rune(s); len(r) > clipLen {
		return string(r[:clipLen])
	}
	return s
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

/* redisStream is stream on the contract's Redis Stream. */
type redisStream struct {
	rdb *redis.Client
}

func (s redisStream) EnsureGroup(ctx context.Context) error {
	/* From 0 so events published before the service first started are received too. */
	err := s.rdb.XGroupCreateMkStream(ctx, notifyevent.Stream, Group, "0").Err()
	if err != nil && strings.Contains(err.Error(), "BUSYGROUP") {
		return nil
	}
	return err
}

func (s redisStream) Read(ctx context.Context, start string, block time.Duration) ([]redis.XMessage, error) {
	/* go-redis reads Block 0 as "wait for ever" and a negative Block as "do not wait". */
	if block <= 0 {
		block = -1
	}
	res, err := s.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group: Group, Consumer: ConsumerName, Streams: []string{notifyevent.Stream, start}, Count: batch, Block: block,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []redis.XMessage
	for _, st := range res {
		out = append(out, st.Messages...)
	}
	return out, nil
}

/*
Done acknowledges and deletes in one transaction. This service is the stream's only reader, so a
handled message has no one left to read it, and deleting keeps titles and bodies from piling up
in Redis.
*/
func (s redisStream) Done(ctx context.Context, ids []string) error {
	_, err := s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.XAck(ctx, notifyevent.Stream, Group, ids...)
		p.XDel(ctx, notifyevent.Stream, ids...)
		return nil
	})
	return err
}
