package selfupdate

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// release là một máy chủ phát hành giả, dữ liệu giả, khoá sinh ngay trong test.
type release struct {
	pub      ed25519.PublicKey
	priv     ed25519.PrivateKey
	manifest []byte
	sig      string
	binary   []byte
}

func newRelease(t *testing.T, version string, binary []byte) *release {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(binary)
	m := Manifest{Version: version, Files: []File{{OS: "linux", Arch: "amd64", Name: "lenvps-linux-amd64", Size: int64(len(binary)), SHA256: hex.EncodeToString(sum[:])}}}
	raw, _ := json.Marshal(m)
	return &release{pub: pub, priv: priv, manifest: raw, sig: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, raw)), binary: binary}
}

func (r *release) serve(t *testing.T) *Fetcher {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/manifest.json":
			w.Write(r.manifest)
		case "/manifest.json.sig":
			w.Write([]byte(r.sig))
		case "/lenvps-linux-amd64":
			w.Write(r.binary)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	f, err := NewFetcher(srv.URL, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func fakeExe(t *testing.T) string {
	exe := filepath.Join(t.TempDir(), "lenvps")
	if err := os.WriteFile(exe, []byte("bản cũ"), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

func TestUpgradeHappyPath(t *testing.T) {
	r := newRelease(t, "1.2.0", []byte("bản mới"))
	f := r.serve(t)
	m, err := f.Latest(context.Background(), []ed25519.PublicKey{r.pub})
	if err != nil {
		t.Fatal(err)
	}
	if !Newer(m.Version, "1.1.9") || Newer(m.Version, "1.2.0") || Newer(m.Version, "2.0.0") {
		t.Fatal("so phiên bản sai")
	}
	want, err := m.For("linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	exe := fakeExe(t)
	if err := f.Install(context.Background(), want, exe); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "bản mới" {
		t.Fatalf("exe = %q", got)
	}
	if st, _ := os.Stat(exe); st.Mode().Perm()&0o100 == 0 {
		t.Fatal("bản mới phải chạy được")
	}
}

func TestTamperedBinaryRejected(t *testing.T) {
	r := newRelease(t, "1.2.0", []byte("bản mới"))
	r.binary = []byte(strings.Repeat("X", len(r.binary))) // manifest vẫn ký đúng, file cùng cỡ nhưng khác
	f := r.serve(t)
	m, err := f.Latest(context.Background(), []ed25519.PublicKey{r.pub})
	if err != nil {
		t.Fatal(err)
	}
	want, _ := m.For("linux", "amd64")
	exe := fakeExe(t)
	err = f.Install(context.Background(), want, exe)
	if err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("file bị tráo phải bị từ chối: %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "bản cũ" {
		t.Fatal("exe bị ghi đè dù kiểm không qua")
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".lenvps-upgrade-*")); len(left) != 0 {
		t.Fatalf("còn file tạm: %v", left)
	}
	// File dài hơn kích thước đã ký cũng bị từ chối, không tải hết.
	r.binary = []byte("bản bị tráo dài hơn")
	if err := f.Install(context.Background(), want, exe); err == nil || !strings.Contains(err.Error(), "lớn hơn") {
		t.Fatalf("file dài hơn phải bị từ chối: %v", err)
	}
}

func TestBadSignatureRejected(t *testing.T) {
	r := newRelease(t, "1.2.0", []byte("x"))
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	f := r.serve(t)
	if _, err := f.Latest(context.Background(), []ed25519.PublicKey{other}); err == nil || !strings.Contains(err.Error(), "KHÔNG hợp lệ") {
		t.Fatalf("khoá khác phải bị từ chối: %v", err)
	}
	// Sửa manifest (ví dụ đổi SHA-256) sau khi ký.
	r.manifest = []byte(strings.Replace(string(r.manifest), "1.2.0", "9.9.9", 1))
	if _, err := f.Latest(context.Background(), []ed25519.PublicKey{r.pub}); err == nil {
		t.Fatal("manifest bị sửa phải bị từ chối")
	}
	r.sig = "rác"
	if _, err := f.Latest(context.Background(), []ed25519.PublicKey{r.pub}); err == nil {
		t.Fatal("chữ ký hỏng phải bị từ chối")
	}
	if _, err := Verify(r.manifest, []byte(r.sig), nil); err == nil {
		t.Fatal("không có khoá thì không được tin manifest")
	}
}

func TestKeysFromBuild(t *testing.T) {
	old := PublicKeys
	defer func() { PublicKeys = old }()
	PublicKeys = ""
	if k, err := Keys(); err != nil || len(k) != 0 {
		t.Fatal("chưa nhúng khoá thì danh sách rỗng")
	}
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	PublicKeys = base64.StdEncoding.EncodeToString(pub) + ", " + base64.StdEncoding.EncodeToString(pub)
	if k, err := Keys(); err != nil || len(k) != 2 {
		t.Fatalf("%v %v", k, err)
	}
	PublicKeys = "abc"
	if _, err := Keys(); err == nil {
		t.Fatal("khoá hỏng phải báo lỗi")
	}
}

func TestFetcherRejectsHTTP(t *testing.T) {
	if _, err := NewFetcher("http://releases.example", http.DefaultClient); err == nil {
		t.Fatal("http tới host thật phải bị từ chối")
	}
	if ManagedBy("/opt/homebrew/Cellar/lenvps/1.0/bin/lenvps") == "" || ManagedBy("/usr/local/bin/lenvps") != "" {
		t.Fatal("nhận diện Homebrew sai")
	}
}
