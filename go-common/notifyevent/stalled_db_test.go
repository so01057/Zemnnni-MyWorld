package notifyevent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
)

/* The points at which fakeDB can stop answering. All but the first are how a statement starts. */
const (
	atConnect  = "connect"
	atBegin    = "begin"
	atClaim    = "SELECT event_id"
	atDelete   = "DELETE"
	atCommit   = "commit"
	atRollback = "rollback"
)

/* Short enough for a test, long enough for a round trip on a busy machine. */
var testLimits = stepLimits{read: 500 * time.Millisecond, del: 500 * time.Millisecond, rollback: 500 * time.Millisecond}

/*
fakeDB speaks just enough of the Postgres protocol for relayOnce, and can go quiet at one point
while its connections stay open. Rows are locked, deleted and given back as Postgres does it: a
connection the client gave up on goes on with its statement once the database answers again.
*/
type fakeDB struct {
	ln net.Listener

	mu      sync.Mutex
	rows    []Event
	locked  map[string]int
	quietAt string
	answer  chan struct{}
}

func newFakeDB(t *testing.T, count int) (*fakeDB, *pgxpool.Pool) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	db := &fakeDB{ln: ln, locked: map[string]int{}, answer: make(chan struct{})}
	for i := range count {
		e := newEvent(i)
		e.EventID, e.Version = ids.NewULID(), Version
		db.rows = append(db.rows, e)
	}
	go func() {
		for id := 1; ; id++ {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go db.serve(conn, id)
		}
	}()

	pc, err := pgxpool.ParseConfig(fmt.Sprintf("postgres://it@%s/it?sslmode=disable&pool_max_conns=4", ln.Addr()))
	if err != nil {
		t.Fatal(err)
	}
	pc.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	pool, err := pgxpool.NewWithConfig(context.Background(), pc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.answerAgain()
		pool.Close()
		_ = ln.Close()
	})
	return db, pool
}

func (db *fakeDB) goQuiet(at string) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.quietAt, db.answer = at, make(chan struct{})
}

func (db *fakeDB) answerAgain() {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.quietAt != "" {
		db.quietAt = ""
		close(db.answer)
	}
}

func (db *fakeDB) waitAt(point string) {
	db.mu.Lock()
	quiet, answer := db.quietAt != "" && strings.HasPrefix(point, db.quietAt), db.answer
	db.mu.Unlock()
	if quiet {
		<-answer
	}
}

func (db *fakeDB) left() int {
	db.mu.Lock()
	defer db.mu.Unlock()
	return len(db.rows)
}

func (db *fakeDB) serve(conn net.Conn, id int) {
	defer func() { _ = conn.Close() }()
	db.waitAt(atConnect)
	b := pgproto3.NewBackend(conn, conn)
	start, err := b.ReceiveStartupMessage()
	if err != nil {
		return
	}
	/* Giving up on a statement also opens a connection that asks to cancel it. */
	if _, ok := start.(*pgproto3.StartupMessage); !ok {
		return
	}
	b.Send(&pgproto3.AuthenticationOk{})
	b.Send(&pgproto3.ParameterStatus{Name: "standard_conforming_strings", Value: "on"})
	b.Send(&pgproto3.ParameterStatus{Name: "client_encoding", Value: "UTF8"})
	b.Send(&pgproto3.BackendKeyData{ProcessID: uint32(id), SecretKey: []byte{0, 0, 0, 1}})
	b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
	if b.Flush() != nil {
		return
	}

	var deleted []string
	end := func(commit bool) {
		db.mu.Lock()
		defer db.mu.Unlock()
		if commit {
			db.rows = slices.DeleteFunc(db.rows, func(e Event) bool { return slices.Contains(deleted, e.EventID) })
		}
		deleted = nil
		for k, holder := range db.locked {
			if holder == id {
				delete(db.locked, k)
			}
		}
	}
	defer end(false)
	status := byte('I')
	for {
		msg, err := b.Receive()
		if err != nil {
			return
		}
		q, ok := msg.(*pgproto3.Query)
		if !ok {
			return
		}
		sql := strings.TrimSpace(q.String)
		db.waitAt(sql)
		switch {
		case strings.HasPrefix(sql, atBegin):
			status = 'T'
		case strings.HasPrefix(sql, atClaim):
			db.claimRows(b, id)
		case strings.HasPrefix(sql, atDelete):
			db.mu.Lock()
			for _, e := range db.rows {
				if strings.Contains(sql, e.EventID) {
					deleted = append(deleted, e.EventID)
				}
			}
			db.mu.Unlock()
		case strings.HasPrefix(sql, atCommit), strings.HasPrefix(sql, atRollback):
			end(strings.HasPrefix(sql, atCommit))
			status = 'I'
		}
		b.Send(&pgproto3.CommandComplete{CommandTag: []byte("OK")})
		b.Send(&pgproto3.ReadyForQuery{TxStatus: status})
		if b.Flush() != nil {
			return
		}
	}
}

