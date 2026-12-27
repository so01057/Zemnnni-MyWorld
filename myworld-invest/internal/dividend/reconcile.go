package dividend

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// goneAfter is how long a row must have been missing before a reading without it takes it away.
// Toss may leave a line out for some hours, and every reading of those hours comes without it: a
// screen opened again, two keys of one account, a key registered again. So the readings of one day
// count once. It is less than the 24 hours between two daily collections, so that one that starts
// or ends a little earlier than the day before still counts as the second.
const goneAfter = 20 * time.Hour

// kept is a stored row with what is known of its past. PayDate is midnight UTC.
type kept struct {
	Receipt
	// Created is when it was stored, Seen when Toss last listed it.
	Created time.Time
	Seen    time.Time
	// Missed is when a complete reading first came without it, nil while Toss lists it.
	Missed *time.Time
	// Gone is a row Toss no longer lists. It does not count and is not shown.
	Gone bool
}

// plan is what Save has to write.
type plan struct {
	add []Receipt
	// seen is the ids of the stored rows Toss listed this time.
	seen []string
	// changed is the stored rows whose Cancelled, Gone or Missed is another now.
	changed []kept
}

// place is where an amended line stands in for the old one: the same stock on the same day (of
// one account).
type place struct{ stock, day string }

func placeOf(r Receipt) place { return place{r.StockCode, r.PayDate.Format(time.DateOnly)} }

// reconcile brings the stored rows of one account in line with what Toss lists now. stored has at
// least the rows of b's lines and those paid since b.From.
//
// Toss's list is right for the time that was read to the end. A row it lists counts, whatever was
// thought of it before. A row it does not list is, in this order:
//
//  1. cancelled, when a cancellation of the same stock and amounts explains it (see pair),
//  2. gone at once, when the list has a line of the same stock and day that came after the row
//     was last listed: the row was amended,
//  3. gone when a complete reading goneAfter or more ago came without it too, and none since had
//     it: Toss may leave a line out for a moment. A reading sooner than that changes nothing.
//
// A reading that did not end says nothing about what it did not list. Neither do the days up to
// b.From: Toss filters by settlement date, and the first day may be cut. Cancellations are stored
// and paired only by a complete reading from the start, for the dividend one undoes may be older
// than any later start.
func reconcile(b Batch, stored []kept, now time.Time) plan {
	var p plan
	rows := slices.Clone(stored)
	byKey := make(map[string]*kept, len(rows))
	for i := range rows {
		byKey[rows[i].TxKey] = &rows[i]
	}
	whole := b.Complete && b.From == ""
	listed := make(map[string]bool, len(b.Rows))
	/* when the newest dividend listed at a place came, or came back */
	newest := map[place]time.Time{}
	var known, fresh []Receipt
	for _, x := range b.Rows {
		listed[x.TxKey] = true
		k, came := byKey[x.TxKey], now
		switch {
		case k != nil:
			if !k.Gone {
				came = k.Created
			}
			k.Cancelled, k.Gone, k.Missed = x.Cancelled, false, nil
			p.seen = append(p.seen, k.ID)
			if x.Cancelled {
				known = append(known, x)
			}
		case x.Cancelled && !whole:
			continue
		default:
			p.add = append(p.add, x)
			if x.Cancelled {
				fresh = append(fresh, x)
			}
		}
		if at := placeOf(x); !x.Cancelled && came.After(newest[at]) {
			newest[at] = came
		}
	}
	if b.Complete {
		var missing []*kept
		for i := range rows {
			if k := &rows[i]; !listed[k.TxKey] && k.PayDate.Format(time.DateOnly) > b.From {
				missing = append(missing, k)
			}
		}
		amended := func(k *kept) bool { return newest[placeOf(k.Receipt)].After(k.Seen) }
		if whole {
			missing = pair(missing, known, fresh, amended)
		}
		for _, k := range missing {
			/* the cancellation of a cancelled row may be older than what was read */
			if k.Gone || k.Cancelled && !whole {
				continue
			}
			k.Gone = amended(k) || k.Missed != nil && now.Sub(*k.Missed) >= goneAfter
			if k.Missed == nil {
				k.Missed = &now
			}
		}
	}
	for i, k := range rows {
		was := stored[i]
		if k.Cancelled != was.Cancelled || k.Gone != was.Gone || (k.Missed == nil) != (was.Missed == nil) {
			p.changed = append(p.changed, k)
		}
	}
	return p
}

// pair marks the missing row each cancellation undoes as cancelled, one row for each, and gives
// the missing rows that are left. A known cancellation (stored before) only keeps a row that is
// cancelled already. A fresh one takes a row that still counts first, and among those one that
// was not amended.
func pair(missing []*kept, known, fresh []Receipt, amended func(*kept) bool) []*kept {
	const never = 9
	take := func(c Receipt, rank func(*kept) int) {
		best := -1
		for i, k := range missing {
			if rank(k) == never || !undoes(c, k.Receipt) {
				continue
			}
			if best < 0 || cmp.Or(cmp.Compare(rank(k), rank(missing[best])), order(k, missing[best])) < 0 {
				best = i
			}
		}
		if best < 0 {
			return
		}
		k := missing[best]
		k.Cancelled, k.Gone, k.Missed = true, false, nil
		missing = slices.Delete(missing, best, best+1)
	}
	/* the oldest first: a later one can undo everything an older one can */
	byDay := func(a, b Receipt) int { return a.PayDate.Compare(b.PayDate) }
	slices.SortStableFunc(known, byDay)
	slices.SortStableFunc(fresh, byDay)
	for _, c := range known {
		take(c, func(k *kept) int {
			if k.Cancelled && !k.Gone {
				return 0
			}
			return never
		})
	}
	for _, c := range fresh {
		take(c, func(k *kept) int {
			switch {
			case k.Gone:
				return 3
			case k.Cancelled:
				return 2
			case amended(k):
				return 1
			}
			return 0
		})
	}
	return missing
}

// order puts the newest row first, but the oldest of cancelled ones: a cancellation that Toss
// amended is a cancelled row too, and the dividend it undid is older.
func order(a, b *kept) int {
	n := cmp.Or(b.PayDate.Compare(a.PayDate), strings.Compare(b.ID, a.ID))
	if a.Cancelled && b.Cancelled {
		return -n
	}
	return n
}

// undoes reports whether the cancellation c may be of the dividend r.
func undoes(c, r Receipt) bool {
	return c.StockCode == r.StockCode && c.Currency == r.Currency && number(c.Gross) == number(r.Gross) &&
		number(c.Net) == number(r.Net) && !r.PayDate.After(c.PayDate)
}
