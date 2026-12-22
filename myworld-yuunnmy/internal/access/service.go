// Package access decides who may use yuunnmy. A signed-in user only asks (a request with a
// one-line note); an admin approves, which makes the user a member through the go-common
// membership guard, or rejects. An admin can later revoke a member. Joining by hand is closed to
// anyone not approved, so no one becomes a member, and spends the Claude daily limit, without an
// admin's yes.
package access

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/membership"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

// Request statuses.
const (
	Pending  = "PENDING"
	Approved = "APPROVED"
	Rejected = "REJECTED"
	Revoked  = "REVOKED"
	/* None is what "my request" says when there is no row. It is never stored. */
	None = "NONE"
)

// MaxNote is the longest note, in characters (the column is VARCHAR(100)).
const MaxNote = 100

// Errors of the access feature.
var (
	ErrNote            = &response.Error{Status: http.StatusBadRequest, Code: "ACCESS001", Detail: "자기소개는 1~100자 한 줄로 적어 주세요."}
	ErrAlreadyApproved = &response.Error{Status: http.StatusConflict, Code: "ACCESS002", Detail: "이미 승인된 신청입니다."}
	ErrNotApproved     = &response.Error{Status: http.StatusForbidden, Code: "ACCESS003", Detail: "관리자 승인 뒤에 정회원이 됩니다. 먼저 사용 신청을 해 주세요."}
	ErrRequestNotFound = &response.Error{Status: http.StatusNotFound, Code: "ACCESS004", Detail: "사용 신청을 찾을 수 없습니다."}
	ErrStatusChanged   = &response.Error{Status: http.StatusConflict, Code: "ACCESS005", Detail: "지금 상태에서는 할 수 없는 처리입니다."}
	ErrStatusFilter    = &response.Error{Status: http.StatusBadRequest, Code: "ACCESS006", Detail: "status는 PENDING, APPROVED, REJECTED, REVOKED 중 하나입니다."}
	ErrNotMember       = &response.Error{Status: http.StatusNotFound, Code: "ACCESS007", Detail: "정회원이 아닙니다."}
)

// Request is one row of yu_access_request.
type Request struct {
	RequestID  string     `json:"requestId"`
	UserID     string     `json:"userId"`
	Note       *string    `json:"note"`
	Status     string     `json:"status"`
	DecidedBy  *string    `json:"decidedBy"`
	DecidedAt  *time.Time `json:"decidedAt"`
	CreatedAt  *time.Time `json:"createdAt"`
	ModifiedAt *time.Time `json:"modifiedAt"`
}

// Member is one active member on the admin list.
type Member struct {
	UserID     string     `json:"userId"`
	Note       *string    `json:"note"`
	ApprovedAt *time.Time `json:"approvedAt"`
}

// Mine is what a user sees about themselves.
type Mine struct {
	Status  string   `json:"status"`
	Member  bool     `json:"member"`
	Request *Request `json:"request"`
}

// Store is the data layer. *Repository is the real one.
type Store interface {
	Apply(ctx context.Context, userID, note string, at time.Time) (*Request, error)
	FindByUser(ctx context.Context, userID string) (*Request, error)
	FindByID(ctx context.Context, requestID string) (*Request, error)
	List(ctx context.Context, status string) ([]Request, error)
	Decide(ctx context.Context, requestID string, from []string, status, by string, at time.Time) (*Request, error)
	Revoke(ctx context.Context, userID, by string, at time.Time) (*Request, error)
	Members(ctx context.Context) ([]Member, error)
}

// Members is the membership guard's member half. *membership.Guard is the real one.
type Members interface {
	Join(ctx context.Context, userID string) error
	Withdraw(ctx context.Context, userID string) error
	IsMember(ctx context.Context, userID string) (bool, error)
}

// Service holds the request rules.
type Service struct {
	store   Store
	members Members
	now     func() time.Time
}

func NewService(store Store, members Members) *Service {
	return &Service{store: store, members: members, now: func() time.Time { return time.Now().In(post.KST) }}
}

/*
cleanNote trims the note and checks it is 1..MaxNote characters on one line. Control characters
(new lines, tabs, escapes) are refused, so the note shows as one plain line in logs and on screen;
HTML is not stripped, it is escaped where it is shown (JSON escapes <, > and &).
*/
func cleanNote(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) {
		return "", ErrNote
	}
	n := utf8.RuneCountInString(s)
	if n < 1 || n > MaxNote {
		return "", ErrNote
	}
	for _, r := range s {
		if unicode.IsControl(r) || r == ' ' || r == ' ' {
			return "", ErrNote
		}
	}
	return s, nil
}

// Apply asks for access: a new or reopened request is PENDING, a PENDING one takes the new note,
// an approved one answers ACCESS002.
func (s *Service) Apply(ctx context.Context, userID, note string) (*Request, error) {
	note, err := cleanNote(note)
	if err != nil {
		return nil, err
	}
	x, err := s.store.Apply(ctx, userID, note, s.now())
	if err != nil {
		return nil, err
	}
	if x == nil {
		return nil, ErrAlreadyApproved
	}
	slog.InfoContext(ctx, "[access] 사용 신청", "userId", userID, "requestId", x.RequestID)
	return x, nil
}

