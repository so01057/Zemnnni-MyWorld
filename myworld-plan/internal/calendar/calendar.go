// Package calendar is shared calendars: members, invite codes, calendar nicknames, and what
// happens to a withdrawn user's calendars.
//
// Java counterpart: com.zemnnni.plan.domain.calendar (CalendarService, CalendarController).
package calendar

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/authclient"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/invite"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

// Member roles.
const (
	RoleOwner  = "OWNER"
	RoleMember = "MEMBER"
)

// Palette gives members colors in join order, spread so neighbors differ.
var Palette = []string{"#3172E0", "#E0527A", "#2FAE66", "#F5A623", "#8B5CF6", "#00B8D9", "#E8590C", "#5E6AD2"}

const defaultColor = "#3172E0"

// Calendar is one pl_calendars row.
type Calendar struct {
	ID         string
	Name       string
	Color      string
	OwnerID    string
	InviteCode string
	UseYn      string
}

// Member is one pl_calendar_members row.
type Member struct {
	ID         string
	CalendarID string
	UserID     string
	Role       string
	Nickname   *string
	Color      *string
	CreateDt   *time.Time
}

// Response matches the Java CalendarResponse. Members is filled only by the detail query.
type Response struct {
	ID           string           `json:"id"`
	CalendarName string           `json:"calendarName"`
	Color        string           `json:"color"`
	OwnerID      string           `json:"ownerId"`
	InviteCode   string           `json:"inviteCode"`
	MyRole       string           `json:"myRole"`
	Members      []MemberResponse `json:"members"`
}

// MemberResponse matches the Java CalendarMemberResponse: nickname is the raw calendar
// nickname (for the settings form), displayName what screens show.
type MemberResponse struct {
	UserID      string  `json:"userId"`
	MemberRole  string  `json:"memberRole"`
	Nickname    *string `json:"nickname"`
	DisplayName string  `json:"displayName"`
	Color       *string `json:"color"`
}

func response(c Calendar, role string) Response {
	return Response{ID: c.ID, CalendarName: c.Name, Color: c.Color, OwnerID: c.OwnerID, InviteCode: c.InviteCode, MyRole: role}
}

// Files removes what a deleted calendar keeps outside the database (its day photos and gifticons
// in object storage). It runs after the delete is committed; a failure is logged and never undoes
// it.
type Files interface {
	RemoveCalendar(ctx context.Context, calendarID string)
}

// AllFiles is several Files as one: each package removes the files it stored.
type AllFiles []Files

// RemoveCalendar removes the calendar's files from every one of them.
func (a AllFiles) RemoveCalendar(ctx context.Context, calendarID string) {
	for _, f := range a {
		f.RemoveCalendar(ctx, calendarID)
	}
}

// Service holds the calendar rules.
type Service struct {
	pool  *pgxpool.Pool
	auth  *authclient.Client
	files Files
}

func NewService(pool *pgxpool.Pool, auth *authclient.Client, files Files) *Service {
	return &Service{pool: pool, auth: auth, files: files}
}

// CreateRequest and UpdateRequest carry the editable fields.
type CreateRequest struct {
	CalendarName *string `json:"calendarName"`
	Color        *string `json:"color"`
}

// Create makes a calendar with the user as its owner.
func (s *Service) Create(ctx context.Context, in CreateRequest, userID string) (Response, error) {
	c := Calendar{ID: platform.NewID(), OwnerID: userID, UseYn: "Y", Color: defaultColor}
	if in.Color != nil {
		c.Color = *in.Color
	}
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		code, err := invite.Unique(func(code string) (bool, error) { return inviteCodeTaken(ctx, tx, code) })
		if err != nil {
			return err
		}
		c.InviteCode = code
		now := platform.Now()
		if _, err := tx.Exec(ctx, `INSERT INTO pl_calendars (id, calendar_name, color, owner_id, invite_code, use_yn, creator, create_dt, modifier, modify_dt)
			VALUES ($1, $2, $3, $4, $5, 'Y', $4, $6, $4, $6)`, c.ID, in.CalendarName, c.Color, userID, c.InviteCode, now); err != nil {
			return err
		}
		return insertMember(ctx, tx, c.ID, userID, RoleOwner, Palette[0], userID)
	})
	if err != nil {
		return Response{}, err
	}
	c.Name = platform.Deref(in.CalendarName)
	slog.InfoContext(ctx, "[CalendarService] 캘린더 생성 완료", "id", c.ID, "owner", userID)
	return response(c, RoleOwner), nil
}

