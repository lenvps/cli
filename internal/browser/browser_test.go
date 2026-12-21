package browser

import "testing"

func TestCheck(t *testing.T) {
	for _, ok := range []string{"https://app.lenvps.com/cli", "http://localhost:3200/cli", "http://127.0.0.1:3200/x"} {
		if err := Check(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"http://app.lenvps.com", "file:///etc/passwd", "javascript:alert(1)", "https://a.vn/x y", "--help", "https://u:p@a.vn"} {
		if Check(bad) == nil {
			t.Errorf("%s phải bị từ chối", bad)
		}
	}
}
