package push

import (
	"encoding/json"
	"testing"
)

func TestPayloadLinksTheEvent(t *testing.T) {
	id := "rule~2026-12-10"
	var got map[string]string
	_ = json.Unmarshal(Payload("내일 일정", "내일 일정: 회의", &id), &got)
	if got["title"] != "내일 일정" || got["body"] != "내일 일정: 회의" || got["url"] != "/?eventId=rule~2026-12-10" {
		t.Fatalf("payload %v", got)
	}
	_ = json.Unmarshal(Payload("테스트 알림", "x", nil), &got)
	if got["url"] != "/" {
		t.Fatalf("payload %v", got)
	}
}
