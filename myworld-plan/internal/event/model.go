// Package event is calendar events and recurring rules. A rule is stored once and its
// occurrences are computed per query ("virtual" occurrences with the ID "{ruleId}~{date}").
// The first time someone edits, comments on or adds a to-do to an occurrence it is stored as a
// real row (copy on write); deleting one occurrence records an exclusion.
//
// Java counterpart: com.zemnnni.plan.domain.event (EventService, EventController).
package event

import (
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/recurrence"
)

// Event statuses on the kanban board, separate from the checklist.
const (
	StatusTodo       = "TODO"
	StatusInProgress = "IN_PROGRESS"
	StatusDone       = "DONE"
)

// VirtualDelimiter joins a rule ID and a pattern date. ULIDs never contain '~'.
const VirtualDelimiter = "~"

// Event is one pl_events row.
type Event struct {
	ID                string
	CalendarID        string
	Title             string
	Memo              *string
	StartDt           time.Time
	EndDt             time.Time
	AllDayYn          string
	Color             *string
	Creator           *string
	CreateDt          *time.Time
	RecurrenceGroupID *string
	RecurrenceRuleID  *string
	OriginalLocdate   *time.Time
	Status            string
	AvoidWeekendYn    *string
	AvoidHolidayYn    *string
	AdjustDirection   *string
}

const eventColumns = `id, calendar_id, title, memo, start_dt, end_dt, all_day_yn, color, creator, create_dt,
	recurrence_group_id, recurrence_rule_id, original_locdate, status, avoid_weekend_yn, avoid_holiday_yn, adjust_direction`

func scanEvent(r pgx.CollectableRow) (Event, error) {
	var e Event
	err := r.Scan(&e.ID, &e.CalendarID, &e.Title, &e.Memo, &e.StartDt, &e.EndDt, &e.AllDayYn, &e.Color, &e.Creator, &e.CreateDt,
		&e.RecurrenceGroupID, &e.RecurrenceRuleID, &e.OriginalLocdate, &e.Status, &e.AvoidWeekendYn, &e.AvoidHolidayYn, &e.AdjustDirection)
	return e, err
}

// Rule is one pl_recurrence_rules row.
type Rule struct {
	ID              string
	CalendarID      string
	Title           string
	Memo            *string
	AnchorStartDt   time.Time
	DurationMinutes int
	AllDayYn        string
	Color           *string
	RecurrenceType  string
	Weekdays        *string
	MonthlyMode     *string
	WeekOfMonth     *int
	DayOfWeek       *int
	AnchorDate      time.Time
	UntilDate       *time.Time
	AvoidWeekendYn  *string
	AvoidHolidayYn  *string
	AdjustDirection *string
	Creator         *string
	CreateDt        *time.Time
}

const ruleColumns = `id, calendar_id, title, memo, anchor_start_dt, duration_minutes, all_day_yn, color, recurrence_type,
	weekdays, monthly_mode, week_of_month, day_of_week, anchor_date, until_date, avoid_weekend_yn, avoid_holiday_yn,
	adjust_direction, creator, create_dt`

