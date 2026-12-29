package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/authclient"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/calendar"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/cleanup"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

/* removed records the calendars whose files are removed, in order. */
type removed struct {
	mu  sync.Mutex
	ids []string
}

func (r *removed) RemoveCalendar(_ context.Context, calendarID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ids = append(r.ids, calendarID)
}

/* LockUser and RemoveUser make removed the cleanup's Extractions too; these tests have none. */
func (r *removed) LockUser(context.Context, platform.DB, string) error { return nil }
func (r *removed) RemoveUser(context.Context, string)                  {}

/* afterRefusal runs do once, after the first commit the database refuses. */
type afterRefusal struct {
	mu sync.Mutex
	do func()
}

type tracedSQL struct{}

func (a *afterRefusal) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, tracedSQL{}, q.SQL)
}

func (a *afterRefusal) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryEndData) {
	if q.Err == nil || ctx.Value(tracedSQL{}) != "commit" {
		return
	}
	a.mu.Lock()
	do := a.do
	a.do = nil
	a.mu.Unlock()
	if do != nil {
		do()
	}
}

/* seedCalendar stores a calendar of owner; the memberships are stored by seedMember. */
func seedCalendar(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id, owner string) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO pl_calendars (id, calendar_name, color, owner_id, invite_code, use_yn)
		VALUES ($1, '시험', '#3172E0', $2, right($3, 12), 'Y')`, id, owner, id); err != nil {
		t.Fatal(err)
	}
}

/* seedMember stores a membership that began at joined ("" for none recorded). */
func seedMember(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id, calID, user, role, joined string) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO pl_calendar_members (id, calendar_id, user_id, member_role, create_dt)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::timestamp)`, id, calID, user, role, joined); err != nil {
		t.Fatal(err)
	}
}

// TestIntegrationReleaseAgain deletes calendars, by their owner and by the withdrawal cleanup, when
// the database refuses the commit: the files removed are those of the calendars the last run deleted,
// and none when it failed.
func TestIntegrationReleaseAgain(t *testing.T) {
	ctx := context.Background()
	admin := roomyDatabase(t, ctx, "myworld_plan_it_release_again")
	for _, q := range []string{
		`CREATE SEQUENCE it_commits`,
		`CREATE FUNCTION it_refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF nextval('it_commits') <= 100 THEN RAISE EXCEPTION 'refused by the test' USING ERRCODE = '40P01'; END IF;
			RETURN NULL; END $$`,
		`CREATE CONSTRAINT TRIGGER it_refuse AFTER DELETE ON pl_calendars DEFERRABLE INITIALLY DEFERRED
			FOR EACH ROW EXECUTE FUNCTION it_refuse()`,
		`CREATE CONSTRAINT TRIGGER it_refuse AFTER DELETE ON pl_calendar_members DEFERRABLE INITIALLY DEFERRED
			FOR EACH ROW EXECUTE FUNCTION it_refuse()`,
	} {
		if _, err := admin.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	hook := &afterRefusal{}
	cfg := admin.Config()
	cfg.ConnConfig.Tracer = hook
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	/* refuse makes the database refuse the next n commits that delete a calendar or a member. */
	refuse := func(t *testing.T, n int) {
		t.Helper()
		if _, err := admin.Exec(ctx, fmt.Sprintf(`ALTER SEQUENCE it_commits RESTART WITH %d`, 101-n)); err != nil {
			t.Fatal(err)
		}
	}

	const joined = "2026-12-01 09:00"
	for i, tc := range []struct {
		name     string
		withdraw bool
		refusals int
		between  string
		/* want are the calendars whose files are removed: 0 is the first of the user's two. */
		want   []int
		failed bool
		code   planerr.Code
	}{
		{name: "withdrawal, first commit", withdraw: true, want: []int{0, 1}},
		{name: "withdrawal, second commit", withdraw: true, refusals: 1, want: []int{0, 1}},
		{name: "withdrawal, someone joined in between", withdraw: true, refusals: 1, between: "join", want: []int{1}},
		{name: "withdrawal, no commit", withdraw: true, refusals: 2, failed: true},
		{name: "delete, first commit", want: []int{0}},
		{name: "delete, second commit", refusals: 1, want: []int{0}},
		{name: "delete, handed over in between", refusals: 1, between: "hand over", failed: true, code: planerr.CalendarOwnerOnly},
		{name: "delete, no commit", refusals: 2, failed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user, other := fmt.Sprintf("01itragus%d", i), fmt.Sprintf("01itragot%d", i)
			cals := []string{fmt.Sprintf("01itragcal%da", i), fmt.Sprintf("01itragcal%db", i)}
			for _, id := range cals {
				seedCalendar(t, ctx, admin, id, user)
				seedMember(t, ctx, admin, platform.NewID(), id, user, calendar.RoleOwner, joined)
			}
			hook.do = func() {
				if tc.between == "" {
					return
				}
				seedMember(t, ctx, admin, platform.NewID(), cals[0], other, calendar.RoleMember, joined)
				if tc.between == "hand over" {
					if _, err := admin.Exec(ctx, `UPDATE pl_calendar_members SET member_role = CASE user_id WHEN $2 THEN 'OWNER' ELSE 'MEMBER' END
						WHERE calendar_id = $1`, cals[0], other); err != nil {
						t.Error(err)
					}
				}
			}
			refuse(t, tc.refusals)
			files := &removed{}
			var err error
			if tc.withdraw {
				err = cleanup.NewService(pool, files, files).RemoveUser(ctx, user)
			} else {
				err = calendar.NewService(pool, authclient.New(""), files).Delete(ctx, cals[0], user)
			}
			if (err != nil) != tc.failed {
				t.Errorf("error %v, want one: %v", err, tc.failed)
			}
			var answer *response.Error
			if tc.code != "" && (!errors.As(err, &answer) || answer.Code != string(tc.code)) {
				t.Errorf("error %v, want %s", err, tc.code)
			}
			want := []string{}
			for _, n := range tc.want {
				want = append(want, cals[n])
			}
			if !slices.Equal(files.ids, want) {
				t.Errorf("files removed of %v, want %v", files.ids, want)
			}
			left, err := platform.Strings(admin.Query(ctx, `SELECT id FROM pl_calendars WHERE id = ANY($1) ORDER BY id`, cals))
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range cals {
				if slices.Contains(left, id) == slices.Contains(want, id) {
					t.Errorf("calendars left %v, files removed of %v", left, want)
				}
			}
		})
	}

	for refusals, stays := range []bool{false, false, true} {
		t.Run(fmt.Sprintf("leave, %d commits refused", refusals), func(t *testing.T) {
			owner, member, calID := fmt.Sprintf("01itraglow%d", refusals), fmt.Sprintf("01itraglmb%d", refusals), fmt.Sprintf("01itraglcal%d", refusals)
			seedCalendar(t, ctx, admin, calID, owner)
			seedMember(t, ctx, admin, platform.NewID(), calID, owner, calendar.RoleOwner, joined)
			seedMember(t, ctx, admin, platform.NewID(), calID, member, calendar.RoleMember, joined)
			refuse(t, refusals)
			files := &removed{}
			if err := calendar.NewService(pool, authclient.New(""), files).RemoveMember(ctx, calID, member, member); (err != nil) != stays {
				t.Errorf("error %v, want one: %v", err, stays)
			}
			if got, err := calendar.IsMember(ctx, admin, calID, member); err != nil || got != stays {
				t.Errorf("still a member: %v, %v, want %v", got, err, stays)
			}
			if len(files.ids) != 0 {
				t.Errorf("files removed of %v", files.ids)
			}
		})
	}
}

