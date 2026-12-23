package cleanup

import (
	"context"
	"strings"
	"testing"
)

/*
A value that is not a user id is refused before the database is touched: the Service here has no
pool, so reaching it would panic. nil means the withdrawal message is acknowledged.
*/
func TestRemoveUserSkipsWhatIsNotAUserID(t *testing.T) {
	const id = "01JITLEAVINGUSER0000000001"
	for _, bad := range []string{"", " ", id[:25], id + "1", id[:25] + "%", id[:25] + "_", id[:25] + "\n", " " + id[:25], id[:25] + "-",
		"bad\x00user", "\xff\xfe", "../../" + id[:20], "한글" + id[:24], strings.Repeat("a", 5000)} {
		if err := NewService(nil, nil).RemoveUser(context.Background(), bad); err != nil {
			t.Fatalf("%d bytes: %v", len(bad), err)
		}
	}
	for _, good := range []string{id, strings.ToLower(id)} {
		if !userIDPattern.MatchString(good) {
			t.Fatalf("%s must pass", good)
		}
	}
}
