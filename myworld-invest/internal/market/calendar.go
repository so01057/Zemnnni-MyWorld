package market

import (
	"context"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
)

// States of a market.
const (
	Open   = "OPEN"
	Closed = "CLOSED"
)

// Countries of the calendar.
const (
	KR = "KR"
	US = "US"
)

// State is one market now. NextOpen is when it opens next, nil while it is open and when nobody
// knows (no Toss key told the trading hours).
type State struct {
	State    string     `json:"state"`
	NextOpen *time.Time `json:"nextOpen"`
}

// States is both markets now.
type States struct {
	KR State `json:"KR"`
	US State `json:"US"`
}

// BothClosed reports that no market the dashboard shows trades now.
func (s States) BothClosed() bool { return s.KR.State == Closed && s.US.State == Closed }

// CalendarSource is the trading hours API (broker.TossClient).
type CalendarSource interface {
	MarketSessions(ctx context.Context, appKey, appSecret, country string) ([]broker.MarketSession, error)
}

const (
	// calendarFor is how long the trading hours are used before they are asked again.
	calendarFor = time.Hour
	// calendarGap is how soon a key that gave none is asked again.
	calendarGap = time.Minute
	// calendarLimit is how long one ask may take.
	calendarLimit = 10 * time.Second
)

// Calendar tells whether the Korean and US markets are open, from the trading hours a user's Toss
// key gave (holidays included). A market counts as open in every session Toss trades it in: before
// and after the regular hours too, and in the US day market. Without trading hours it is a guess
// from the weekday and the regular hours.
type Calendar struct {
	toss   CalendarSource
	kr, us kept[[]broker.MarketSession]
}

func NewCalendar(toss CalendarSource) *Calendar { return &Calendar{toss: toss} }

// Refresh asks for the trading hours with this key, beside the caller, when the ones here are
// calendarFor old.
func (c *Calendar) Refresh(ctx context.Context, key broker.Key) {
	for country, hours := range map[string]*kept[[]broker.MarketSession]{KR: &c.kr, US: &c.us} {
		if _, fresh := hours.get(calendarFor); fresh {
			continue
		}
		hours.renew(ctx, key.ID, calendarGap, calendarLimit, func(ctx context.Context) ([]broker.MarketSession, bool) {
			/* the client logs a failure */
			list, err := c.toss.MarketSessions(ctx, key.AppKey, key.AppSecret, country)
			return list, err == nil
		})
	}
}

// States is both markets now.
func (c *Calendar) States() States {
	now := time.Now()
	out := States{KR: State{State: Closed}, US: State{State: Closed}}
	for _, m := range []struct {
		to    *State
		hours *kept[[]broker.MarketSession]
		open  func(time.Time) bool
	}{
		{&out.KR, &c.kr, func(t time.Time) bool { return KrMarketState(t) == broker.SessionRegular }},
		{&out.US, &c.us, usRegular},
	} {
		session, next, known := at(m.hours, now)
		if session != "" || !known && m.open(now) {
			m.to.State = Open
			continue
		}
		if known && !next.IsZero() {
			next = next.UTC()
			m.to.NextOpen = &next
		}
	}
	return out
}

// Session is the session (PRE, REGULAR, POST) of a market now or CLOSED, false when no Toss key
// told its trading hours.
func (c *Calendar) Session(country string) (string, bool) {
	hours := &c.us
	if country == KR {
		hours = &c.kr
	}
	session, _, known := at(hours, time.Now())
	if session == "" {
		session = Closed
	}
	return session, known
}

// at finds the session under way at now, or the start of the next one. known is false when there
// are no hours or now is past the last of them: they name the next business day, so they hold over
// a long weekend also when nobody renews them.
func at(hours *kept[[]broker.MarketSession], now time.Time) (session string, next time.Time, known bool) {
	list, ok := hours.last()
	if !ok || len(list) == 0 || now.Before(list[0].Start) {
		return "", time.Time{}, false
	}
	for _, s := range list {
		if now.Before(s.Start) {
			return "", s.Start, true
		}
		if now.Before(s.End) {
			return s.Name, time.Time{}, true
		}
	}
	return "", time.Time{}, false
}

var (
	seoul   = mustZone("Asia/Seoul")
	newYork = mustZone("America/New_York")
)

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// sinceMidnight is the wall clock of t as time since midnight, and false on a weekend.
func sinceMidnight(t time.Time) (time.Duration, bool) {
	wd := t.Weekday()
	clock := time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute + time.Duration(t.Second())*time.Second +
		time.Duration(t.Nanosecond())
	return clock, wd != time.Saturday && wd != time.Sunday
}

// KrMarketState guesses the KRX session from KST: weekdays 09:00–15:30 are REGULAR. It knows no
// holidays and is used only while the calendar has no trading hours.
func KrMarketState(now time.Time) string {
	since, weekday := sinceMidnight(now.In(seoul))
	switch {
	case !weekday:
		return Closed
	case since < 9*time.Hour:
		return broker.SessionPre
	case since > 15*time.Hour+30*time.Minute:
		return broker.SessionPost
	}
	return broker.SessionRegular
}

// usRegular guesses the regular session of the US market: weekdays 09:30–16:00 in New York.
func usRegular(now time.Time) bool {
	since, weekday := sinceMidnight(now.In(newYork))
	return weekday && since >= 9*time.Hour+30*time.Minute && since < 16*time.Hour
}
