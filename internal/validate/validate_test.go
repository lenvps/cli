package validate

import (
	"strings"
	"testing"
)

func TestEnvKey(t *testing.T) {
	for _, ok := range []string{"DATABASE_URL", "_X", "A1"} {
		if err := EnvKey(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "1A", "a", "A-B", "A B", "LENVPS_TOKEN", "A\nB", strings.Repeat("A", 129)} {
		if EnvKey(bad) == nil {
			t.Errorf("%q phải bị từ chối", bad)
		}
	}
}

func TestEnvValue(t *testing.T) {
	if EnvValue("dòng 1\ndòng 2") != nil {
		t.Error("xuống dòng phải được nhận")
	}
	if EnvValue("a\x00b") == nil || EnvValue("\xff") == nil || EnvValue(strings.Repeat("x", MaxEnvValue+1)) == nil {
		t.Error("NUL, UTF-8 hỏng, quá dài phải bị từ chối")
	}
}

func TestSlugs(t *testing.T) {
	if Slug("shop-api") != nil || Slug("lenvps-x") == nil || Slug("-a") == nil || Slug("a--b") == nil || Slug("A") == nil {
		t.Error("Slug sai")
	}
	if EnvSlug("staging") != nil || EnvSlug("Staging") == nil || EnvSlug("1x") == nil {
		t.Error("EnvSlug sai")
	}
}

func TestHostname(t *testing.T) {
	if h, err := Hostname("Shop.VN."); err != nil || h != "shop.vn" {
		t.Fatalf("%q %v", h, err)
	}
	for _, bad := range []string{"shop", "1.2.3.4", "x.lenvps.app", "lenvps.vn", "a b.vn", "evil.vn\r\nX: y", "*.shop.vn", "-a.vn"} {
		if _, err := Hostname(bad); err == nil {
			t.Errorf("%q phải bị từ chối", bad)
		}
	}
}

func TestSourceRules(t *testing.T) {
	if Repo("owner/app") != nil || Repo("owner/../x") == nil || Repo("a b/c") == nil {
		t.Error("Repo sai")
	}
	digest := strings.Repeat("a", 64)
	if ImageRef("ghcr.io/org/app:1.2@sha256:"+digest) != nil || ImageRef("nginx:latest") == nil {
		t.Error("ImageRef sai")
	}
	if Commit(strings.Repeat("a", 40)) != nil || Commit("abc") == nil {
		t.Error("Commit sai")
	}
	if Branch("feature/x") != nil || Branch("--upload-pack=x") == nil || Branch("a..b") == nil {
		t.Error("Branch sai")
	}
	if HealthPath("/healthz") != nil || HealthPath("//evil") == nil || HealthPath("/a\r\nb") == nil {
		t.Error("HealthPath sai")
	}
	if !UUID("0b9e2c1a-1111-4222-8333-444455556666") || UUID("../../x") {
		t.Error("UUID sai")
	}
}