func (db *fakeDB) claimRows(b *pgproto3.Backend, id int) {
	var fields []pgproto3.FieldDescription
	for i := range 11 {
		oid := uint32(pgtype.VarcharOID)
		if i == 10 {
			oid = pgtype.TimestampOID
		}
		fields = append(fields, pgproto3.FieldDescription{Name: fmt.Appendf(nil, "c%d", i), DataTypeOID: oid, DataTypeSize: -1, TypeModifier: -1})
	}
	b.Send(&pgproto3.RowDescription{Fields: fields})
	db.mu.Lock()
	defer db.mu.Unlock()
	for _, e := range db.rows {
		if _, held := db.locked[e.EventID]; held {
			continue
		}
		db.locked[e.EventID] = id
		var values [][]byte
		for _, v := range []string{e.EventID, e.Version, e.UserID, e.Service, e.Type, e.Title, e.Body, e.Path, e.Level, e.DedupeKey,
			e.OccurredAt.UTC().Format("2006-01-02 15:04:05.999999")} {
			values = append(values, []byte(v))
		}
		b.Send(&pgproto3.DataRow{Values: values})
	}
}

/* sentEvents counts how often each event went out. */
type sentEvents struct {
	mu    sync.Mutex
	times map[string]int
}

func (s *sentEvents) send(_ context.Context, e Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.times == nil {
		s.times = map[string]int{}
	}
	s.times[e.EventID]++
	return nil
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("did not happen: %s", what)
}

/* The whole outage: the database goes quiet, the relay reports it, the database answers, the rows go out. */
func TestRelayGoesOnAfterADatabaseThatDidNotAnswer(t *testing.T) {
	cases := []struct {
		at, step string
		/* How often an event may go out. */
		most int
	}{
		{atConnect, stepRead, 1},
		{atBegin, stepRead, 1},
		{atClaim, stepRead, 1},
		/* Every connection that gave up holds its rows, so one round sent them before the answer. */
		{atDelete, stepDelete, 2},
		{atCommit, stepDelete, 1},
	}
	for _, c := range cases {
		t.Run(c.at, func(t *testing.T) {
			t.Parallel()
			const count = 7
			db, pool := newFakeDB(t, count)
			want := slices.Clone(db.rows)
			db.goQuiet(c.at)

			rec, out := &lineRecorder{}, &sentEvents{}
			failures := newFailureLog(itTable)
			failures.logger = slog.New(rec)
			ctx, cancel := context.WithCancel(context.Background())
			stopped := make(chan struct{})
			go func() {
				defer close(stopped)
				relayLoop(ctx, itTable, 5*time.Millisecond, func(ctx context.Context) (int, bool, error) {
					return relayOnce(ctx, pool, itTable, out.send, testLimits)
				}, failures)
			}()
			defer func() {
				db.answerAgain()
				cancel()
				<-stopped
			}()

			eventually(t, "a line about the failure", func() bool { return len(rec.all()) > 0 })
			first := rec.all()[0]
			if first.msg != msgFirst || first.attrs["step"] != c.step || first.attrs["error"] != "timeout" {
				t.Fatalf("first line = %q %v, want step %s and timeout", first.msg, first.attrs, c.step)
			}
			if n := db.left(); n != count {
				t.Fatalf("%d of %d rows left while the database is quiet", n, count)
			}

			db.answerAgain()
			eventually(t, "every row out of the table", func() bool { return db.left() == 0 })
			out.mu.Lock()
			defer out.mu.Unlock()
			for _, e := range want {
				if n := out.times[e.EventID]; n < 1 || n > c.most {
					t.Errorf("event %s went out %d times, want 1 to %d", e.EventID, n, c.most)
				}
			}
		})
	}
}

