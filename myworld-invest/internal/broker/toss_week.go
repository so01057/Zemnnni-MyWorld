package broker

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

const (
	weekDays = 5
	// weekStep is the width of a bar of FetchWeek. Toss has bars of a minute and of a day only.
	weekStep = 15 * time.Minute
	// weekPages is how many pages of minute bars one day may take: a regular session is 390 minutes.
	weekPages = 3
)

// minuteBar is one candle of a minute, from start on.
type minuteBar struct {
	start time.Time
	Candle
}

// FetchWeek is the last five trading days in bars of 15 minutes, oldest first, put together from
// the minute candles of the regular session: one call for the days and two for each day. When a
// call fails it gives none, so that no day is missing in between.
func (c *TossClient) FetchWeek(ctx context.Context, appKey, appSecret, symbol, country string) []Candle {
	id := pairOf(appKey, appSecret)
	out, err := tossWithToken(ctx, c, stepCandles, appKey, appSecret, func(token string) ([]Candle, error) {
		zone := newYork
		if country == "KR" {
			zone = seoul
		}
		days, _, err := c.candlePage(ctx, id, token, symbol, "1d", weekDays, "", zone, time.DateOnly)
		if err != nil {
			return nil, err
		}
		slices.Reverse(days)
		bars, errs := make([][]Candle, len(days)), make([]error, len(days))
		var asking sync.WaitGroup
		for i, day := range days {
			asking.Go(func() { bars[i], errs[i] = c.weekDay(ctx, id, token, symbol, day.Date, zone) })
		}
		asking.Wait()
		for _, err := range errs {
			if err != nil {
				return nil, err
			}
		}
		return slices.Concat(bars...), nil
	})
	if err != nil {
		return nil
	}
	return out
}

// weekDay is the 15 minute bars of one day's regular session, by the same hours the chart uses for
// Yahoo.
func (c *TossClient) weekDay(ctx context.Context, id pairID, token, symbol, day string, zone *time.Location) ([]Candle, error) {
	date, err := time.ParseInLocation(time.DateOnly, day, zone)
	if err != nil {
		return nil, classify(Toss, stepCandles, errShape)
	}
	open, closeAt := date.Add(9*time.Hour+30*time.Minute), date.Add(16*time.Hour)
	if zone == seoul {
		open, closeAt = date.Add(9*time.Hour), date.Add(15*time.Hour+30*time.Minute)
	}
	/* a clock change is at night, so the hours are set by the wall clock, not by adding to midnight */
	wall := func(t time.Time) time.Time {
		d := t.Sub(date)
		return time.Date(date.Year(), date.Month(), date.Day(), int(d.Hours()), int(d.Minutes())%60, 0, 0, zone)
	}
	open, closeAt = wall(open), wall(closeAt)
	var minutes []minuteBar
	/* a minute bar is stamped with its end; the closing auction trades in the minute after the close */
	before := closeAt.Add(time.Minute).Format(time.RFC3339)
	for range weekPages {
		page, next, err := c.candlePage(ctx, id, token, symbol, "1m", 200, before, zone, time.RFC3339)
		if err != nil {
			return nil, err
		}
		done := next == "" || next == before
		for _, bar := range page {
			end, err := time.Parse(time.RFC3339, bar.Date)
			if err != nil {
				continue
			}
			start := end.Add(-time.Minute).In(zone)
			if start.Before(open) {
				done = true
				break
			}
			/* before includes the bar it names, so a page can begin with the last one of the page before */
			if n := len(minutes); n == 0 || start.Before(minutes[n-1].start) {
				minutes = append(minutes, minuteBar{start: start, Candle: bar})
			}
		}
		if done {
			break
		}
		before = next
	}
	slices.Reverse(minutes)
	var out []Candle
	for _, m := range minutes {
		at := min(m.start.Sub(open)/weekStep, closeAt.Sub(open)/weekStep-1)
		label := open.Add(at * weekStep).Format("2006-01-02 15:04")
		if n := len(out); n > 0 && out[n-1].Date == label {
			b := &out[n-1]
			b.High, b.Low, b.Close, b.Volume = max(b.High, m.High), min(b.Low, m.Low), m.Close, b.Volume+m.Volume
			continue
		}
		bar := m.Candle
		bar.Date = label
		out = append(out, bar)
	}
	return out, nil
}

// candlePage is one page of candles, newest first, with their times in layout, and the before of
// the next page ("" at the end).
func (c *TossClient) candlePage(ctx context.Context, id pairID, token, symbol, interval string, count int, before string,
	zone *time.Location, layout string) ([]Candle, string, error) {
	q := []string{"symbol", symbol, "interval", interval, "count", strconv.Itoa(count), "adjusted", "true"}
	query := jv.Query(q...)
	if before != "" {
		query += beforeParam(before)
	}
	resp, err := c.call(ctx, id, groupChart, get, c.base+"/api/v1/candles?"+query, nil, headers(tossJSON, bearer(token))...)
	if err != nil {
		return nil, "", c.marketFail(ctx, stepCandles, err)
	}
	page, next, _ := tossCandles(resp, zone, layout)
	if next == nil {
		return page, "", nil
	}
	return page, *next, nil
}
