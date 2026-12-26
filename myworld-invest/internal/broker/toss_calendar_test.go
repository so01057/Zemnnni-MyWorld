package broker_test

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/market"
)

func TestCalendarGuessesWhenTheRegularHoursCannotBeRead(t *testing.T) {
	const good = `{"startTime":"2000-01-03T09:00:00+09:00","endTime":"2000-01-03T15:30:00+09:00"}`
	for name, c := range map[string]struct {
		regular string
		log     bool
	}{
		"readable":    {regular: good},
		"missing":     {regular: `null`, log: true},
		"not a time":  {regular: `{"startTime":"soon","endTime":"2000-01-03T15:30:00+09:00"}`, log: true},
		"no end":      {regular: `{"startTime":"2000-01-03T09:00:00+09:00"}`, log: true},
		"not a shape": {regular: `"09:00"`, log: true},
	} {
		t.Run(name, func(t *testing.T) {
			buf := captureLog(t)
			synctest.Test(t, func(t *testing.T) {
				/* the test clock starts on Saturday 2000-01-01T00:00Z: go to Monday 10:00 in Seoul */
				time.Sleep(49 * time.Hour)
				m := &marketToss{answer: func(path string, _ url.Values) (int, string) {
					if path != "/api/v1/market-calendar/KR" {
						return 404, `{}`
					}
					return 200, `{"result":{"previousBusinessDay":{"integrated":null},"today":{"integrated":{
						"preMarket":{"startTime":"2000-01-03T08:00:00+09:00","endTime":"2000-01-03T08:50:00+09:00"},
						"regularMarket":` + c.regular + `,
						"afterMarket":{"startTime":"2000-01-03T15:30:00+09:00","endTime":"2000-01-03T20:00:00+09:00"}}},
						"nextBusinessDay":{"integrated":null}}}`
				}}
				cal := market.NewCalendar(m.client())
				cal.Refresh(context.Background(), broker.Key{ID: "k1", AppKey: testAppKey, AppSecret: testAppSecret})
				synctest.Wait()
				time.Sleep(time.Second)
				synctest.Wait()
				if len(m.seen()) != 2 {
					t.Fatalf("calls = %v", m.seen())
				}
				if raw, _ := json.Marshal(cal.States().KR); string(raw) != `{"state":"OPEN","nextOpen":null}` {
					t.Fatalf("during the regular hours: %s", raw)
				}
				if _, known := cal.Session(market.KR); known == c.log {
					t.Fatalf("hours known = %v", known)
				}
			})
			if strings.Contains(buf.String(), "장 운영 시간 조회") != c.log {
				t.Fatalf("logged: %s", buf)
			}
		})
	}
}
