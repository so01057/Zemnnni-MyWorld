package comment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
	"golang.org/x/crypto/bcrypt"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/setting"
)

// Fixed limits from the design doc (§2.1). Rate limits and the link hold are settings an
// admin changes on the manage screen (setting.CommentRules).
const (
	maxNameLen     = 30
	maxBodyLen     = 2000
	minPasswordLen = 4
	maxPasswordLen = 72 // bcrypt ignores bytes past 72
)

// Errors the UI shows as they are.
var (
	ErrWrongPassword = &response.Error{Status: http.StatusForbidden, Code: "BLOG001", Detail: "비밀번호가 맞지 않습니다."}
	ErrTooMany       = &response.Error{Status: http.StatusTooManyRequests, Code: "BLOG002", Detail: "댓글을 너무 자주 쓰고 있습니다. 잠시 뒤에 다시 써 주세요."}
	ErrBadParent     = &response.Error{Status: http.StatusBadRequest, Code: "BLOG003", Detail: "답글을 달 수 없는 댓글입니다."}
	ErrNotYours      = &response.Error{Status: http.StatusForbidden, Code: "BLOG004", Detail: "내가 쓴 댓글만 고치거나 지울 수 있습니다."}
	ErrClosed        = &response.Error{Status: http.StatusForbidden, Code: "BLOG005", Detail: "지금은 댓글을 받지 않습니다."}
)

// Rules gives the comment settings an admin can change.
type Rules interface {
	CommentRules(ctx context.Context) (setting.CommentRules, error)
}

var kst = time.FixedZone("KST", 9*60*60)

var linkPattern = regexp.MustCompile(`(?i)https?://`)

// Service holds the comment rules. The handler only reads requests and writes responses.
type Service struct {
	repo     *Repository
	rules    Rules
	ipSecret string
	now      func() time.Time
}

func NewService(repo *Repository, rules Rules, ipSecret string) *Service {
	return &Service{repo: repo, rules: rules, ipSecret: ipSecret, now: time.Now}
}

// Comment is one comment as the viewer shows it. Replies sit under their parent.
type Comment struct {
	ID          string    `json:"id"`
	AuthorName  string    `json:"authorName"`
	Member      bool      `json:"member"`
	Mine        bool      `json:"mine"`
	Body        string    `json:"body"`
	CreatedText string    `json:"createdText"`
	Edited      bool      `json:"edited"`
	Deleted     bool      `json:"deleted"`
	Status      string    `json:"status,omitempty"`
	Replies     []Comment `json:"replies,omitempty"`
}

// List is the comment tree of a post. Everyone sees shown comments; admins see all.
// Open is false while an admin has turned comments off: the form hides, the list stays.
type List struct {
	Open     bool      `json:"open"`
	Count    int       `json:"count"`
	Comments []Comment `json:"comments"`
}

// NewInput is what a writer sends. Website is a honeypot: people never see it, bots fill it.
type NewInput struct {
	ParentID   string `json:"parentId"`
	AuthorName string `json:"authorName"`
	Password   string `json:"password"`
	Body       string `json:"body"`
	Website    string `json:"website"`
}

// Created tells the writer whether the comment is public yet.
type Created struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// statusFor holds a comment with more than holdOver links for an admin to check; the rest
// show at once.
func statusFor(body string, holdOver int) string {
	if len(linkPattern.FindAllStringIndex(body, -1)) > holdOver {
		return StatusHeld
	}
	return StatusShown
}

func createdText(t time.Time) string { return t.In(kst).Format("2006.01.02 15:04") }

func (s *Service) postID(ctx context.Context, slug string) (string, error) {
	id, ok, err := s.repo.PostID(ctx, slug)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", response.ErrNotFound
	}
	return id, nil
}

func (s *Service) List(ctx context.Context, slug string, u authheader.User) (List, error) {
	postID, err := s.postID(ctx, slug)
	if err != nil {
		return List{}, err
	}
	rows, err := s.repo.ListByPost(ctx, postID)
	if err != nil {
		return List{}, err
	}
	rules, err := s.rules.CommentRules(ctx)
	if err != nil {
		return List{}, err
	}
	out := tree(rows, u)
	out.Open = rules.Enabled
	return out, nil
}

