package validate

import (
	"strings"
	"testing"
)

func TestLogQuery(t *testing.T) {
	// 100 chữ ở dạng tách dấu: máy chủ gộp NFC còn 100 ký tự, CLI không được chặn oan.
	nfd := strings.Repeat("e\u0301", MaxLogQuery)
	for _, good := range []string{"", "timeout", "lỗi kết nối", strings.Repeat("x", MaxLogQuery), nfd, `a"b'c;-- OR 1=1`} {
		if err := LogQuery(good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
	for _, bad := range []string{strings.Repeat("x", MaxLogQuery+1), "a\nb", "a\tb", "pay\u200bpal", "\u202eabc", "\x1b[2J", "\xff"} {
		if LogQuery(bad) == nil {
			t.Errorf("%q phải bị từ chối", bad)
		}
	}
}

func TestHTTPStatusFilter(t *testing.T) {
	for _, good := range []string{"1xx", "5xx", "100", "404", "599"} {
		if err := HTTPStatusFilter(good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
	for _, bad := range []string{"", "4XX", "6xx", "600", "099", "40", "4xxx", "4x", "x04", " 404"} {
		if HTTPStatusFilter(bad) == nil {
			t.Errorf("%q phải bị từ chối", bad)
		}
	}
}