func scanRule(r pgx.CollectableRow) (Rule, error) {
	var x Rule
	err := r.Scan(&x.ID, &x.CalendarID, &x.Title, &x.Memo, &x.AnchorStartDt, &x.DurationMinutes, &x.AllDayYn, &x.Color, &x.RecurrenceType,
		&x.Weekdays, &x.MonthlyMode, &x.WeekOfMonth, &x.DayOfWeek, &x.AnchorDate, &x.UntilDate, &x.AvoidWeekendYn, &x.AvoidHolidayYn,
		&x.AdjustDirection, &x.Creator, &x.CreateDt)
	return x, err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// pattern is the part of the rule the date math needs.
func (x Rule) pattern() recurrence.Rule {
	return recurrence.Rule{Type: x.RecurrenceType, AnchorDate: x.AnchorDate, UntilDate: x.UntilDate, Weekdays: deref(x.Weekdays),
		MonthlyMode: deref(x.MonthlyMode), WeekOfMonth: x.WeekOfMonth, DayOfWeek: x.DayOfWeek,
		AvoidWeekendYn: deref(x.AvoidWeekendYn), AvoidHolidayYn: deref(x.AvoidHolidayYn), AdjustDirection: deref(x.AdjustDirection)}
}

// IsVirtual reports whether id names an occurrence that may not be stored yet.
func IsVirtual(id string) bool { return strings.Contains(id, VirtualDelimiter) }

// VirtualID builds "{ruleId}~{yyyy-MM-dd}".
func VirtualID(ruleID string, date time.Time) string {
	return ruleID + VirtualDelimiter + jtime.FormatDate(date)
}

// ParseVirtualID splits a virtual ID at the first '~'.
func ParseVirtualID(id string) (ruleID string, date time.Time, ok bool) {
	i := strings.Index(id, VirtualDelimiter)
	if i < 0 {
		return "", time.Time{}, false
	}
	d, err := jtime.ParseDate(id[i+1:])
	if err != nil {
		return id[:i], time.Time{}, false
	}
	return id[:i], d, true
}

// AssigneeResponse matches the Java EventAssigneeResponse: nickname is the calendar nickname,
// or the user ID when there is none.
type AssigneeResponse struct {
	UserID   string `json:"userId"`
	Nickname string `json:"nickname"`
}

// Response matches the Java EventResponse.
type Response struct {
	ID                string             `json:"id"`
	CalendarID        string             `json:"calendarId"`
	Title             string             `json:"title"`
	Memo              *string            `json:"memo"`
	StartDt           jtime.DateTime     `json:"startDt"`
	EndDt             jtime.DateTime     `json:"endDt"`
	AllDayYn          string             `json:"allDayYn"`
	Color             *string            `json:"color"`
	Creator           *string            `json:"creator"`
	CreateDt          *jtime.DateTime    `json:"createDt"`
	RecurrenceGroupID *string            `json:"recurrenceGroupId"`
	RecurrenceRuleID  *string            `json:"recurrenceRuleId"`
	Virtual           bool               `json:"virtual"`
	Status            string             `json:"status"`
	Assignees         []AssigneeResponse `json:"assignees"`
}

func eventResponse(e Event, assignees []AssigneeResponse) Response {
	if assignees == nil {
		assignees = []AssigneeResponse{}
	}
	return Response{ID: e.ID, CalendarID: e.CalendarID, Title: e.Title, Memo: e.Memo, StartDt: jtime.DateTime(e.StartDt),
		EndDt: jtime.DateTime(e.EndDt), AllDayYn: e.AllDayYn, Color: e.Color, Creator: e.Creator, CreateDt: jtime.DateTimePtr(e.CreateDt),
		RecurrenceGroupID: e.RecurrenceGroupID, RecurrenceRuleID: e.RecurrenceRuleID, Status: e.Status, Assignees: assignees}
}

/* An occurrence not stored yet: always TODO, since nobody has touched it. */
func virtualResponse(x Rule, id string, start, end time.Time, assignees []AssigneeResponse) Response {
	if assignees == nil {
		assignees = []AssigneeResponse{}
	}
	ruleID := x.ID
	return Response{ID: id, CalendarID: x.CalendarID, Title: x.Title, Memo: x.Memo, StartDt: jtime.DateTime(start), EndDt: jtime.DateTime(end),
		AllDayYn: x.AllDayYn, Color: x.Color, Creator: x.Creator, CreateDt: jtime.DateTimePtr(x.CreateDt), RecurrenceRuleID: &ruleID,
		Virtual: true, Status: StatusTodo, Assignees: assignees}
}

// RuleResponse matches the Java RecurrenceRuleResponse.
type RuleResponse struct {
	ID             string         `json:"id"`
	CalendarID     string         `json:"calendarId"`
	CalendarName   *string        `json:"calendarName"`
	Title          string         `json:"title"`
	AnchorStartDt  jtime.DateTime `json:"anchorStartDt"`
	RecurrenceType string         `json:"recurrenceType"`
	Weekdays       *string        `json:"weekdays"`
	MonthlyMode    *string        `json:"monthlyMode"`
	WeekOfMonth    *int           `json:"weekOfMonth"`
	DayOfWeek      *int           `json:"dayOfWeek"`
	AllDayYn       string         `json:"allDayYn"`
	UntilDate      *jtime.Date    `json:"untilDate"`
}

func ruleResponse(x Rule, calendarName *string) RuleResponse {
	return RuleResponse{ID: x.ID, CalendarID: x.CalendarID, CalendarName: calendarName, Title: x.Title, AnchorStartDt: jtime.DateTime(x.AnchorStartDt),
		RecurrenceType: x.RecurrenceType, Weekdays: x.Weekdays, MonthlyMode: x.MonthlyMode, WeekOfMonth: x.WeekOfMonth,
		DayOfWeek: x.DayOfWeek, AllDayYn: x.AllDayYn, UntilDate: jtime.DatePtr(x.UntilDate)}
}

// CreateRequest matches the Java EventCreateRequest.
type CreateRequest struct {
	CalendarID      *string         `json:"calendarId"`
	Title           *string         `json:"title"`
	Memo            *string         `json:"memo"`
	StartDt         *jtime.DateTime `json:"startDt"`
	EndDt           *jtime.DateTime `json:"endDt"`
	AllDayYn        *string         `json:"allDayYn"`
	Color           *string         `json:"color"`
	AssigneeUserIDs []*string       `json:"assigneeUserIds"`
}

// UpdateRequest matches the Java EventUpdateRequest: a nil field stays as it is; an empty
// assignee list clears the assignees, a missing one keeps them.
type UpdateRequest struct {
	Title           *string         `json:"title"`
	Memo            *string         `json:"memo"`
	StartDt         *jtime.DateTime `json:"startDt"`
	EndDt           *jtime.DateTime `json:"endDt"`
	AllDayYn        *string         `json:"allDayYn"`
	Color           *string         `json:"color"`
	AssigneeUserIDs []*string       `json:"assigneeUserIds"`
	Status          *string         `json:"status"`
}

// RuleRequest matches the Java RecurrenceRuleCreateRequest.
type RuleRequest struct {
	CalendarID      *string         `json:"calendarId"`
	Title           *string         `json:"title"`
	Memo            *string         `json:"memo"`
	StartDt         *jtime.DateTime `json:"startDt"`
	EndDt           *jtime.DateTime `json:"endDt"`
	AllDayYn        *string         `json:"allDayYn"`
	Color           *string         `json:"color"`
	AssigneeUserIDs []*string       `json:"assigneeUserIds"`
	RecurrenceType  *string         `json:"recurrenceType"`
	RecurrenceUntil *jtime.Date     `json:"recurrenceUntil"`
	Weekdays        []*int          `json:"weekdays"`
	MonthlyMode     *string         `json:"monthlyMode"`
	WeekOfMonth     *int            `json:"weekOfMonth"`
	DayOfWeek       *int            `json:"dayOfWeek"`
	AvoidWeekendYn  *string         `json:"avoidWeekendYn"`
	AvoidHolidayYn  *string         `json:"avoidHolidayYn"`
	AdjustDirection *string         `json:"adjustDirection"`
}