func TestRelayLogsTheRecoveryAfterADatabaseThatDidNotAnswer(t *testing.T) {
	t.Parallel()
	db, pool := newFakeDB(t, 1)
	db.goQuiet(atClaim)
	f, rec, _ := newTestFailureLog()
	out := &sentEvents{}
	_, _, err := relayOnce(context.Background(), pool, itTable, out.send, testLimits)
	f.failed(err)
	db.answerAgain()
	eventually(t, "a round that sends the row", func() bool {
		sent, _, err := relayOnce(context.Background(), pool, itTable, out.send, testLimits)
		if err == nil && sent == 1 {
			f.succeeded()
		}
		return sent == 1
	})
	wantLines(t, rec.all(), msgFirst, msgBack)
}

/* A connection that was cut off mid-statement must not serve the next caller. */
func TestRelayDropsTheConnectionItGaveUpOn(t *testing.T) {
	redisDown := errors.New("redis down")
	for _, at := range []string{atBegin, atClaim, atDelete, atCommit, atRollback} {
		t.Run(at, func(t *testing.T) {
			t.Parallel()
			db, pool := newFakeDB(t, 1)
			if err := pool.Ping(context.Background()); err != nil {
				t.Fatal(err)
			}
			if n := pool.Stat().IdleConns(); n != 1 {
				t.Fatalf("%d idle connections before the round, want 1", n)
			}
			db.goQuiet(at)
			send := (&sentEvents{}).send
			if at == atRollback {
				send = func(context.Context, Event) error { return redisDown }
			}
			var err error
			done := make(chan struct{})
			go func() {
				defer close(done)
				_, _, err = relayOnce(context.Background(), pool, itTable, send, testLimits)
			}()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("the round did not end")
			}
			if at == atRollback && !errors.Is(err, redisDown) {
				t.Fatalf("error = %v, want the failed send", err)
			}
			if at != atRollback && errorClass(err) != "timeout" {
				t.Fatalf("error = %v, want a timeout", err)
			}
			if n := pool.Stat().IdleConns(); n != 0 {
				t.Fatalf("%d connections back in the pool, want none", n)
			}
		})
	}
}