// Mine lists the active calendars the user belongs to, with their role in each.
func (s *Service) Mine(ctx context.Context, userID string) ([]Response, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.id, c.calendar_name, c.color, c.owner_id, c.invite_code, c.use_yn, m.member_role
		FROM pl_calendar_members m JOIN pl_calendars c ON c.id = m.calendar_id
		WHERE m.user_id = $1 AND c.use_yn = 'Y' ORDER BY m.create_dt, m.id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Response, error) {
		var c Calendar
		var role string
		err := r.Scan(&c.ID, &c.Name, &c.Color, &c.OwnerID, &c.InviteCode, &c.UseYn, &role)
		return response(c, role), err
	})
}

// Get is the detail with every member's display name. Members who joined before member colors
// existed get their palette color here, in join order.
func (s *Service) Get(ctx context.Context, calendarID, userID string) (Response, error) {
	var out Response
	var members []Member
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		c, err := activeCalendar(ctx, tx, calendarID)
		if err != nil {
			return err
		}
		me, err := RequireMembership(ctx, tx, calendarID, userID)
		if err != nil {
			return err
		}
		if members, err = membersOf(ctx, tx, calendarID); err != nil {
			return err
		}
		for i := range members {
			if members[i].Color == nil {
				if err := Hold(ctx, tx, calendarID); err != nil {
					return err
				}
				color := Palette[i%len(Palette)]
				members[i].Color = &color
				if _, err := tx.Exec(ctx, `UPDATE pl_calendar_members SET color = $2, modifier = $3, modify_dt = $4 WHERE id = $1`,
					members[i].ID, color, userID, platform.Now()); err != nil {
					return err
				}
			}
		}
		out = response(c, me.Role)
		return nil
	})
	if err != nil {
		return Response{}, err
	}
	out.Members = []MemberResponse{}
	for _, m := range members {
		out.Members = append(out.Members, s.memberResponse(ctx, m))
	}
	return out, nil
}

func (s *Service) memberResponse(ctx context.Context, m Member) MemberResponse {
	return MemberResponse{UserID: m.UserID, MemberRole: m.Role, Nickname: m.Nickname,
		DisplayName: s.auth.DisplayName(ctx, m.UserID, m.Nickname), Color: m.Color}
}

// Update changes the name and color (owner only). Blank values leave a field as it is.
func (s *Service) Update(ctx context.Context, calendarID string, in CreateRequest, userID string) (Response, error) {
	var c Calendar
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		var err error
		if c, err = activeCalendar(ctx, tx, calendarID); err != nil {
			return err
		}
		if err := requireOwner(ctx, tx, calendarID, userID); err != nil {
			return err
		}
		if !platform.Blank(in.CalendarName) {
			c.Name = *in.CalendarName
		}
		if !platform.Blank(in.Color) {
			c.Color = *in.Color
		}
		_, err = tx.Exec(ctx, `UPDATE pl_calendars SET calendar_name = $2, color = $3, modifier = $4, modify_dt = $5 WHERE id = $1`,
			c.ID, c.Name, c.Color, userID, platform.Now())
		return err
	})
	if err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[CalendarService] 캘린더 수정 완료", "id", calendarID)
	return response(c, RoleOwner), nil
}

// Delete removes the calendar and everything in it (owner only).
func (s *Service) Delete(ctx context.Context, calendarID, userID string) error {
	err := platform.InTxRetry(ctx, s.pool, func(tx platform.DB) error {
		if _, err := activeCalendar(ctx, tx, calendarID); err != nil {
			return err
		}
		if err := requireOwner(ctx, tx, calendarID, userID); err != nil {
			return err
		}
		found, err := Purge(ctx, tx, calendarID)
		if err == nil && !found {
			return planerr.New(planerr.CalendarNotFound)
		}
		return err
	})
	if err == nil {
		s.files.RemoveCalendar(ctx, calendarID)
		slog.InfoContext(ctx, "[CalendarService] 캘린더 삭제 완료", "id", calendarID, "operator", userID)
	}
	return err
}

