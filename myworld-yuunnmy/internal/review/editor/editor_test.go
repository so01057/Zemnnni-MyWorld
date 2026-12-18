package editor

import (
	"strings"
	"testing"
)

func TestParseNeedsEveryItemAndNeverPassesAnIssue(t *testing.T) {
	r, err := Parse("```json\n" + `{"items":[{"item":1,"pass":true},{"item":2,"pass":true,"issues":["2번 블록: 포인트에 없는 가격"]},` +
		`{"item":3,"pass":true,"issues":[" "]},{"item":4,"pass":false},{"item":5,"pass":true},{"item":9,"pass":false}]}` + "\n```")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Items) != 5 || r.Items[1].Pass || !r.Items[2].Pass || r.Items[3].Pass || r.Passed() || r.Items[0].Name != Checklist[0] {
		t.Fatalf("review = %+v", r)
	}
	if is := r.Issues(); len(is) != 1 || !strings.HasPrefix(is[0], "[2. 근거 없는 사실이 있는가]") {
		t.Fatalf("issues = %q", is)
	}
	if _, err := Parse(`{"items":[{"item":1,"pass":true}]}`); err == nil {
		t.Fatal("missing items must fail")
	}
	if _, err := Parse("검수했습니다"); err == nil {
		t.Fatal("no JSON must fail")
	}
}
