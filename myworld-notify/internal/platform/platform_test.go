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

func TestStreamSettings(t *testing.T) {
	keys := []string{"NOTIFY_STREAM_HEARTBEAT_MS", "NOTIFY_STREAM_MAX_AGE_MS", "NOTIFY_STREAM_LOGOUT_CHECK_MS", "NOTIFY_STREAM_MAX_PER_USER"}
	for _, bad := range []string{"", "0", "-1", "abc"} {
		for _, k := range keys {
			t.Setenv(k, bad)
		}
		if c := LoadConfig(); c.StreamHeartbeat != 25*time.Second || c.StreamMaxAge != 15*time.Minute ||
			c.StreamLogoutCheck != 10*time.Second || c.StreamMaxPerUser != 5 {
			t.Fatalf("%q: stream settings = %s, %s, %s, %d", bad, c.StreamHeartbeat, c.StreamMaxAge, c.StreamLogoutCheck, c.StreamMaxPerUser)
		}
	}
	t.Setenv("NOTIFY_STREAM_HEARTBEAT_MS", "10000")
	t.Setenv("NOTIFY_STREAM_MAX_AGE_MS", "60000")
	t.Setenv("NOTIFY_STREAM_LOGOUT_CHECK_MS", "2000")
	t.Setenv("NOTIFY_STREAM_MAX_PER_USER", "3")
	if c := LoadConfig(); c.StreamHeartbeat != 10*time.Second || c.StreamMaxAge != time.Minute ||
		c.StreamLogoutCheck != 2*time.Second || c.StreamMaxPerUser != 3 {
		t.Fatalf("set stream settings = %s, %s, %s, %d", c.StreamHeartbeat, c.StreamMaxAge, c.StreamLogoutCheck, c.StreamMaxPerUser)
	}
}

func TestSendSettings(t *testing.T) {
	for _, bad := range []string{"", "0", "-1", "abc"} {
		t.Setenv("NOTIFY_SEND_DAILY_LIMIT", bad)
		t.Setenv("NOTIFY_SEND_KEEP", bad)
		if c := LoadConfig(); c.SendDailyLimit != 1000 || c.SendKeep != 1000 {
			t.Fatalf("%q: send settings = %d, %d", bad, c.SendDailyLimit, c.SendKeep)
		}
	}
	t.Setenv("NOTIFY_SEND_DAILY_LIMIT", "20")
	t.Setenv("NOTIFY_SEND_KEEP", "30")
	if c := LoadConfig(); c.SendDailyLimit != 20 || c.SendKeep != 30 {
		t.Fatalf("set send settings = %d, %d", c.SendDailyLimit, c.SendKeep)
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
