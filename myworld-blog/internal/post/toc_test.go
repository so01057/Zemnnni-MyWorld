package post

import (
	"reflect"
	"testing"
)

func TestTOC(t *testing.T) {
	md := "# 제목\n\n## 왜 Go인가?\n\n### `go.work` 쓰기\n\n```md\n## 코드 안 제목\n```\n\n## 왜 Go인가?\n#### 너무 깊음\n"
	want := []Heading{
		{Level: 2, Text: "왜 Go인가?", ID: "왜-go인가"},
		{Level: 3, Text: "go.work 쓰기", ID: "gowork-쓰기"},
		{Level: 2, Text: "왜 Go인가?", ID: "왜-go인가-1"},
	}
	if got := TOC(md); !reflect.DeepEqual(got, want) {
		t.Fatalf("TOC = %+v", got)
	}
}