// Join adds the user to the calendar the invite code belongs to.
func (s *Service) Join(ctx context.Context, code *string, userID string) (Response, error) {
	var c Calendar
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		if code == nil {
			return planerr.New(planerr.InviteCodeInvalid)
		}
		rows, err := tx.Query(ctx, `SELECT `+calendarColumns+` FROM pl_calendars WHERE invite_code = $1 AND use_yn = 'Y'`, *code)
		if err != nil {
			return err
		}
		c, err = pgx.CollectOneRow(rows, scanCalendar)
		if errors.Is(err, pgx.ErrNoRows) {
			return planerr.New(planerr.InviteCodeInvalid)
		}
		if err != nil {
			return err
		}
		if err := Hold(ctx, tx, c.ID); err != nil {
			return err
		}
		joined, err := platform.Exists(ctx, tx, `SELECT 1 FROM pl_calendar_members WHERE calendar_id = $1 AND user_id = $2`, c.ID, userID)
		if err != nil {
			return err
		}
		if joined {
			return planerr.New(planerr.CalendarAlreadyJoined)
		}
		count, err := platform.Count(ctx, tx, `SELECT count(*) FROM pl_calendar_members WHERE calendar_id = $1`, c.ID)
		if err != nil {
			return err
		}
		return insertMember(ctx, tx, c.ID, userID, RoleMember, Palette[int(count)%len(Palette)], userID)
	})
	if err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[CalendarService] 초대 코드로 캘린더 참여 완료", "calendarId", c.ID, "user", userID)
	return response(c, RoleMember), nil
}

// RemoveMember lets a member leave, or the owner remove a member. The owner cannot leave. The
// member is also taken off every assignment in the calendar, so reminders stop.
func (s *Service) RemoveMember(ctx context.Context, calendarID, targetID, requesterID string) error {
	var events, rules int64
	err := platform.InTxRetry(ctx, s.pool, func(tx platform.DB) error {
		if _, err := activeCalendar(ctx, tx, calendarID); err != nil {
			return err
		}
		if err := requireRemovable(ctx, tx, calendarID, targetID, requesterID); err != nil {
			return err
		}
		found, err := lockCalendar(ctx, tx, calendarID, forChange)
		if err != nil {
			return err
		}
		if !found {
			return planerr.New(planerr.CalendarNotFound)
		}
		/* Again: the member may have gone or become the owner before the calendar was locked. */
		if err := requireRemovable(ctx, tx, calendarID, targetID, requesterID); err != nil {
			return err
		}
		events, rules, err = leave(ctx, tx, calendarID, targetID)
		return err
	})
	if err == nil {
		slog.InfoContext(ctx, "[CalendarService] 캘린더 멤버 제거 완료", "calendarId", calendarID, "target", targetID,
			"requester", requesterID, "eventAssignees", events, "ruleAssignees", rules)
	}
	return err
}

/*
 * requireRemovable checks that the target is a member but not the owner, and that the requester is the
 * target or the owner. A requester from outside gets PLAN002 whoever the target is.
 */
func requireRemovable(ctx context.Context, db platform.DB, calendarID, targetID, requesterID string) error {
	if requesterID != targetID {
		if _, err := RequireMembership(ctx, db, calendarID, requesterID); err != nil {
			return err
		}
	}
	target, err := findMember(ctx, db, calendarID, targetID)
	if err != nil {
		return err
	}
	if target == nil {
		return planerr.New(planerr.CalendarMemberNotFound)
	}
	if requesterID != targetID {
		if err := requireOwner(ctx, db, calendarID, requesterID); err != nil {
			return err
		}
	}
	if target.Role == RoleOwner {
		return planerr.New(planerr.CalendarOwnerCannotLeave)
	}
	return nil
}

// NicknameRequest sets the user's own nickname in one calendar.
type NicknameRequest struct {
	Nickname *string `json:"nickname"`
}

