package event

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/calendar"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/holiday"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/notification"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/queryrange"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/recurrence"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/reminder"
)

// Service holds the event and rule rules.
type Service struct {
	pool     *pgxpool.Pool
	notifier *notification.Service
}

func NewService(pool *pgxpool.Pool, notifier *notification.Service) *Service {
	return &Service{pool: pool, notifier: notifier}
}

/* Holiday answers for one request: the same date is asked many times while expanding rules. */
type holidayCache struct {
	inner recurrence.Holidays
	seen  map[time.Time]bool
}

func (h *holidayCache) IsHoliday(ctx context.Context, d time.Time) (bool, error) {
	if v, ok := h.seen[d]; ok {
		return v, nil
	}
	v, err := h.inner.IsHoliday(ctx, d)
	if err == nil {
		h.seen[d] = v
	}
	return v, err
}

func (s *Service) cachedHolidays() *holidayCache {
	return &holidayCache{inner: holiday.Days{DB: s.pool}, seen: map[time.Time]bool{}}
}

// InRange lists the events overlapping [from, to]: stored rows (single events, legacy series,
// edited occurrences) plus the virtual occurrences of rules, ordered by start. With a calendar
// ID it reads that calendar (membership required), without one every calendar of the user.
func (s *Service) InRange(ctx context.Context, calendarID *string, userID string, from, to time.Time) ([]Response, error) {
	if err := queryrange.Check(&from, &to); err != nil {
		return nil, err
	}
	var ids []string
	if calendarID != nil {
		if _, err := calendar.RequireMembership(ctx, s.pool, *calendarID, userID); err != nil {
			return nil, err
		}
		ids = []string{*calendarID}
	} else {
		var err error
		if ids, err = calendar.CalendarIDsOf(ctx, s.pool, userID); err != nil {
			return nil, err
		}
	}
	if len(ids) == 0 {
		return []Response{}, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT `+eventColumns+` FROM pl_events
		WHERE calendar_id = ANY($1) AND start_dt <= $3 AND end_dt >= $2 ORDER BY start_dt ASC`, ids, from, to)
	if err != nil {
		return nil, err
	}
	events, err := pgx.CollectRows(rows, scanEvent)
	if err != nil {
		return nil, err
	}
	nicknames, err := calendar.Nicknames(ctx, s.pool, ids)
	if err != nil {
		return nil, err
	}
	eventIDs := make([]string, len(events))
	for i, e := range events {
		eventIDs[i] = e.ID
	}
	assignees, err := userIDsBy(ctx, s.pool, `SELECT event_id, user_id FROM pl_event_assignees WHERE event_id = ANY($1) ORDER BY create_dt, id`, eventIDs)
	if err != nil {
		return nil, err
	}
	out := make([]Response, 0, len(events))
	for _, e := range events {
		out = append(out, eventResponse(e, assigneeResponses(e.CalendarID, assignees[e.ID], nicknames)))
	}
	virtual, err := s.expand(ctx, ids, from, to, events, nicknames)
	if err != nil {
		return nil, err
	}
	out = append(out, virtual...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartDt.Time().Before(out[j].StartDt.Time()) })
	return out, nil
}

// Expand the rules that may touch the range and keep the occurrences that are neither
// excluded nor already stored. Rules, exclusions and rule assignees are read in bulk.
func (s *Service) expand(ctx context.Context, calendarIDs []string, from, to time.Time, stored []Event, nicknames map[string]string) ([]Response, error) {
	fromDate, toDate := jtime.DateOf(from), jtime.DateOf(to)
	rows, err := s.pool.Query(ctx, `SELECT `+ruleColumns+` FROM pl_recurrence_rules
		WHERE calendar_id = ANY($1) AND anchor_start_dt <= $2 AND (until_date IS NULL OR until_date >= $3)`, calendarIDs, to, fromDate)
	if err != nil {
		return nil, err
	}
	rules, err := pgx.CollectRows(rows, scanRule)
	if err != nil || len(rules) == 0 {
		return []Response{}, err
	}
	ruleIDs := make([]string, len(rules))
	for i, r := range rules {
		ruleIDs[i] = r.ID
	}
	overridden := map[string]bool{}
	for _, e := range stored {
		if e.RecurrenceRuleID != nil && e.OriginalLocdate != nil {
			overridden[VirtualID(*e.RecurrenceRuleID, *e.OriginalLocdate)] = true
		}
	}
	excluded := map[string]bool{}
	exRows, err := s.pool.Query(ctx, `SELECT rule_id, excluded_date FROM pl_recurrence_exclusions
		WHERE rule_id = ANY($1) AND excluded_date BETWEEN $2 AND $3`, ruleIDs, fromDate, toDate)
	if err != nil {
		return nil, err
	}
	var exRule string
	var exDate time.Time
	if _, err := pgx.ForEachRow(exRows, []any{&exRule, &exDate}, func() error {
		excluded[VirtualID(exRule, exDate)] = true
		return nil
	}); err != nil {
		return nil, err
	}
	ruleAssignees, err := userIDsBy(ctx, s.pool, `SELECT rule_id, user_id FROM pl_recurrence_rule_assignees WHERE rule_id = ANY($1) ORDER BY create_dt, id`, ruleIDs)
	if err != nil {
		return nil, err
	}
	holidays := s.cachedHolidays()
	out := []Response{}
	for _, rule := range rules {
		assignees := assigneeResponses(rule.CalendarID, ruleAssignees[rule.ID], nicknames)
		pattern := rule.pattern()
		at := jtime.ClockOfTime(rule.AnchorStartDt)
		for _, date := range recurrence.Dates(pattern, fromDate, toDate) {
			id := VirtualID(rule.ID, date)
			if excluded[id] || overridden[id] {
				continue
			}
			shifted, err := recurrence.Shift(ctx, date, pattern, holidays)
			if err != nil {
				return nil, err
			}
			start := jtime.At(shifted, at)
			end := start.Add(time.Duration(rule.DurationMinutes) * time.Minute)
			if end.Before(from) || start.After(to) {
				continue
			}
			out = append(out, virtualResponse(rule, id, start, end, assignees))
		}
	}
	return out, nil
}

/* Groups "key, user_id" rows: event ID or rule ID to user IDs. */
func userIDsBy(ctx context.Context, db platform.DB, sql string, keys []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := db.Query(ctx, sql, keys)
	if err != nil {
		return nil, err
	}
	var key, user string
	_, err = pgx.ForEachRow(rows, []any{&key, &user}, func() error {
		out[key] = append(out[key], user)
		return nil
	})
	return out, err
}

func assigneeResponses(calendarID string, userIDs []string, nicknames map[string]string) []AssigneeResponse {
	out := []AssigneeResponse{}
	for _, u := range userIDs {
		name := nicknames[calendarID+"|"+u]
		if strings.TrimSpace(name) == "" {
			name = u
		}
		out = append(out, AssigneeResponse{UserID: u, Nickname: name})
	}
	return out
}

func (s *Service) response(ctx context.Context, db platform.DB, e Event) (Response, error) {
	nicknames, err := calendar.Nicknames(ctx, db, []string{e.CalendarID})
	if err != nil {
		return Response{}, err
	}
	users, err := eventAssignees(ctx, db, e.ID)
	if err != nil {
		return Response{}, err
	}
	return eventResponse(e, assigneeResponses(e.CalendarID, users, nicknames)), nil
}

func eventAssignees(ctx context.Context, db platform.DB, eventID string) ([]string, error) {
	return platform.Strings(db.Query(ctx, `SELECT user_id FROM pl_event_assignees WHERE event_id = $1 ORDER BY create_dt, id`, eventID))
}

// Rules lists the rules of every calendar the user belongs to, newest anchor first: the only
// place to see and manage a recurring event as a whole.
func (s *Service) Rules(ctx context.Context, userID string, calendarNames map[string]string) ([]RuleResponse, error) {
	ids, err := calendar.CalendarIDsOf(ctx, s.pool, userID)
	if err != nil || len(ids) == 0 {
		return []RuleResponse{}, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+ruleColumns+` FROM pl_recurrence_rules WHERE calendar_id = ANY($1) ORDER BY anchor_start_dt DESC`, ids)
	if err != nil {
		return nil, err
	}
	rules, err := pgx.CollectRows(rows, scanRule)
	if err != nil {
		return nil, err
	}
	out := []RuleResponse{}
	for _, x := range rules {
		var name *string
		if n, ok := calendarNames[x.CalendarID]; ok {
			name = &n
		}
		out = append(out, ruleResponse(x, name))
	}
	return out, nil
}

/* Drops blank IDs and duplicates, keeping the order. nil stays nil ("leave as is"). */
func normalizeAssignees(in []*string) []string {
	if in == nil {
		return nil
	}
	seen := map[string]bool{}
	out := []string{}
	for _, p := range in {
		if p == nil || strings.TrimSpace(*p) == "" || seen[*p] {
			continue
		}
		seen[*p] = true
		out = append(out, *p)
	}
	return out
}

func validateAssignees(ctx context.Context, db platform.DB, calendarID string, users []string) error {
	for _, u := range users {
		ok, err := calendar.IsMember(ctx, db, calendarID, u)
		if err != nil {
			return err
		}
		if !ok {
			return planerr.New(planerr.AssigneeNotMember)
		}
	}
	return nil
}

func validateRange(start, end *time.Time) error {
	if start == nil || end == nil || end.Before(*start) {
		return planerr.New(planerr.EventEndBeforeStart)
	}
	return nil
}

func insertAssignees(ctx context.Context, db platform.DB, table, keyColumn, key string, users []string, actor string) error {
	now := platform.Now()
	for _, u := range users {
		if _, err := db.Exec(ctx, `INSERT INTO `+table+` (id, `+keyColumn+`, user_id, creator, create_dt, modifier, modify_dt)
			VALUES ($1, $2, $3, $4, $5, $4, $5)`, platform.NewID(), key, u, actor, now); err != nil {
			return err
		}
	}
	return nil
}

/* The other members of the calendar hear about a new event or rule; the author does not. */
func (s *Service) notifyOthers(ctx context.Context, db platform.DB, calendarID, actor, itemID, title string, pending *notification.Pending) error {
	members, err := calendar.MemberIDs(ctx, db, calendarID)
	if err != nil {
		return err
	}
	for _, u := range members {
		if u == actor {
			continue
		}
		if err := s.notifier.Insert(ctx, db, reminder.Note{Actor: actor, UserID: u, Title: "새 일정 등록", Body: title + " 일정이 등록되었습니다.", EventID: itemID}, pending); err != nil {
			return err
		}
	}
	return nil
}

func allDay(v *string) string {
	if v != nil {
		return *v
	}
	return "N"
}

// Create stores a single event.
func (s *Service) Create(ctx context.Context, in CreateRequest, userID string) (Response, error) {
	var out Response
	var pending notification.Pending
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		var err error
		out, err = s.CreateIn(ctx, tx, in, userID, &pending)
		return err
	})
	if err != nil {
		return Response{}, err
	}
	s.Flush(pending)
	return out, nil
}

// Flush sends the pushes of notifications CreateIn stored, once its transaction is committed.
func (s *Service) Flush(pending notification.Pending) { s.notifier.Flush(pending) }

// CreateIn is Create inside the caller's transaction, for a change that must commit together with
// the new event. The caller calls Flush with pending after the commit.
func (s *Service) CreateIn(ctx context.Context, tx platform.DB, in CreateRequest, userID string, pending *notification.Pending) (Response, error) {
	if err := calendar.HoldAsMember(ctx, tx, platform.Deref(in.CalendarID), userID); err != nil {
		return Response{}, err
	}
	start, end := in.StartDt.Value(), in.EndDt.Value()
	if err := validateRange(start, end); err != nil {
		return Response{}, err
	}
	users := normalizeAssignees(in.AssigneeUserIDs)
	if err := validateAssignees(ctx, tx, *in.CalendarID, users); err != nil {
		return Response{}, err
	}
	now := platform.Now()
	e := Event{ID: platform.NewID(), CalendarID: *in.CalendarID, Memo: in.Memo, StartDt: *start, EndDt: *end,
		AllDayYn: allDay(in.AllDayYn), Color: in.Color, Creator: &userID, CreateDt: &now}
	if _, err := tx.Exec(ctx, `INSERT INTO pl_events (id, calendar_id, title, memo, start_dt, end_dt, all_day_yn, color,
		creator, create_dt, modifier, modify_dt) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $9, $10)`,
		e.ID, e.CalendarID, in.Title, e.Memo, e.StartDt, e.EndDt, e.AllDayYn, e.Color, userID, now); err != nil {
		return Response{}, err
	}
	e.Title = platform.Deref(in.Title)
	if err := insertAssignees(ctx, tx, "pl_event_assignees", "event_id", e.ID, users, userID); err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[EventService] 일정 생성 완료", "id", e.ID, "calendarId", e.CalendarID, "user", userID)
	if err := s.notifyOthers(ctx, tx, e.CalendarID, userID, e.ID, e.Title, pending); err != nil {
		return Response{}, err
	}
	return s.response(ctx, tx, e)
}

// CreateRule stores a weekly, monthly or yearly rule (and its assignee template). No
// occurrence is stored: queries expand the rule.
func (s *Service) CreateRule(ctx context.Context, in RuleRequest, userID string) (RuleResponse, error) {
	var out RuleResponse
	var pending notification.Pending
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		if err := calendar.HoldAsMember(ctx, tx, platform.Deref(in.CalendarID), userID); err != nil {
			return err
		}
		start, end := in.StartDt.Value(), in.EndDt.Value()
		if err := validateRange(start, end); err != nil {
			return err
		}
		users := normalizeAssignees(in.AssigneeUserIDs)
		if err := validateAssignees(ctx, tx, *in.CalendarID, users); err != nil {
			return err
		}
		typ, err := recurrence.ParseType(in.RecurrenceType)
		if err != nil {
			return err
		}
		anchor := jtime.DateOf(*start)
		until := in.RecurrenceUntil.Value()
		if until != nil && until.Before(anchor) {
			return planerr.New(planerr.RecurrenceEndBeforeStart)
		}
		avoidWeekend := in.AvoidWeekendYn != nil && *in.AvoidWeekendYn == "Y"
		avoidHoliday := in.AvoidHolidayYn != nil && *in.AvoidHolidayYn == "Y"
		x := Rule{ID: platform.NewID(), CalendarID: *in.CalendarID, Title: platform.Deref(in.Title), Memo: in.Memo, AnchorStartDt: *start,
			DurationMinutes: int(end.Sub(*start) / time.Minute), AllDayYn: allDay(in.AllDayYn), Color: in.Color, RecurrenceType: typ,
			WeekOfMonth: in.WeekOfMonth, DayOfWeek: in.DayOfWeek, AnchorDate: anchor, UntilDate: until}
		if avoidWeekend || avoidHoliday {
			direction, err := recurrence.ParseAdjustDirection(in.AdjustDirection)
			if err != nil {
				return err
			}
			x.AdjustDirection = &direction
		}
		if avoidWeekend {
			x.AvoidWeekendYn = platform.Ptr("Y")
		}
		if avoidHoliday {
			x.AvoidHolidayYn = platform.Ptr("Y")
		}
		switch typ {
		case recurrence.Weekly:
			if err := recurrence.ValidateWeekdays(in.Weekdays); err != nil {
				return err
			}
			days := []int{recurrence.WeekdayIndex(anchor.Weekday())}
			if len(in.Weekdays) > 0 {
				days = days[:0]
				for _, w := range in.Weekdays {
					days = append(days, *w)
				}
			}
			x.Weekdays = platform.Ptr(recurrence.WeekdaysCSV(days))
		case recurrence.Monthly:
			mode, err := recurrence.ParseMonthlyMode(in.MonthlyMode)
			if err != nil {
				return err
			}
			if mode == recurrence.NthWeekday {
				if err := recurrence.ValidateNthWeekday(in.WeekOfMonth, in.DayOfWeek); err != nil {
					return err
				}
			}
			x.MonthlyMode = &mode
		}
		now := platform.Now()
		x.Creator, x.CreateDt = &userID, &now
		if _, err := tx.Exec(ctx, `INSERT INTO pl_recurrence_rules (id, calendar_id, title, memo, anchor_start_dt, duration_minutes,
			all_day_yn, color, recurrence_type, weekdays, monthly_mode, week_of_month, day_of_week, anchor_date, until_date,
			avoid_weekend_yn, avoid_holiday_yn, adjust_direction, creator, create_dt, modifier, modify_dt)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $19, $20)`,
			x.ID, x.CalendarID, in.Title, x.Memo, x.AnchorStartDt, x.DurationMinutes, x.AllDayYn, x.Color, x.RecurrenceType,
			x.Weekdays, x.MonthlyMode, x.WeekOfMonth, x.DayOfWeek, x.AnchorDate, x.UntilDate, x.AvoidWeekendYn, x.AvoidHolidayYn,
			x.AdjustDirection, userID, now); err != nil {
			return err
		}
		if err := insertAssignees(ctx, tx, "pl_recurrence_rule_assignees", "rule_id", x.ID, users, userID); err != nil {
			return err
		}
		slog.InfoContext(ctx, "[EventService] 반복 규칙 생성 완료", "ruleId", x.ID, "type", typ, "calendarId", x.CalendarID, "user", userID)
		if err := s.notifyOthers(ctx, tx, x.CalendarID, userID, x.ID, x.Title, &pending); err != nil {
			return err
		}
		out = ruleResponse(x, nil)
		return nil
	})
	if err != nil {
		return RuleResponse{}, err
	}
	s.notifier.Flush(pending)
	return out, nil
}

// DeleteRule deletes the whole series: stored occurrences with their comments and assignees,
// the exclusions, the assignee template and the rule.
func (s *Service) DeleteRule(ctx context.Context, ruleID, userID string) error {
	return platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		if _, err := heldRule(ctx, tx, ruleID, userID, calendar.HoldAloneAsMember); err != nil {
			return err
		}
		n, err := deleteEventsWhere(ctx, tx, `recurrence_rule_id = $1`, ruleID)
		if err != nil {
			return err
		}
		for _, q := range []string{
			`DELETE FROM pl_recurrence_exclusions WHERE rule_id = $1`,
			`DELETE FROM pl_recurrence_rule_assignees WHERE rule_id = $1`,
			`DELETE FROM pl_recurrence_rules WHERE id = $1`,
		} {
			if _, err := tx.Exec(ctx, q, ruleID); err != nil {
				return err
			}
		}
		slog.InfoContext(ctx, "[EventService] 반복 규칙 전체 삭제 완료", "ruleId", ruleID, "overrides", n, "user", userID)
		return nil
	})
}

/* Deletes the events matching where, with their comments and assignees. */
func deleteEventsWhere(ctx context.Context, db platform.DB, where string, arg any) (int64, error) {
	sub := `SELECT id FROM pl_events WHERE ` + where
	for _, q := range []string{
		`DELETE FROM pl_event_comments WHERE event_id IN (` + sub + `)`,
		`DELETE FROM pl_event_assignees WHERE event_id IN (` + sub + `)`,
	} {
		if _, err := db.Exec(ctx, q, arg); err != nil {
			return 0, err
		}
	}
	return platform.Affected(ctx, db, `DELETE FROM pl_events WHERE `+where, arg)
}

// Get reads one stored event (notification deep links). Reminders are sent for stored rows
// only, so virtual IDs are not looked up here.
func (s *Service) Get(ctx context.Context, id, userID string) (Response, error) {
	e, err := findEvent(ctx, s.pool, id)
	if err != nil {
		return Response{}, err
	}
	if _, err := calendar.RequireMembership(ctx, s.pool, e.CalendarID, userID); err != nil {
		return Response{}, err
	}
	return s.response(ctx, s.pool, e)
}

// Resolve returns the stored event for id, storing a virtual occurrence first when needed
// (copy on write: editing or commenting). It checks that the user is a member of the event's
// calendar and holds the calendar, since the caller is about to add rows to it (PLAN001 when it
// has just been deleted); comments rely on both.
func (s *Service) Resolve(ctx context.Context, db platform.DB, id, userID string) (Event, error) {
	if !IsVirtual(id) {
		return heldEvent(ctx, db, id, userID, calendar.HoldAsMember)
	}
	ruleID, date, ok := ParseVirtualID(id)
	if !ok {
		return Event{}, planerr.New(planerr.EventNotFound)
	}
	x, err := heldRule(ctx, db, ruleID, userID, calendar.HoldAsMember)
	if err != nil {
		return Event{}, err
	}
	e, found, err := findOccurrence(ctx, db, ruleID, date)
	if err != nil || found {
		return e, err
	}
	return s.materialize(ctx, db, x, date, userID)
}

// FindStored is Resolve without the side effect: the stored event, or nil when a virtual
// occurrence has not been stored yet. Membership is checked the same way.
func (s *Service) FindStored(ctx context.Context, db platform.DB, id, userID string) (*Event, error) {
	if !IsVirtual(id) {
		e, err := findEvent(ctx, db, id)
		if err != nil {
			return nil, err
		}
		if _, err := calendar.RequireMembership(ctx, db, e.CalendarID, userID); err != nil {
			return nil, err
		}
		return &e, nil
	}
	ruleID, date, ok := ParseVirtualID(id)
	if !ok {
		return nil, planerr.New(planerr.EventNotFound)
	}
	x, err := findRule(ctx, db, ruleID)
	if err != nil {
		return nil, err
	}
	if _, err := calendar.RequireMembership(ctx, db, x.CalendarID, userID); err != nil {
		return nil, err
	}
	e, found, err := findOccurrence(ctx, db, ruleID, date)
	if err != nil || !found {
		return nil, err
	}
	return &e, nil
}

func (s *Service) materialize(ctx context.Context, db platform.DB, x Rule, date time.Time, userID string) (Event, error) {
	shifted, err := recurrence.Shift(ctx, date, x.pattern(), holiday.Days{DB: db})
	if err != nil {
		return Event{}, err
	}
	start := jtime.At(shifted, jtime.ClockOfTime(x.AnchorStartDt))
	now := platform.Now()
	ruleID, original := x.ID, date
	e := Event{ID: platform.NewID(), CalendarID: x.CalendarID, Title: x.Title, Memo: x.Memo, StartDt: start,
		EndDt: start.Add(time.Duration(x.DurationMinutes) * time.Minute), AllDayYn: x.AllDayYn, Color: x.Color,
		RecurrenceRuleID: &ruleID, OriginalLocdate: &original, Creator: &userID, CreateDt: &now}
	/* Another request may be storing this occurrence: this waits for it and then inserts nothing. */
	inserted, err := platform.Affected(ctx, db, `INSERT INTO pl_events (id, calendar_id, title, memo, start_dt, end_dt, all_day_yn, color,
		recurrence_rule_id, original_locdate, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $11, $12)
		ON CONFLICT (recurrence_rule_id, original_locdate) DO NOTHING`,
		e.ID, e.CalendarID, e.Title, e.Memo, e.StartDt, e.EndDt, e.AllDayYn, e.Color, ruleID, original, userID, now)
	if err != nil {
		return Event{}, err
	}
	if inserted == 0 {
		/* The one that inserted it also added its assignees. */
		stored, found, err := findOccurrence(ctx, db, ruleID, date)
		if err == nil && !found {
			err = planerr.New(planerr.EventNotFound)
		}
		return stored, err
	}
	/* Only those who are members now: the rule may still name someone who left. */
	users, err := platform.Strings(db.Query(ctx, `SELECT a.user_id FROM pl_recurrence_rule_assignees a
		JOIN pl_calendar_members m ON m.calendar_id = $2 AND m.user_id = a.user_id
		WHERE a.rule_id = $1 ORDER BY a.create_dt, a.id`, x.ID, x.CalendarID))
	if err != nil {
		return Event{}, err
	}
	if err := insertAssignees(ctx, db, "pl_event_assignees", "event_id", e.ID, users, userID); err != nil {
		return Event{}, err
	}
	slog.InfoContext(ctx, "[EventService] 반복 회차 실체화 완료", "ruleId", x.ID, "patternDate", jtime.FormatDate(date), "eventId", e.ID, "user", userID)
	return e, nil
}

// Update edits one event; a virtual occurrence is stored first.
func (s *Service) Update(ctx context.Context, id string, in UpdateRequest, userID string) (Response, error) {
	var out Response
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		e, err := s.Resolve(ctx, tx, id, userID)
		if err != nil {
			return err
		}
		/*
		 * Edits of one event take turns, so none writes back what it read before another or adds
		 * assignees beside another's. A lock on the row would deadlock with deleting the event,
		 * which removes the assignees first.
		 */
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, e.ID); err != nil {
			return err
		}
		if e, err = findEvent(ctx, tx, e.ID); err != nil {
			return err
		}
		if in.Title != nil {
			e.Title = *in.Title
		}
		if in.Memo != nil {
			e.Memo = in.Memo
		}
		if v := in.StartDt.Value(); v != nil {
			e.StartDt = *v
		}
		if v := in.EndDt.Value(); v != nil {
			e.EndDt = *v
		}
		if in.AllDayYn != nil {
			e.AllDayYn = *in.AllDayYn
		}
		if in.Color != nil {
			e.Color = in.Color
		}
		if err := validateRange(&e.StartDt, &e.EndDt); err != nil {
			return err
		}
		if in.AssigneeUserIDs != nil {
			users := normalizeAssignees(in.AssigneeUserIDs)
			if err := validateAssignees(ctx, tx, e.CalendarID, users); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM pl_event_assignees WHERE event_id = $1`, e.ID); err != nil {
				return err
			}
			if err := insertAssignees(ctx, tx, "pl_event_assignees", "event_id", e.ID, users, userID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE pl_events SET title = $2, memo = $3, start_dt = $4, end_dt = $5, all_day_yn = $6,
			color = $7, modifier = $8, modify_dt = $9 WHERE id = $1`,
			e.ID, e.Title, e.Memo, e.StartDt, e.EndDt, e.AllDayYn, e.Color, userID, platform.Now()); err != nil {
			return err
		}
		slog.InfoContext(ctx, "[EventService] 일정 수정 완료", "id", e.ID, "user", userID)
		out, err = s.response(ctx, tx, e)
		return err
	})
	return out, err
}

// Delete removes one event. A stored occurrence of a rule is deleted and excluded, so the
// virtual default does not come back. A virtual ID gets the exclusion, and also removes the row
// when the occurrence has been stored since the screen read it.
func (s *Service) Delete(ctx context.Context, id, userID string) error {
	return platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		if IsVirtual(id) {
			ruleID, date, ok := ParseVirtualID(id)
			if !ok {
				return planerr.New(planerr.EventNotFound)
			}
			x, err := heldRule(ctx, tx, ruleID, userID, calendar.HoldAloneAsMember)
			if err != nil {
				return err
			}
			stored, found, err := findOccurrence(ctx, tx, x.ID, date)
			if err != nil {
				return err
			}
			if found {
				if _, err := deleteEventsWhere(ctx, tx, `id = $1`, stored.ID); err != nil {
					return err
				}
			}
			slog.InfoContext(ctx, "[EventService] 반복 회차 제외 완료(가상)", "ruleId", x.ID, "patternDate", jtime.FormatDate(date), "user", userID)
			return addExclusion(ctx, tx, x.ID, date, userID)
		}
		e, err := heldEvent(ctx, tx, id, userID, calendar.HoldAloneAsMember)
		if err != nil {
			return err
		}
		if _, err := deleteEventsWhere(ctx, tx, `id = $1`, id); err != nil {
			return err
		}
		if e.RecurrenceRuleID != nil && e.OriginalLocdate != nil {
			if err := addExclusion(ctx, tx, *e.RecurrenceRuleID, *e.OriginalLocdate, userID); err != nil {
				return err
			}
		}
		slog.InfoContext(ctx, "[EventService] 일정 삭제 완료", "id", id, "user", userID)
		return nil
	})
}

func addExclusion(ctx context.Context, db platform.DB, ruleID string, date time.Time, actor string) error {
	now := platform.Now()
	_, err := db.Exec(ctx, `INSERT INTO pl_recurrence_exclusions (id, rule_id, excluded_date, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $4, $5) ON CONFLICT (rule_id, excluded_date) DO NOTHING`, platform.NewID(), ruleID, date, actor, now)
	return err
}

// DeleteSeries deletes a legacy series (events expanded at creation, sharing a group ID).
func (s *Service) DeleteSeries(ctx context.Context, groupID, userID string) error {
	return platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		var calendarID string
		err := tx.QueryRow(ctx, `SELECT calendar_id FROM pl_events WHERE recurrence_group_id = $1 ORDER BY start_dt, id LIMIT 1`, groupID).Scan(&calendarID)
		if errors.Is(err, pgx.ErrNoRows) {
			return planerr.New(planerr.RecurrenceSeriesNotFound)
		}
		if err != nil {
			return err
		}
		if err := calendar.HoldAloneAsMember(ctx, tx, calendarID, userID); err != nil {
			return err
		}
		n, err := deleteEventsWhere(ctx, tx, `recurrence_group_id = $1`, groupID)
		if err != nil {
			return err
		}
		if n == 0 {
			return planerr.New(planerr.RecurrenceSeriesNotFound)
		}
		slog.InfoContext(ctx, "[EventService] 반복 일정 시리즈 전체 삭제 완료", "groupId", groupID, "count", n, "user", userID)
		return nil
	})
}

// ReconcileHolidayChanges is for legacy series only: when days off changed, events near those
// days (within the shift limit) with avoid options are shifted again from their original date.
// Rule-based occurrences never fill the avoid columns, so they are skipped here; queries
// recompute them with the current holidays anyway.
func (s *Service) ReconcileHolidayChanges(ctx context.Context, changed []time.Time) (int, error) {
	if len(changed) == 0 {
		return 0, nil
	}
	lo, hi := changed[0], changed[0]
	for _, d := range changed {
		if d.Before(lo) {
			lo = d
		}
		if d.After(hi) {
			hi = d
		}
	}
	from, to := lo.AddDate(0, 0, -recurrence.MaxAdjustSteps), hi.AddDate(0, 0, recurrence.MaxAdjustSteps)
	rows, err := s.pool.Query(ctx, `SELECT `+eventColumns+` FROM pl_events WHERE original_locdate BETWEEN $1 AND $2`, from, to)
	if err != nil {
		return 0, err
	}
	candidates, err := pgx.CollectRows(rows, scanEvent)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, e := range candidates {
		avoidWeekend, avoidHoliday := deref(e.AvoidWeekendYn) == "Y", deref(e.AvoidHolidayYn) == "Y"
		if !avoidWeekend && !avoidHoliday {
			continue
		}
		direction := deref(e.AdjustDirection)
		if direction != recurrence.Before && direction != recurrence.After {
			continue
		}
		moved, err := recurrence.ShiftDate(ctx, *e.OriginalLocdate, avoidWeekend, avoidHoliday, direction, holiday.Days{DB: s.pool})
		if err != nil {
			return updated, err
		}
		current := jtime.DateOf(e.StartDt)
		if moved.Equal(current) {
			continue
		}
		duration := e.EndDt.Sub(e.StartDt)
		start := jtime.At(moved, jtime.ClockOfTime(e.StartDt))
		if _, err := s.pool.Exec(ctx, `UPDATE pl_events SET start_dt = $2, end_dt = $3, modifier = 'system', modify_dt = $4 WHERE id = $1`,
			e.ID, start, start.Add(duration), platform.Now()); err != nil {
			return updated, err
		}
		updated++
		slog.InfoContext(ctx, "[EventService] 공휴일 변경으로 일정 재조정", "id", e.ID, "from", jtime.FormatDate(current), "to", jtime.FormatDate(moved))
	}
	return updated, nil
}

// FindEvent reads one stored event (PLAN009 when there is none).
func FindEvent(ctx context.Context, db platform.DB, id string) (Event, error) {
	return findEvent(ctx, db, id)
}

/* holding is calendar.HoldAsMember or calendar.HoldAloneAsMember. */
type holding func(ctx context.Context, db platform.DB, calendarID, userID string) error

/* heldEvent holds the event's calendar first and returns the event as it is then (PLAN009 when there is none). */
func heldEvent(ctx context.Context, db platform.DB, id, userID string, hold holding) (Event, error) {
	e, err := findEvent(ctx, db, id)
	if err != nil {
		return Event{}, err
	}
	if err := hold(ctx, db, e.CalendarID, userID); err != nil {
		return Event{}, err
	}
	return findEvent(ctx, db, id)
}

/* heldRule is heldEvent for a rule (PLAN010 when there is none). */
func heldRule(ctx context.Context, db platform.DB, id, userID string, hold holding) (Rule, error) {
	x, err := findRule(ctx, db, id)
	if err != nil {
		return Rule{}, err
	}
	if err := hold(ctx, db, x.CalendarID, userID); err != nil {
		return Rule{}, err
	}
	return findRule(ctx, db, id)
}

func findEvent(ctx context.Context, db platform.DB, id string) (Event, error) {
	if id == "" {
		return Event{}, planerr.New(planerr.EventNotFound)
	}
	rows, err := db.Query(ctx, `SELECT `+eventColumns+` FROM pl_events WHERE id = $1`, id)
	if err != nil {
		return Event{}, err
	}
	e, err := pgx.CollectOneRow(rows, scanEvent)
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, planerr.New(planerr.EventNotFound)
	}
	return e, err
}

func findOccurrence(ctx context.Context, db platform.DB, ruleID string, date time.Time) (Event, bool, error) {
	rows, err := db.Query(ctx, `SELECT `+eventColumns+` FROM pl_events WHERE recurrence_rule_id = $1 AND original_locdate = $2`, ruleID, date)
	if err != nil {
		return Event{}, false, err
	}
	e, err := pgx.CollectOneRow(rows, scanEvent)
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, false, nil
	}
	return e, err == nil, err
}

func findRule(ctx context.Context, db platform.DB, id string) (Rule, error) {
	if id == "" {
		return Rule{}, planerr.New(planerr.RecurrenceRuleNotFound)
	}
	rows, err := db.Query(ctx, `SELECT `+ruleColumns+` FROM pl_recurrence_rules WHERE id = $1`, id)
	if err != nil {
		return Rule{}, err
	}
	x, err := pgx.CollectOneRow(rows, scanRule)
	if errors.Is(err, pgx.ErrNoRows) {
		return Rule{}, planerr.New(planerr.RecurrenceRuleNotFound)
	}
	return x, err
}