// tree turns rows (oldest first) into the viewer's list: top-level comments with their
// replies, only what u may see, and deleted parents only while visible replies remain.
func tree(rows []row, u authheader.User) List {
	visible := func(x row) bool { return u.Admin() || x.StatusCode == StatusShown }
	view := func(x row) Comment {
		c := Comment{
			ID: x.CommentID, AuthorName: x.AuthorName, Member: x.AuthorUserID != nil,
			Mine: u.SignedIn() && x.AuthorUserID != nil && *x.AuthorUserID == u.ID,
			Body: x.Body, CreatedText: createdText(x.CreateDt), Edited: x.ModifyDt != nil && !x.Deleted, Deleted: x.Deleted,
		}
		if x.Deleted {
			c.AuthorName, c.Body, c.Mine = "", "", false
		}
		if u.Admin() {
			c.Status = x.StatusCode
		}
		return c
	}
	out := List{Comments: []Comment{}}
	index := map[string]int{}
	for _, x := range rows {
		if x.ParentID != nil || !visible(x) {
			continue
		}
		index[x.CommentID] = len(out.Comments)
		out.Comments = append(out.Comments, view(x))
	}
	for _, x := range rows {
		if x.ParentID == nil || !visible(x) {
			continue
		}
		if i, ok := index[*x.ParentID]; ok {
			out.Comments[i].Replies = append(out.Comments[i].Replies, view(x))
		}
	}
	// A deleted parent stays only as a placeholder for replies people can still see.
	kept := out.Comments[:0]
	for _, c := range out.Comments {
		if c.Deleted && len(c.Replies) == 0 {
			continue
		}
		if !c.Deleted {
			out.Count++
		}
		out.Count += len(c.Replies)
		kept = append(kept, c)
	}
	out.Comments = kept
	return out
}

// IPHash mixes the day and a server secret into the client IP, so the stored value cannot
// be turned back into an address and does not link one day to the next.
func (s *Service) IPHash(ip string) string {
	if ip == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s.ipSecret + "|" + s.now().In(kst).Format("2006-01-02") + "|" + ip))
	return hex.EncodeToString(sum[:])
}

func (s *Service) Create(ctx context.Context, slug string, in NewInput, u authheader.User, ip string) (Created, error) {
	if strings.TrimSpace(in.Website) != "" {
		return Created{}, response.ErrInvalidRequest
	}
	name, body, fields := strings.TrimSpace(in.AuthorName), strings.TrimSpace(in.Body), map[string]string{}
	if n := utf8.RuneCountInString(name); n == 0 || n > maxNameLen {
		fields["authorName"] = fmt.Sprintf("닉네임은 1~%d자로 써 주세요.", maxNameLen)
	}
	if n := utf8.RuneCountInString(body); n == 0 || n > maxBodyLen {
		fields["body"] = fmt.Sprintf("댓글은 1~%d자로 써 주세요.", maxBodyLen)
	}
	if !u.SignedIn() && (len(in.Password) < minPasswordLen || len(in.Password) > maxPasswordLen) {
		fields["password"] = fmt.Sprintf("비밀번호는 %d~%d자로 써 주세요.", minPasswordLen, maxPasswordLen)
	}
	if len(fields) > 0 {
		return Created{}, &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "입력 값을 확인해 주세요.", Fields: fields}
	}
	rules, err := s.rules.CommentRules(ctx)
	if err != nil {
		return Created{}, err
	}
	if !rules.Enabled && !u.Admin() {
		return Created{}, ErrClosed
	}

	postID, err := s.postID(ctx, slug)
	if err != nil {
		return Created{}, err
	}
	var parentID *string
	if in.ParentID != "" {
		p, ok, err := s.repo.Get(ctx, in.ParentID)
		if err != nil {
			return Created{}, err
		}
		if !ok || p.PostID != postID || p.Deleted || p.StatusCode != StatusShown {
			return Created{}, ErrBadParent
		}
		// Replies are one level deep: answering a reply joins the same thread and names the person.
		if p.ParentID != nil {
			parentID = p.ParentID
			body = "@" + p.AuthorName + " " + body
		} else {
			parentID = &p.CommentID
		}
	}

	ipHash := s.IPHash(ip)
	if ipHash != "" && !u.Admin() {
		for _, lim := range []struct {
			since time.Duration
			max   int
		}{{time.Minute, rules.PerMinute}, {24 * time.Hour, rules.PerDay}} {
			n, err := s.repo.CountWithin(ctx, ipHash, lim.since)
			if err != nil {
				return Created{}, err
			}
			if n >= lim.max {
				return Created{}, ErrTooMany
			}
		}
	}

	c := newComment{ID: ids.NewULID(), PostID: postID, ParentID: parentID, AuthorName: name, IPHash: ipHash, Body: body, Status: StatusShown, Creator: "anonymous"}
	if u.SignedIn() {
		c.AuthorUserID, c.Creator = &u.ID, u.ID
	} else {
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return Created{}, err
		}
		h := string(hash)
		c.PasswordHash = &h
	}
	c.Status = statusFor(body, rules.HoldLinksOver)
	if err := s.repo.Insert(ctx, c); err != nil {
		return Created{}, err
	}
	out := Created{ID: c.ID, Status: c.Status, Message: "댓글을 남겼습니다."}
	if c.Status == StatusHeld {
		out.Message = "링크가 많아 확인 뒤에 공개됩니다."
	}
	return out, nil
}