// UpdateNickname sets the user's nickname in this calendar only (blank clears it, at most 50).
func (s *Service) UpdateNickname(ctx context.Context, calendarID string, nickname *string, userID string) (MemberResponse, error) {
	var me Member
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		if _, err := activeCalendar(ctx, tx, calendarID); err != nil {
			return err
		}
		var err error
		if me, err = RequireMembership(ctx, tx, calendarID, userID); err != nil {
			return err
		}
		var value *string
		if nickname != nil {
			trimmed := strings.TrimSpace(*nickname)
			if utf8.RuneCountInString(trimmed) > 50 {
				return planerr.New(planerr.MemberNicknameTooLong)
			}
			if trimmed != "" {
				value = &trimmed
			}
		}
		me.Nickname = value
		_, err = tx.Exec(ctx, `UPDATE pl_calendar_members SET nickname = $2, modifier = $3, modify_dt = $4 WHERE id = $1`,
			me.ID, value, userID, platform.Now())
		return err
	})
	if err != nil {
		return MemberResponse{}, err
	}
	slog.InfoContext(ctx, "[CalendarService] 멤버 별명 수정 완료", "calendarId", calendarID, "user", userID)
	return s.memberResponse(ctx, me), nil
}

// RegenerateInviteCode gives the calendar a new invite code (owner only).
func (s *Service) RegenerateInviteCode(ctx context.Context, calendarID, userID string) (Response, error) {
	var c Calendar
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		var err error
		if c, err = activeCalendar(ctx, tx, calendarID); err != nil {
			return err
		}
		if err := requireOwner(ctx, tx, calendarID, userID); err != nil {
			return err
		}
		if c.InviteCode, err = invite.Unique(func(code string) (bool, error) { return inviteCodeTaken(ctx, tx, code) }); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE pl_calendars SET invite_code = $2, modifier = $3, modify_dt = $4 WHERE id = $1`,
			c.ID, c.InviteCode, userID, platform.Now())
		return err
	})
	if err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[CalendarService] 초대 코드 재발급 완료", "calendarId", calendarID)
	return response(c, RoleOwner), nil
}

// Release counts what ReleaseCalendarsOf did. PurgedIDs are the deleted calendars, whose
// stored files the caller removes once the transaction commits.
type Release struct {
	Transferred, Purged, Left int
	PurgedIDs                 []string
}

// ReleaseCalendarsOf takes a withdrawn user out of every calendar; running it twice changes
// nothing more. An owned calendar goes to the member who joined first, or is deleted with
// everything in it when the user was alone. Events and comments the user wrote in shared
// calendars stay: they are shared records. Each calendar is locked before it is changed, in id
// order.
func ReleaseCalendarsOf(ctx context.Context, db platform.DB, userID string) (Release, error) {
	var out Release
	rows, err := db.Query(ctx, `SELECT `+memberColumns+` FROM pl_calendar_members WHERE user_id = $1 ORDER BY calendar_id`, userID)
	if err != nil {
		return out, err
	}
	mine, err := pgx.CollectRows(rows, scanMember)
	if err != nil {
		return out, err
	}
	for _, listed := range mine {
		m, err := lockMembership(ctx, db, listed)
		if err != nil {
			return out, err
		}
		if m == nil {
			continue
		}
		if m.Role == RoleOwner {
			var successor string
			err := db.QueryRow(ctx, `SELECT user_id FROM pl_calendar_members WHERE calendar_id = $1 AND user_id <> $2
				ORDER BY create_dt ASC NULLS LAST, id ASC LIMIT 1`, m.CalendarID, userID).Scan(&successor)
			if errors.Is(err, pgx.ErrNoRows) {
				found, err := Purge(ctx, db, m.CalendarID)
				if err != nil {
					return out, err
				}
				if !found {
					continue
				}
				out.Purged++
				out.PurgedIDs = append(out.PurgedIDs, m.CalendarID)
				continue
			}
			if err != nil {
				return out, err
			}
			now := platform.Now()
			if _, err := db.Exec(ctx, `UPDATE pl_calendar_members SET member_role = 'OWNER', modifier = 'system', modify_dt = $3
				WHERE calendar_id = $1 AND user_id = $2`, m.CalendarID, successor, now); err != nil {
				return out, err
			}
			if _, err := db.Exec(ctx, `UPDATE pl_calendars SET owner_id = $2, modifier = 'system', modify_dt = $3 WHERE id = $1`,
				m.CalendarID, successor, now); err != nil {
				return out, err
			}
			slog.InfoContext(ctx, "[CalendarService] 탈퇴 회원의 캘린더 주인 이전", "calendarId", m.CalendarID, "from", userID, "to", successor)
			out.Transferred++
		} else {
			out.Left++
		}
		if _, _, err := leave(ctx, db, m.CalendarID, userID); err != nil {
			return out, err
		}
	}
	return out, nil
}

/*
 * lockMembership locks the calendar of a membership read before, for the user to be taken out of it,
 * and reads the membership again: nil when it or the calendar has gone.
 */
func lockMembership(ctx context.Context, db platform.DB, m Member) (*Member, error) {
	found, err := lockCalendar(ctx, db, m.CalendarID, forChange)
	if err != nil || !found {
		return nil, err
	}
	return findMember(ctx, db, m.CalendarID, m.UserID)
}

/*
 * The member row, the member's assignments in that calendar, and the calendar of the member's open
 * event candidates (internal/extract), which they can no longer save into.
 */
func leave(ctx context.Context, db platform.DB, calendarID, userID string) (events, rules int64, err error) {
	if _, err = db.Exec(ctx, `DELETE FROM pl_calendar_members WHERE calendar_id = $1 AND user_id = $2`, calendarID, userID); err != nil {
		return 0, 0, err
	}
	if err = clearCandidates(ctx, db, `calendar_id = $1 AND status = 'OPEN'
		AND extraction_id IN (SELECT x.id FROM pl_event_extractions x WHERE x.user_id = $2)`, calendarID, userID); err != nil {
		return 0, 0, err
	}
	if events, err = platform.Affected(ctx, db, `DELETE FROM pl_event_assignees a WHERE a.user_id = $2
		AND a.event_id IN (SELECT e.id FROM pl_events e WHERE e.calendar_id = $1)`, calendarID, userID); err != nil {
		return 0, 0, err
	}
	rules, err = platform.Affected(ctx, db, `DELETE FROM pl_recurrence_rule_assignees a WHERE a.user_id = $2
		AND a.rule_id IN (SELECT r.id FROM pl_recurrence_rules r WHERE r.calendar_id = $1)`, calendarID, userID)
	return events, rules, err
}

// LockCandidates locks the event candidates (internal/extract) that where picks, by id, and returns
// their ids. Whatever changes or deletes several candidates in one statement calls it first, so all
// of them take the same rows in the same order.
func LockCandidates(ctx context.Context, db platform.DB, where string, args ...any) ([]string, error) {
	return platform.Strings(db.Query(ctx, `SELECT id FROM pl_event_extraction_items WHERE `+where+` ORDER BY id FOR UPDATE`, args...))
}

/* clearCandidates takes the calendar off the candidates that where picks: the locked ones and no others. */
func clearCandidates(ctx context.Context, db platform.DB, where string, args ...any) error {
	ids, err := LockCandidates(ctx, db, where, args...)
	if err != nil || len(ids) == 0 {
		return err
	}
	_, err = db.Exec(ctx, `UPDATE pl_event_extraction_items SET calendar_id = NULL WHERE id = ANY($1)`, ids)
	return err
}

// Purge deletes the calendar with its events, comments, assignees, rules, exclusions,
// day photo rows and their history, gifticons, and members, and clears the calendar of open event
// candidates that pointed at it. The stored files go through Files
// after the commit. It locks the calendar row before anything else, the order Hold keeps too, and returns
// false when another transaction has already deleted the calendar.
func Purge(ctx context.Context, db platform.DB, calendarID string) (bool, error) {
	found, err := lockCalendar(ctx, db, calendarID, forChange)
	if err != nil || !found {
		return false, err
	}
	if err := clearCandidates(ctx, db, `calendar_id = $1 AND status = 'OPEN'`, calendarID); err != nil {
		return false, err
	}
	for _, q := range []string{
		`DELETE FROM pl_event_comments WHERE event_id IN (SELECT id FROM pl_events WHERE calendar_id = $1)`,
		`DELETE FROM pl_event_assignees WHERE event_id IN (SELECT id FROM pl_events WHERE calendar_id = $1)`,
		`DELETE FROM pl_events WHERE calendar_id = $1`,
		`DELETE FROM pl_recurrence_exclusions WHERE rule_id IN (SELECT id FROM pl_recurrence_rules WHERE calendar_id = $1)`,
		`DELETE FROM pl_recurrence_rule_assignees WHERE rule_id IN (SELECT id FROM pl_recurrence_rules WHERE calendar_id = $1)`,
		`DELETE FROM pl_recurrence_rules WHERE calendar_id = $1`,
		`DELETE FROM pl_day_photo_logs WHERE calendar_id = $1`,
		`DELETE FROM pl_day_photos WHERE calendar_id = $1`,
		`DELETE FROM pl_gifticons WHERE calendar_id = $1`,
		`DELETE FROM pl_calendar_members WHERE calendar_id = $1`,
		`DELETE FROM pl_calendars WHERE id = $1`,
	} {
		if _, err := db.Exec(ctx, q, calendarID); err != nil {
			return false, err
		}
	}
	return true, nil
}

// Hold keeps the calendar from being deleted, and its members from being taken out, until the
// transaction ends; PLAN001 when it is already gone. Whatever adds rows that belong to the
// calendar, directly or through an event or a rule, calls it before it writes, or the rows could
// outlive the calendar: most tables have no foreign key to it. The membership check comes first,
// so an outsider is never told whether a calendar exists. Holders do not block each other.
func Hold(ctx context.Context, db platform.DB, calendarID string) error {
	return hold(ctx, db, calendarID, toAdd)
}

func hold(ctx context.Context, db platform.DB, calendarID, strength string) error {
	found, err := lockCalendar(ctx, db, calendarID, strength)
	if err == nil && !found {
		return planerr.New(planerr.CalendarNotFound)
	}
	return err
}

// HoldAsMember is Hold for a user of the calendar: PLAN002 when they are not a member, before the
// calendar is held or once it is. Members read after it stay members until the transaction ends.
func HoldAsMember(ctx context.Context, db platform.DB, calendarID, userID string) error {
	return holdAsMember(ctx, db, calendarID, userID, toAdd)
}

// HoldAloneAsMember is HoldAsMember for deleting events or rules: nobody else holds the calendar
// beside it. The caller locks nothing before it and reads what it deletes after it.
func HoldAloneAsMember(ctx context.Context, db platform.DB, calendarID, userID string) error {
	return holdAsMember(ctx, db, calendarID, userID, forChange)
}

func holdAsMember(ctx context.Context, db platform.DB, calendarID, userID, strength string) error {
	if _, err := RequireMembership(ctx, db, calendarID, userID); err != nil {
		return err
	}
	if err := hold(ctx, db, calendarID, strength); err != nil {
		return err
	}
	_, err := RequireMembership(ctx, db, calendarID, userID)
	return err
}

/*
 * How a calendar row is locked: toAdd by those who add rows to the calendar (they do not block each
 * other), forChange by those who delete it or its events and rules, or take a member out (they wait
 * for everybody).
 */
const (
	toAdd     = "FOR KEY SHARE"
	forChange = "FOR UPDATE"
)

func lockCalendar(ctx context.Context, db platform.DB, calendarID, strength string) (bool, error) {
	n, err := platform.Affected(ctx, db, `SELECT id FROM pl_calendars WHERE id = $1 `+strength, calendarID)
	return n > 0, err
}

// RequireMembership returns the user's membership, or PLAN002 when they are not a member.
// Events and comments check access through it.
func RequireMembership(ctx context.Context, db platform.DB, calendarID, userID string) (Member, error) {
	m, err := findMember(ctx, db, calendarID, userID)
	if err != nil {
		return Member{}, err
	}
	if m == nil {
		return Member{}, planerr.New(planerr.CalendarAccessDenied)
	}
	return *m, nil
}

// IsMember reports whether the user belongs to the calendar.
func IsMember(ctx context.Context, db platform.DB, calendarID, userID string) (bool, error) {
	return platform.Exists(ctx, db, `SELECT 1 FROM pl_calendar_members WHERE calendar_id = $1 AND user_id = $2`, calendarID, userID)
}

// CalendarIDsOf lists the calendars the user belongs to (active or not, as the Java query did).
func CalendarIDsOf(ctx context.Context, db platform.DB, userID string) ([]string, error) {
	return platform.Strings(db.Query(ctx, `SELECT calendar_id FROM pl_calendar_members WHERE user_id = $1 ORDER BY create_dt, id`, userID))
}

// MemberIDs lists the members of a calendar in join order.
func MemberIDs(ctx context.Context, db platform.DB, calendarID string) ([]string, error) {
	return platform.Strings(db.Query(ctx, `SELECT user_id FROM pl_calendar_members WHERE calendar_id = $1 ORDER BY create_dt, id`, calendarID))
}

// Nicknames maps "calendarId|userId" to the calendar nickname ("" when unset) for the
// calendars given.
func Nicknames(ctx context.Context, db platform.DB, calendarIDs []string) (map[string]string, error) {
	rows, err := db.Query(ctx, `SELECT calendar_id, user_id, COALESCE(nickname, '') FROM pl_calendar_members WHERE calendar_id = ANY($1)`, calendarIDs)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var cal, user, nick string
	_, err = pgx.ForEachRow(rows, []any{&cal, &user, &nick}, func() error {
		if _, ok := out[cal+"|"+user]; !ok {
			out[cal+"|"+user] = nick
		}
		return nil
	})
	return out, err
}

const calendarColumns = `id, calendar_name, color, owner_id, invite_code, use_yn`

func scanCalendar(r pgx.CollectableRow) (Calendar, error) {
	var c Calendar
	err := r.Scan(&c.ID, &c.Name, &c.Color, &c.OwnerID, &c.InviteCode, &c.UseYn)
	return c, err
}

const memberColumns = `id, calendar_id, user_id, member_role, nickname, color, create_dt`

func scanMember(r pgx.CollectableRow) (Member, error) {
	var m Member
	err := r.Scan(&m.ID, &m.CalendarID, &m.UserID, &m.Role, &m.Nickname, &m.Color, &m.CreateDt)
	return m, err
}

func activeCalendar(ctx context.Context, db platform.DB, id string) (Calendar, error) {
	if id == "" {
		return Calendar{}, planerr.New(planerr.CalendarNotFound)
	}
	rows, err := db.Query(ctx, `SELECT `+calendarColumns+` FROM pl_calendars WHERE id = $1 AND use_yn = 'Y'`, id)
	if err != nil {
		return Calendar{}, err
	}
	c, err := pgx.CollectOneRow(rows, scanCalendar)
	if errors.Is(err, pgx.ErrNoRows) {
		return Calendar{}, planerr.New(planerr.CalendarNotFound)
	}
	return c, err
}

func findMember(ctx context.Context, db platform.DB, calendarID, userID string) (*Member, error) {
	if calendarID == "" || userID == "" {
		return nil, nil
	}
	rows, err := db.Query(ctx, `SELECT `+memberColumns+` FROM pl_calendar_members WHERE calendar_id = $1 AND user_id = $2`, calendarID, userID)
	if err != nil {
		return nil, err
	}
	m, err := pgx.CollectOneRow(rows, scanMember)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func membersOf(ctx context.Context, db platform.DB, calendarID string) ([]Member, error) {
	rows, err := db.Query(ctx, `SELECT `+memberColumns+` FROM pl_calendar_members WHERE calendar_id = $1 ORDER BY create_dt, id`, calendarID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanMember)
}

func requireOwner(ctx context.Context, db platform.DB, calendarID, userID string) error {
	m, err := RequireMembership(ctx, db, calendarID, userID)
	if err != nil {
		return err
	}
	if m.Role != RoleOwner {
		return planerr.New(planerr.CalendarOwnerOnly)
	}
	return nil
}

func insertMember(ctx context.Context, db platform.DB, calendarID, userID, role, color, actor string) error {
	now := platform.Now()
	_, err := db.Exec(ctx, `INSERT INTO pl_calendar_members (id, calendar_id, user_id, member_role, color, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $6, $7)`, platform.NewID(), calendarID, userID, role, color, actor, now)
	return err
}

func inviteCodeTaken(ctx context.Context, db platform.DB, code string) (bool, error) {
	return platform.Exists(ctx, db, `SELECT 1 FROM pl_calendars WHERE invite_code = $1`, code)
}