func TestRelayShutdownWhileReadingIsNotAFailure(t *testing.T) {
	t.Parallel()
	db, pool := newFakeDB(t, 1)
	db.goQuiet(atClaim)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	limits := testLimits
	limits.read = 10 * time.Second
	if _, _, err := relayOnce(ctx, pool, itTable, (&sentEvents{}).send, limits); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

/* The limit of the read must not reach into the send, and a shutdown must not cut the delete short. */
func TestRelayDeletesWhatItSentAfterASlowSendAndAShutdown(t *testing.T) {
	t.Parallel()
	db, pool := newFakeDB(t, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	limits := testLimits
	limits.del = 10 * time.Second
	sent, _, err := relayOnce(ctx, pool, itTable, func(context.Context, Event) error {
		time.Sleep(limits.read + 100*time.Millisecond)
		cancel()
		return nil
	}, limits)
	if err != nil || sent != 1 || db.left() != 0 {
		t.Fatalf("relayOnce = %d, %v with %d rows left, want the row sent and deleted", sent, err, db.left())
	}
}

/* What the drivers really return names the host, the port and the user. None of it may be logged. */
func TestFailureLogKeepsConnectionDetailsOut(t *testing.T) {
	const host, ip, port, user = "db.made-up.example", "192.0.2.17", "54329", "made_up_user"
	addr := &net.TCPAddr{IP: net.ParseIP(ip), Port: 54329}
	connect := func(lookup, dial error) error {
		pc, err := pgxpool.ParseConfig(fmt.Sprintf("postgres://%s@%s:%s/made_up_db?sslmode=disable", user, host, port))
		if err != nil {
			t.Fatal(err)
		}
		pc.ConnConfig.LookupFunc = func(context.Context, string) ([]string, error) { return []string{ip}, lookup }
		pc.ConnConfig.DialFunc = func(context.Context, string, string) (net.Conn, error) { return nil, dial }
		pool, err := pgxpool.NewWithConfig(context.Background(), pc)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		_, _, err = relayOnce(context.Background(), pool, itTable, (&sentEvents{}).send, testLimits)
		if err == nil || !strings.Contains(err.Error(), user) {
			t.Fatalf("error = %v, want one that names the user, or this test shows nothing", err)
		}
		return err
	}
	send := func(err error) error {
		return &roundError{step: stepSend, eventID: "01JZZZZZZZZZZZZZZZZZZZZZZZ", err: err}
	}
	cases := []struct {
		name             string
		err              error
		class, errorType string
	}{
		{"database refuses", connect(nil, &net.OpError{Op: "dial", Net: "tcp", Addr: addr, Err: errors.New("connection refused")}), "net.dial", ""},
		{"database name unknown", connect(&net.DNSError{Err: "no such host", Name: host, IsNotFound: true}, nil), "other", "*net.DNSError"},
		{"database login", &pgconn.PgError{Code: "28P01", Message: `password authentication failed for user "` + user + `"`}, "pg.28P01", ""},
		{"redis refuses", send(&net.OpError{Op: "dial", Net: "tcp", Addr: addr, Err: errors.New("connection refused")}), "net.dial", ""},
		{"redis moved", send(redisReply("MOVED 1 " + ip + ":" + port)), "redis.MOVED", ""},
		{"redis reply without a code", send(redisReply(host + ":" + port + " is away")), "redis.other", ""},
		{"cut off", fmt.Errorf("%s:%s: %w", host, port, io.ErrUnexpectedEOF), "eof", ""},
		{"unknown", fmt.Errorf("%s@%s: %w", user, host, errors.New(ip)), "other", "*errors.errorString"},
		{"unknown, joined", errors.Join(&net.AddrError{Err: "bad", Addr: host}, errors.New(ip)), "other", "*net.AddrError"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, rec, clock := newTestFailureLog()
			/* All three kinds of WARN line. */
			f.failed(c.err)
			clock.advance(repeatEvery)
			f.failed(c.err)
			f.failed(&roundError{step: stepDelete, err: errors.New("something else")})
			f.failed(c.err)
			lines := rec.all()
			wantLines(t, lines, msgFirst, msgOngoing, msgChanged, msgChanged)
			for _, i := range []int{0, 1, 3} {
				if got := lines[i].attrs; got["error"] != c.class || got["errorType"] != c.errorType {
					t.Errorf("line %d: error = %q, errorType = %q, want %q, %q", i, got["error"], got["errorType"], c.class, c.errorType)
				}
			}
			for _, l := range lines {
				for _, secret := range []string{host, ip, port, user} {
					if text := fmt.Sprint(l.msg, l.attrs); strings.Contains(text, secret) {
						t.Errorf("the line has %q: %s", secret, text)
					}
				}
			}
		})
	}
}
