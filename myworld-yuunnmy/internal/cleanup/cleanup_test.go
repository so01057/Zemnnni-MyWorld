package cleanup

import (
	"context"
	"strings"
	"testing"
)

/*
A value that is not a user id is refused before the database is touched: the Service here has no
pool, so reaching it would panic. nil means the withdrawal message is acknowledged. An id in upper
or mixed case is such a value: auth makes ids in lower case only (UlidUtils.isValidUlid).
*/
func TestRemoveUserSkipsWhatIsNotAUserID(t *testing.T) {
	const id = "01jitleavinguser0000000001"
	for _, bad := range []string{"", " ", id[:25], id + "1", id[:25] + "%", id[:25] + "_", id[:25] + "\n", " " + id[:25], id[:25] + "-",
		"bad\x00user", strings.ToUpper(id), "01JITleavinguser0000000001", id[:25] + "A", "\xff\xfe", "../../" + id[:20], "한글" + id[:24], strings.Repeat("a", 5000)} {
		if err := NewService(nil, nil).RemoveUser(context.Background(), bad); err != nil {
			t.Fatalf("%d bytes: %v", len(bad), err)
		}
	}
	if !userIDPattern.MatchString(id) {
		t.Fatalf("%s must pass", id)
	}
}
