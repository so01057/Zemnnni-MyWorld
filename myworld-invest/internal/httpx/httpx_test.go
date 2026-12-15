package httpx

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

func codes() map[string]*response.Error {
	return map[string]*response.Error{
		"INV001": ErrBrokerKeyNotFound, "INV002": ErrBrokerKeyInactive, "INV003": ErrUnsupportedBroker("{0}").(*response.Error),
		"INV004": ErrOrderTypeInvalid, "INV005": ErrOrderQuantity, "INV006": ErrSettingNotFound, "INV007": ErrWatchStockNotFound,
		"INV008": ErrKakaoNotConfigured, "INV009": ErrNotificationSendErr, "INV010": ErrNotifyTimeInvalid(ptr("{0}")).(*response.Error),
	}
}

func ptr(s string) *string { return &s }

// Java: InvestErrorCodeMessageTest, extended to compare status and wording with the Java
// sources while they are still in the module.
func TestErrorCodesMatchJava(t *testing.T) {
	enum, err1 := os.ReadFile("../../src/main/java/com/zemnnni/invest/global/exception/InvestErrorCode.java")
	props, err2 := os.ReadFile("../../src/main/resources/messages.properties")
	if err1 != nil || err2 != nil {
		t.Skip("Java sources removed; the codes were checked against them before")
	}
	status := map[string]int{"NOT_FOUND": 404, "BAD_REQUEST": 400, "SERVICE_UNAVAILABLE": 503, "INTERNAL_SERVER_ERROR": 500}
	got := codes()
	seen := 0
	for _, m := range regexp.MustCompile(`HttpStatus\.(\w+), "(INV\d{3})"`).FindAllStringSubmatch(string(enum), -1) {
		e, ok := got[m[2]]
		if !ok {
			t.Errorf("%s has no Go error", m[2])
			continue
		}
		seen++
		if e.Status != status[m[1]] || e.Code != m[2] {
			t.Errorf("%s: status %d code %s, Java %s", m[2], e.Status, e.Code, m[1])
		}
		key := "error.inv." + strings.TrimPrefix(m[2], "INV") + "="
		for _, line := range strings.Split(strings.ReplaceAll(string(props), "\r\n", "\n"), "\n") {
			if strings.HasPrefix(line, key) && strings.TrimPrefix(line, key) != e.Detail {
				t.Errorf("%s detail %q, Java %q", m[2], e.Detail, strings.TrimPrefix(line, key))
			}
		}
	}
	if seen != len(got) {
		t.Errorf("Java has %d codes, Go %d", seen, len(got))
	}
}

func TestParamsLikeSpring(t *testing.T) {
	r := httptest.NewRequest("GET", "/x?q=&interval=abc&period=", nil)
	if v, err := Param(r, "q"); err != nil || v != "" {
		t.Errorf("present empty q = %q %v", v, err)
	}
	if _, err := Param(r, "missing"); err == nil || err.(*response.Error).Detail != "필수 요청 값이 없습니다: missing" {
		t.Errorf("missing = %v", err)
	}
	if _, err := IntParam(r, "interval", 5); err != ErrTypeMismatch {
		t.Errorf("interval=abc = %v", err)
	}
	if v, _ := IntParam(httptest.NewRequest("GET", "/x?interval=", nil), "interval", 5); v != 5 {
		t.Errorf("empty interval = %d", v)
	}
	if StrParam(r, "period", "1M") != "1M" {
		t.Error("empty period must give the default")
	}
	w := httptest.NewRecorder()
	if _, err := Body(w, httptest.NewRequest("POST", "/x", strings.NewReader(""))); err != ErrUnreadable {
		t.Errorf("empty body = %v", err)
	}
	if _, err := Body(w, httptest.NewRequest("POST", "/x", strings.NewReader(`[1]`))); err != ErrUnreadable {
		t.Errorf("array body = %v", err)
	}
	Reply(w, httptest.NewRequest("GET", "/x", nil), nil, ErrUnsupportedBroker("EBEST"))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"code":"INV003"`) ||
		!strings.Contains(w.Body.String(), "지원하지 않는 증권사입니다: EBEST") || w.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("reply = %d %s %s", w.Code, w.Header(), w.Body)
	}
}