// Mine answers the user's own status and whether they are a member now.
func (s *Service) Mine(ctx context.Context, userID string) (Mine, error) {
	x, err := s.store.FindByUser(ctx, userID)
	if err != nil {
		return Mine{}, err
	}
	member, err := s.members.IsMember(ctx, userID)
	if err != nil {
		return Mine{}, err
	}
	out := Mine{Status: None, Member: member, Request: x}
	if x != nil {
		out.Status = x.Status
	}
	return out, nil
}

// Approved reports whether the user's request is APPROVED.
func (s *Service) Approved(ctx context.Context, userID string) (bool, error) {
	x, err := s.store.FindByUser(ctx, userID)
	if err != nil || x == nil {
		return false, err
	}
	return x.Status == Approved, nil
}

// List is the admin list of one status, PENDING when status is empty.
func (s *Service) List(ctx context.Context, status string) ([]Request, error) {
	switch status {
	case "":
		status = Pending
	case Pending, Approved, Rejected, Revoked:
	default:
		return nil, ErrStatusFilter
	}
	return s.store.List(ctx, status)
}

/*
Approve makes the request APPROVED and joins the user right after, so the user need not call join.
An admin may approve their own request. Approving an already approved request only makes sure the
user is a member, so a join that failed after the status changed can be retried.
*/
func (s *Service) Approve(ctx context.Context, requestID, admin string) (*Request, error) {
	x, err := s.store.FindByID(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if x == nil {
		return nil, ErrRequestNotFound
	}
	if x.Status != Approved {
		x, err = s.store.Decide(ctx, requestID, []string{Pending, Rejected}, Approved, admin, s.now())
		if err != nil {
			return nil, err
		}
		if x == nil {
			return nil, ErrStatusChanged
		}
	}
	if err := s.members.Join(ctx, x.UserID); err != nil && !errors.Is(err, membership.ErrAlreadyMember) {
		return nil, err
	}
	if !s.Settle(ctx, x.UserID) {
		return nil, ErrStatusChanged
	}
	slog.InfoContext(ctx, "[access] 사용 신청 승인", "requestId", requestID, "userId", x.UserID, "admin", admin)
	return x, nil
}

// Reject turns a PENDING request down. The user can ask again.
func (s *Service) Reject(ctx context.Context, requestID, admin string) (*Request, error) {
	x, err := s.store.Decide(ctx, requestID, []string{Pending}, Rejected, admin, s.now())
	if err != nil {
		return nil, err
	}
	if x != nil {
		slog.InfoContext(ctx, "[access] 사용 신청 거절", "requestId", requestID, "userId", x.UserID, "admin", admin)
		return x, nil
	}
	found, err := s.store.FindByID(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, ErrRequestNotFound
	}
	return nil, ErrStatusChanged
}

// Members lists the active members.
func (s *Service) Members(ctx context.Context) ([]Member, error) {
	return s.store.Members(ctx)
}

/*
Revoke takes membership away: the request becomes REVOKED first, so a join racing it is refused,
then the member row is withdrawn. It works for a member who joined before requests existed too.
*/
func (s *Service) Revoke(ctx context.Context, userID, admin string) (*Request, error) {
	x, err := s.store.FindByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	member, err := s.members.IsMember(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !member && (x == nil || x.Status != Approved) {
		return nil, ErrNotMember
	}
	x, err = s.store.Revoke(ctx, userID, admin, s.now())
	if err != nil {
		return nil, err
	}
	if err := s.members.Withdraw(ctx, userID); err != nil && !errors.Is(err, membership.ErrMemberNotFound) {
		return nil, err
	}
	slog.InfoContext(ctx, "[access] 정회원 취소", "userId", userID, "admin", admin)
	return x, nil
}

/*
Settle runs after a join went through: if the request stopped being APPROVED meanwhile (a revoke
landed between the check and the join), the membership the join just made is withdrawn again.
It reports whether the request is still APPROVED; a failed read counts as not approved.
It runs detached from the request context: a client that hung up must not turn the cleanup into a "context canceled" ERROR or leave the membership behind.
*/
func (s *Service) Settle(ctx context.Context, userID string) bool {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	ok, err := s.Approved(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "[access] 가입 뒤 승인 상태를 읽지 못함", "userId", userID, "error", err.Error())
		return false
	}
	if ok {
		return true
	}
	if err := s.members.Withdraw(ctx, userID); err != nil && !errors.Is(err, membership.ErrMemberNotFound) {
		slog.ErrorContext(ctx, "[access] 승인 없는 가입을 되돌리지 못함", "userId", userID, "error", err.Error())
		return false
	}
	slog.WarnContext(ctx, "[access] 가입 도중 승인이 풀려 정회원을 되돌림", "userId", userID)
	return false
}
