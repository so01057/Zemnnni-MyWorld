package gifticon

import (
	"encoding/base64"
	"strconv"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// Page sizes of the list.
const (
	DefaultLimit = 60
	MaxLimit     = 120
)

// Values of ?used=. UsedAll lists the unused ones first, then the used ones.
const (
	UsedNo  = "N"
	UsedYes = "Y"
	UsedAll = "all"
)

// ListQuery is one page request. After is nil for the first page.
type ListQuery struct {
	Used  string
	After *Cursor
	Limit int
}

// Cursor is the last gifticon of a page: UsedYn says which part of the list it was in, and the
// part's own order (ExpireDate or UsedDt, then the ID) where the next page starts.
type Cursor struct {
	UsedYn     string
	ExpireDate *time.Time
	UsedDt     time.Time
	ID         string
}

const cursorTimeLayout = "2006-01-02T15:04:05.000000"

func cursorOf(g Gifticon) Cursor {
	c := Cursor{UsedYn: g.UsedYn, ID: g.ID}
	if g.UsedYn == UsedYes && g.UsedDt != nil {
		c.UsedDt = *g.UsedDt
	} else {
		c.ExpireDate = g.ExpireDate
	}
	return c
}

// String is the opaque value the client sends back.
func (c Cursor) String() string {
	at := ""
	if c.UsedYn == UsedYes {
		at = c.UsedDt.Format(cursorTimeLayout)
	} else if c.ExpireDate != nil {
		at = jtime.FormatDate(*c.ExpireDate)
	}
	return base64.RawURLEncoding.EncodeToString([]byte(c.UsedYn + "|" + at + "|" + c.ID))
}

// ParseCursor reads a value String made; anything else is COMMON400.
func ParseCursor(s string) (Cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Cursor{}, response.ErrInvalidRequest
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 3 || web.ID(parts[2]) == "" {
		return Cursor{}, response.ErrInvalidRequest
	}
	c := Cursor{UsedYn: parts[0], ID: parts[2]}
	switch {
	case c.UsedYn == UsedYes:
		c.UsedDt, err = time.ParseInLocation(cursorTimeLayout, parts[1], time.UTC)
	case c.UsedYn == UsedNo && parts[1] != "":
		var date time.Time
		date, err = jtime.ParseDate(parts[1])
		c.ExpireDate = &date
	case c.UsedYn != UsedNo:
		err = response.ErrInvalidRequest
	}
	if err != nil {
		return Cursor{}, response.ErrInvalidRequest
	}
	return c, nil
}

// ParseListQuery reads ?used=&cursor=&limit=. Absent means the unused ones, the first page and
// DefaultLimit; an unknown value, or a cursor of the part ?used= leaves out, is COMMON400.
func ParseListQuery(used, cursor, limit *string) (ListQuery, error) {
	q := ListQuery{Used: UsedNo, Limit: DefaultLimit}
	if used != nil {
		q.Used = *used
	}
	if q.Used != UsedNo && q.Used != UsedYes && q.Used != UsedAll {
		return ListQuery{}, response.ErrInvalidRequest
	}
	if limit != nil {
		n, err := strconv.Atoi(*limit)
		if err != nil || n < 1 || n > MaxLimit {
			return ListQuery{}, response.ErrInvalidRequest
		}
		q.Limit = n
	}
	if cursor != nil && *cursor != "" {
		c, err := ParseCursor(*cursor)
		if err != nil {
			return ListQuery{}, err
		}
		if q.Used != UsedAll && q.Used != c.UsedYn {
			return ListQuery{}, response.ErrInvalidRequest
		}
		q.After = &c
	}
	return q, nil
}

/* cut splits rows read with limit+1: the extra row only says that another page follows. */
func cut(rows []Gifticon, limit int) ([]Gifticon, *string) {
	if len(rows) <= limit {
		return rows, nil
	}
	next := cursorOf(rows[limit-1]).String()
	return rows[:limit], &next
}
