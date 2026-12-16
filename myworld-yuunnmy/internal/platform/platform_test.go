package platform

import (
	"testing"
	"time"
)

func TestLoadConfigDefaults(t *testing.T) {
	t.Setenv("YUUNNMY_NAVER_BLOG_ID", "")
	t.Setenv("YUUNNMY_NAVER_REQUEST_DELAY_MS", "")
	c := LoadConfig()
	if c.Port != "8086" || c.NaverBlogID != "" || c.NaverBaseURL != "https://blog.naver.com" ||
		c.RequestDelay != 1500*time.Millisecond || c.RequestJitter != time.Second || c.PageDelay != 800*time.Millisecond {
		t.Fatalf("defaults = %+v", c)
	}
}

func TestLoadConfigKeepsTheRequestDelayFloor(t *testing.T) {
	t.Setenv("YUUNNMY_NAVER_REQUEST_DELAY_MS", "200")
	if c := LoadConfig(); c.RequestDelay != MinRequestDelay {
		t.Fatalf("delay = %v, want %v", c.RequestDelay, MinRequestDelay)
	}
	t.Setenv("YUUNNMY_NAVER_REQUEST_DELAY_MS", "3000")
	if c := LoadConfig(); c.RequestDelay != 3*time.Second {
		t.Fatalf("delay = %v", c.RequestDelay)
	}
}
