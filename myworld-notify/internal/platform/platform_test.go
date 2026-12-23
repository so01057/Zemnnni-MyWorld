package platform

import (
	"testing"
	"time"
)

func TestLoadConfigDefaults(t *testing.T) {
	for _, k := range []string{"PORT", "DB_URL", "DB_USERNAME", "NOTIFY_CONSUME_INTERVAL_MS", "WITHDRAWAL_CONSUME_INTERVAL_MS", "NOTIFY_RETENTION_DAYS"} {
		t.Setenv(k, "")
	}
	c := LoadConfig()
	if c.Port != "8087" || c.DBUser != "myworld_notify" || c.RetentionDays != 90 ||
		c.ConsumeEvery != 2*time.Second || c.WithdrawalEvery != 30*time.Second {
		t.Fatalf("defaults = %+v", c)
	}
}

func TestLoadConfigRefusesBadNumbers(t *testing.T) {
	for _, bad := range []string{"0", "-3", "abc", "1.5"} {
		t.Setenv("NOTIFY_RETENTION_DAYS", bad)
		t.Setenv("NOTIFY_CONSUME_INTERVAL_MS", bad)
		c := LoadConfig()
		if c.RetentionDays != DefaultRetentionDays || c.ConsumeEvery != 2*time.Second {
			t.Fatalf("%q: retention = %d, every = %s", bad, c.RetentionDays, c.ConsumeEvery)
		}
	}
	t.Setenv("NOTIFY_RETENTION_DAYS", "30")
	t.Setenv("NOTIFY_CONSUME_INTERVAL_MS", "250")
	if c := LoadConfig(); c.RetentionDays != 30 || c.ConsumeEvery != 250*time.Millisecond {
		t.Fatalf("set values = %+v", c)
	}
}
