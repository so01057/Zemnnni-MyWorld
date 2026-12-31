package app

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

/* The startup line gives the number of users who may save reports and none of their ids. */
func TestLogReportSavers(t *testing.T) {
	before := slog.Default()
	defer slog.SetDefault(before)
	for _, c := range []struct {
		ids  []string
		want string
	}{{nil, "level=WARN"}, {[]string{"made-up-a", "made-up-b"}, "level=INFO"}} {
		var logs bytes.Buffer
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		logReportSavers(c.ids)
		got := logs.String()
		if strings.Count(got, "\n") != 1 || !strings.Contains(got, c.want) || strings.Contains(got, "made-up") {
			t.Fatalf("%d users: %s", len(c.ids), got)
		}
	}
}