// owned loads a comment and checks that the caller may change it: the signed-in author,
// or anyone with the password of an anonymous comment.
func (s *Service) owned(ctx context.Context, id string, u authheader.User, password string) (row, error) {
	x, ok, err := s.repo.Get(ctx, id)
	if err != nil {
		return row{}, err
	}
	if !ok || x.Deleted {
		return row{}, response.ErrNotFound
	}
	if x.AuthorUserID != nil {
		if !u.SignedIn() || *x.AuthorUserID != u.ID {
			return row{}, ErrNotYours
		}
		return x, nil
	}
	if x.PasswordHash == nil || bcrypt.CompareHashAndPassword([]byte(*x.PasswordHash), []byte(password)) != nil {
		return row{}, ErrWrongPassword
	}
	return x, nil
}

func modifier(u authheader.User) string {
	if u.SignedIn() {
		return u.ID
	}
	return "anonymous"
}

func (s *Service) Update(ctx context.Context, id, body, password string, u authheader.User) error {
	body = strings.TrimSpace(body)
	if n := utf8.RuneCountInString(body); n == 0 || n > maxBodyLen {
		return &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "입력 값을 확인해 주세요.",
			Fields: map[string]string{"body": fmt.Sprintf("댓글은 1~%d자로 써 주세요.", maxBodyLen)}}
	}
	if _, err := s.owned(ctx, id, u, password); err != nil {
		return err
	}
	return s.repo.UpdateBody(ctx, id, body, modifier(u))
}

func (s *Service) Delete(ctx context.Context, id, password string, u authheader.User) error {
	if _, err := s.owned(ctx, id, u, password); err != nil {
		return err
	}
	return s.repo.Remove(ctx, id, modifier(u))
}

// Moderate is the admin action: SHOW, HOLD, HIDE or DELETE any comment.
func (s *Service) Moderate(ctx context.Context, id, action string, u authheader.User) error {
	if _, ok, err := s.repo.Get(ctx, id); err != nil {
		return err
	} else if !ok {
		return response.ErrNotFound
	}
	switch action {
	case "SHOW":
		return s.repo.SetStatus(ctx, id, StatusShown, u.ID)
	case "HOLD":
		return s.repo.SetStatus(ctx, id, StatusHeld, u.ID)
	case "HIDE":
		return s.repo.SetStatus(ctx, id, StatusHidden, u.ID)
	case "DELETE":
		return s.repo.Remove(ctx, id, u.ID)
	}
	return response.ErrInvalidRequest
}

// RemoveUser deletes a withdrawn user's comments.
func (s *Service) RemoveUser(ctx context.Context, userID string) (int, error) {
	return s.repo.RemoveByUser(ctx, userID)
}

// ForgetOldIPs clears IP hashes past the keep period an admin set.
func (s *Service) ForgetOldIPs(ctx context.Context) (int64, error) {
	rules, err := s.rules.CommentRules(ctx)
	if err != nil {
		return 0, err
	}
	return s.repo.ClearOldIPHashes(ctx, rules.IPKeepDays)
}
