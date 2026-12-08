package setting

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Keys the code reads. Their defaults and ranges live in migrations/00003_settings.sql.
const (
	KeyCommentEnabled   = "comment.enabled"
	KeyCommentPerMinute = "comment.rate.per_minute"
	KeyCommentPerDay    = "comment.rate.per_day"
	KeyCommentHoldLinks = "comment.hold.link_count"
	KeyIPHashKeepDays   = "comment.ip_hash.keep_days"
)

// Value types match the ck_bl_setting_value_type constraint.
const (
	TypeInt  = "INT"
	TypeYN   = "YN"
	TypeText = "TEXT"
)

const maxTextLen = 500

var kst = time.FixedZone("KST", 9*60*60)

// Item is one setting in the shared admin settings contract. The manage screens in every app
// draw it with ui-common's SettingsPanel, so field names stay the same across services.
type Item struct {
	Key         string `json:"key"`
	Value       string `json:"value"`
	ValueType   string `json:"valueType"`
	MinValue    *int   `json:"minValue,omitempty"`
	MaxValue    *int   `json:"maxValue,omitempty"`
	Unit        string `json:"unit,omitempty"`
	Description string `json:"description"`
	Modifier    string `json:"modifier,omitempty"`
	ModifyText  string `json:"modifyText,omitempty"`
}

// CommentRules are the comment settings in the form the comment service uses.
type CommentRules struct {
	Enabled       bool
	PerMinute     int
	PerDay        int
	HoldLinksOver int
	IPKeepDays    int
}

// DefaultCommentRules apply when a row is missing or unreadable, so a bad value never
// stops comments outright.
var DefaultCommentRules = CommentRules{Enabled: true, PerMinute: 3, PerDay: 30, HoldLinksOver: 3, IPKeepDays: 30}

// Service checks and serves settings. It reads the table every time: settings are read only
// when a comment is written, and this keeps every replica in step without a cache.
type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func item(x row) Item {
	it := Item{Key: x.Key, Value: x.Value, ValueType: x.ValueType, MinValue: x.MinValue, MaxValue: x.MaxValue, Description: x.Description}
	if x.Unit != nil {
		it.Unit = *x.Unit
	}
	if x.Modifier != nil {
		it.Modifier = *x.Modifier
	}
	if x.ModifyDt != nil {
		it.ModifyText = x.ModifyDt.In(kst).Format("2006.01.02 15:04") // pgx reads TIMESTAMP as UTC
	}
	return it
}

func (s *Service) List(ctx context.Context) ([]Item, error) {
	rows, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Item, 0, len(rows))
	for _, x := range rows {
		out = append(out, item(x))
	}
	return out, nil
}

// Update checks value against the setting's type and range, then stores it.
func (s *Service) Update(ctx context.Context, key, value, modifier string) (Item, error) {
	rows, err := s.repo.List(ctx)
	if err != nil {
		return Item{}, err
	}
	for _, x := range rows {
		if x.Key != key {
			continue
		}
		clean, msg := check(x, value)
		if msg != "" {
			return Item{}, &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: msg, Fields: map[string]string{"value": msg}}
		}
		if err := s.repo.Update(ctx, key, clean, modifier); err != nil {
			return Item{}, err
		}
		x.Value, x.Modifier = clean, &modifier
		now := time.Now().UTC()
		x.ModifyDt = &now
		return item(x), nil
	}
	return Item{}, response.ErrNotFound
}

// check returns the stored form of value, or a message saying what is wrong with it.
func check(x row, value string) (string, string) {
	value = strings.TrimSpace(value)
	switch x.ValueType {
	case TypeYN:
		if value != "Y" && value != "N" {
			return "", "Y 또는 N 으로 정해 주세요."
		}
	case TypeInt:
		n, err := strconv.Atoi(value)
		lo, hi := bound(x.MinValue, -1<<31), bound(x.MaxValue, 1<<31-1)
		if err != nil || n < lo || n > hi {
			return "", fmt.Sprintf("%d~%d 사이 숫자로 써 주세요.", lo, hi)
		}
		value = strconv.Itoa(n)
	default:
		if value == "" || utf8.RuneCountInString(value) > maxTextLen {
			return "", fmt.Sprintf("1~%d자로 써 주세요.", maxTextLen)
		}
	}
	return value, ""
}

func bound(v *int, fallback int) int {
	if v == nil {
		return fallback
	}
	return *v
}

// CommentRules reads the comment settings. A missing or unreadable value keeps its default.
func (s *Service) CommentRules(ctx context.Context) (CommentRules, error) {
	rows, err := s.repo.List(ctx)
	if err != nil {
		return DefaultCommentRules, err
	}
	return rulesFrom(rows), nil
}

func rulesFrom(rows []row) CommentRules {
	r := DefaultCommentRules
	ints := map[string]*int{
		KeyCommentPerMinute: &r.PerMinute, KeyCommentPerDay: &r.PerDay,
		KeyCommentHoldLinks: &r.HoldLinksOver, KeyIPHashKeepDays: &r.IPKeepDays,
	}
	for _, x := range rows {
		if x.Key == KeyCommentEnabled {
			r.Enabled = x.Value != "N"
			continue
		}
		if dst, ok := ints[x.Key]; ok {
			if n, err := strconv.Atoi(strings.TrimSpace(x.Value)); err == nil && n >= 0 {
				*dst = n
			}
		}
	}
	return r
}
