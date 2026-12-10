// Package queryrange checks the from~to range of list queries. Expanding recurring events and
// predicting periods costs time in proportion to the range, so it has an upper bound. 400 days
// covers the month and week screens, the kanban board and a year view.
//
// Java counterpart: com.zemnnni.plan.global.util.QueryRanges.
package queryrange

import (
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
)

// MaxDays is the longest range, counting both ends.
const MaxDays = 400

// Check refuses a reversed or missing range (PLAN043) and one longer than MaxDays (PLAN044).
func Check(from, to *time.Time) error {
	if from == nil || to == nil || jtime.DateOf(*to).Before(jtime.DateOf(*from)) {
		return planerr.New(planerr.QueryRangeInvalid)
	}
	if jtime.DaysBetween(*from, *to)+1 > MaxDays {
		return planerr.New(planerr.QueryRangeTooLong, MaxDays)
	}
	return nil
}
