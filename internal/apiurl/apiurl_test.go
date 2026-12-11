package apiurl

import (
	"net/url"
	"testing"
)

func TestParseAccepts(t *testing.T) {
	cases := map[string]string{
		"https://app.lenvps.vn":    "https://app.lenvps.vn",
		"https://APP.lenvps.vn/":   "https://app.lenvps.vn",
		"http://localhost:3200":    "http://localhost:3200",
		"http://127.0.0.1:3200/":   "http://127.0.0.1:3200",
		"http://[::1]:3200":        "http://[::1]:3200",
		" https://x.example:8443 ": "https://x.example:8443",
	}
	for in, want := range cases {
		u, err := Parse(in)
		if err != nil {
			t.Errorf("Parse(%q): %v", in, err)
			continue
		}
		if got := Origin(u); got != want {
			t.Errorf("Parse(%q) = %q, muốn %q", in, got, want)
		}
	}
}

func TestParseRejects(t *testing.T) {
	for _, in := range []string{
		"http://app.lenvps.vn",          // http tới host thật
		"http://localhost.evil.example", // giả localhost
		"http://127.0.0.1.nip.io",
		"http://10.0.0.5:3200",
		"ftp://app.lenvps.vn",
		"app.lenvps.vn",
		"https://user:pass@app.lenvps.vn",
		"https://app.lenvps.vn/api",
		"https://app.lenvps.vn?x=1",
		"https://app.lenvps.vn:99999",
		"javascript:alert(1)",
		"",
	} {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) phải bị từ chối", in)
		}
	}
}

func TestResolveOrder(t *testing.T) {
	u, err := Resolve("", "")
	if err != nil || Origin(u) != Default {
		t.Fatalf("mặc định: %v %v", u, err)
	}
	u, _ = Resolve("", "http://localhost:3200")
	if Origin(u) != "http://localhost:3200" {
		t.Fatalf("biến môi trường không được dùng: %v", u)
	}
	u, _ = Resolve("https://a.example", "http://localhost:3200")
	if Origin(u) != "https://a.example" {
		t.Fatalf("cờ phải thắng biến môi trường: %v", u)
	}
}

func TestSafeLink(t *testing.T) {
	base, _ := url.Parse("https://app.lenvps.vn")
	if u, err := SafeLink(base, "/auth/google/reauth?next=/cli"); err != nil || u.String() != "https://app.lenvps.vn/auth/google/reauth?next=/cli" {
		t.Fatalf("link tương đối: %v %v", u, err)
	}
	for _, bad := range []string{"https://evil.example/cli", "//evil.example/x", "http://app.lenvps.vn/cli", "https://u:p@app.lenvps.vn/"} {
		if _, err := SafeLink(base, bad); err == nil {
			t.Errorf("SafeLink(%q) phải bị từ chối", bad)
		}
	}
}