// TestIntegrationReleaseOrder withdraws a user of several calendars, as owner and as member, while
// one of them is in use: the cleanup has locked exactly the calendars with a lower id.
func TestIntegrationReleaseOrder(t *testing.T) {
	ctx := context.Background()
	pool := roomyDatabase(t, ctx, "myworld_plan_it_release_order")
	/* The user joined them in this order, which is neither that of the ids nor its reverse. */
	joinedOrder := []int{2, 0, 4, 1, 3}
	for held := range joinedOrder {
		t.Run(fmt.Sprint(held), func(t *testing.T) {
			user, other := fmt.Sprintf("01itrorus%d", held), fmt.Sprintf("01itrorot%d", held)
			id := func(n int) string { return fmt.Sprintf("01itrorcal%d%d", held, n) }
			for at, n := range joinedOrder {
				owner, member := user, other
				if n%2 == 1 {
					owner, member = other, user
				}
				seedCalendar(t, ctx, pool, id(n), owner)
				day := fmt.Sprintf("2026-12-%02d 09:00", at+1)
				seedMember(t, ctx, pool, platform.NewID(), id(n), owner, calendar.RoleOwner, day)
				seedMember(t, ctx, pool, platform.NewID(), id(n), member, calendar.RoleMember, day)
			}
			done := make(chan error, 1)
			if err := platform.InTx(ctx, pool, func(tx platform.DB) error {
				if _, err := tx.Exec(ctx, `SELECT id FROM pl_calendars WHERE id = $1 FOR UPDATE`, id(held)); err != nil {
					return err
				}
				go func() { done <- cleanup.NewService(pool, &removed{}, &removed{}).RemoveUser(ctx, user) }()
				waitFor(t, func() bool { return lockWaiters(ctx, pool) == 1 }, "the cleanup waits for the calendar")
				free, err := platform.Strings(pool.Query(ctx, `SELECT id FROM pl_calendars WHERE id LIKE $1 ORDER BY id FOR UPDATE SKIP LOCKED`,
					fmt.Sprintf("01itrorcal%d%%", held)))
				want := []string{}
				for n := held + 1; n < len(joinedOrder); n++ {
					want = append(want, id(n))
				}
				if !slices.Equal(free, want) {
					t.Errorf("calendars not locked yet %v, want %v", free, want)
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Error(err)
			}
		})
	}
}

// TestIntegrationReleaseGone withdraws a user whose first calendar goes away: the
// cleanup goes on with the rest.
func TestIntegrationReleaseGone(t *testing.T) {
	ctx := context.Background()
	pool := roomyDatabase(t, ctx, "myworld_plan_it_release_gone")
	for i, role := range []string{calendar.RoleOwner, calendar.RoleMember} {
		t.Run(role, func(t *testing.T) {
			user, other := fmt.Sprintf("01itrgnus%d", i), fmt.Sprintf("01itrgnot%d", i)
			gone, kept := fmt.Sprintf("01itrgncal%da", i), fmt.Sprintf("01itrgncal%db", i)
			owner, member := user, other
			if role == calendar.RoleMember {
				owner, member = other, user
			}
			for _, id := range []string{gone, kept} {
				seedCalendar(t, ctx, pool, id, owner)
				seedMember(t, ctx, pool, platform.NewID(), id, owner, calendar.RoleOwner, "2026-12-01 09:00")
				seedMember(t, ctx, pool, platform.NewID(), id, member, calendar.RoleMember, "2026-12-02 09:00")
			}
			files := &removed{}
			done := make(chan error, 1)
			if err := platform.InTx(ctx, pool, func(tx platform.DB) error {
				if _, err := calendar.Purge(ctx, tx, gone); err != nil {
					return err
				}
				go func() { done <- cleanup.NewService(pool, files, files).RemoveUser(ctx, user) }()
				waitFor(t, func() bool { return lockWaiters(ctx, pool) == 1 }, "the cleanup waits for the calendar")
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Errorf("withdrawal cleanup: %v", err)
			}
			got, err := calendar.MemberIDs(ctx, pool, kept)
			if err != nil || !slices.Equal(got, []string{other}) || len(files.ids) != 0 {
				t.Errorf("members %v, %v, want only the other one; files removed of %v", got, err, files.ids)
			}
		})
	}
}

/* lockWaiters counts the sessions of pool's database that wait for a lock. */
func lockWaiters(ctx context.Context, pool *pgxpool.Pool) int64 {
	n, _ := platform.Count(ctx, pool, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`)
	return n
}

// TestIntegrationReleaseSuccessor withdraws the owner of a shared calendar: the member who joined
// first owns it, whatever the order of the rows and ids; members without a join time come last.
func TestIntegrationReleaseSuccessor(t *testing.T) {
	ctx := context.Background()
	pool := roomyDatabase(t, ctx, "myworld_plan_it_successor")
	type joined struct{ row, user, at string }
	for i, tc := range []struct {
		name    string
		members []joined
		want    string
	}{
		{"last stored, highest id", []joined{{"1", "b", "2026-12-03 09:00"}, {"2", "a", "2026-12-04 09:00"}, {"3", "c", "2026-12-02 09:00"}}, "c"},
		{"first stored, lowest id", []joined{{"1", "a", "2026-12-02 09:00"}, {"2", "b", "2026-12-03 09:00"}, {"3", "c", "2026-12-04 09:00"}}, "a"},
		{"in the middle", []joined{{"3", "c", "2026-12-04 09:00"}, {"2", "b", "2026-12-02 09:00"}, {"1", "a", "2026-12-03 09:00"}}, "b"},
		{"same time, lower row id", []joined{{"2", "a", "2026-12-02 09:00"}, {"1", "b", "2026-12-02 09:00"}}, "b"},
		{"no time is last", []joined{{"1", "a", ""}, {"2", "b", "2026-12-02 09:00"}}, "b"},
		{"no times, lower row id", []joined{{"2", "a", ""}, {"1", "b", ""}}, "b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calID, owner := fmt.Sprintf("01itsuccal%d", i), fmt.Sprintf("01itsucow%d", i)
			seedCalendar(t, ctx, pool, calID, owner)
			seedMember(t, ctx, pool, calID+"-0", calID, owner, calendar.RoleOwner, "2026-12-01 09:00")
			for _, m := range tc.members {
				seedMember(t, ctx, pool, calID+"-"+m.row, calID, owner+m.user, calendar.RoleMember, m.at)
			}
			if err := cleanup.NewService(pool, &removed{}, &removed{}).RemoveUser(ctx, owner); err != nil {
				t.Fatal(err)
			}
			got, err := platform.Strings(pool.Query(ctx, `SELECT c.owner_id || ' ' || m.user_id FROM pl_calendars c
				JOIN pl_calendar_members m ON m.calendar_id = c.id AND m.member_role = 'OWNER' WHERE c.id = $1`, calID))
			if want := owner + tc.want; err != nil || !slices.Equal(got, []string{want + " " + want}) {
				t.Errorf("owner %v, %v, want %s", got, err, want)
			}
		})
	}
}
