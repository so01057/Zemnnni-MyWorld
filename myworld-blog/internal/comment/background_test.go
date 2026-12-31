package comment

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

/*
A user whose cleanup fails does not hold up the users after them, stays unacknowledged, and is
tried again next round.
*/
func TestReadOnceGoesOnAfterAFailure(t *testing.T) {
	ctx := t.Context()
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	defer rdb.Close()
	if err := rdb.XGroupCreateMkStream(ctx, withdrawalStream, withdrawalGroup, "0").Err(); err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{"a", "b", "c"} {
		if err := rdb.XAdd(ctx, &redis.XAddArgs{Stream: withdrawalStream, Values: map[string]any{withdrawalField: user}}).Err(); err != nil {
			t.Fatal(err)
		}
	}
	var failing string
	round := func() (tried []string, pending int64) {
		t.Helper()
		if err := readOnce(ctx, rdb, func(_ context.Context, userID string) error {
			tried = append(tried, userID)
			if userID == failing {
				return errors.New("made up")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		p, err := rdb.XPending(ctx, withdrawalStream, withdrawalGroup).Result()
		if err != nil {
			t.Fatal(err)
		}
		return tried, p.Count
	}

	failing = "b"
	if tried, pending := round(); !slices.Equal(tried, []string{"a", "b", "c"}) || pending != 1 {
		t.Fatalf("first round tried %v, %d left", tried, pending)
	}
	if tried, pending := round(); !slices.Equal(tried, []string{"b"}) || pending != 1 {
		t.Fatalf("second round tried %v, %d left", tried, pending)
	}
	failing = ""
	if tried, pending := round(); !slices.Equal(tried, []string{"b"}) || pending != 0 {
		t.Fatalf("third round tried %v, %d left", tried, pending)
	}
	if tried, _ := round(); len(tried) != 0 {
		t.Fatalf("done, but tried %v", tried)
	}
}
