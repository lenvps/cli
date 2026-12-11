// Lệnh manifest sinh dist/manifest.json cho `lenvps upgrade` và (nếu có khoá) ký nó.
// Chạy trong CI phát hành: go run ./scripts/manifest -dist dist -version 0.2.0 -sign-key key.pem
// Khoá bí mật chỉ nằm trong CI, không bao giờ trong repo.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type file struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

func main() {
	dist := flag.String("dist", "dist", "thư mục chứa các file lenvps-<os>-<arch>")
	version := flag.String("version", "", "phiên bản, ví dụ 0.2.0")
	keyPath := flag.String("sign-key", "", "file PEM (PKCS#8) chứa khoá bí mật Ed25519")
	flag.Parse()
	if err := run(*dist, *version, *keyPath); err != nil {
		fmt.Fprintln(os.Stderr, "lỗi:", err)
		os.Exit(1)
	}
}

func run(dist, version, keyPath string) error {
	if version == "" || version == "dev" {
		return errors.New("thiếu -version")
	}
	paths, _ := filepath.Glob(filepath.Join(dist, "lenvps-*-*"))
	sort.Strings(paths)
	files := []file{}
	for _, p := range paths {
		f, err := describe(p)
		if err != nil {
			return err
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		return errors.New("không có file nào trong " + dist)
	}
	b, err := json.MarshalIndent(map[string]any{"version": version, "files": files}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dist, "manifest.json"), b, 0o644); err != nil {
		return err
	}
	if keyPath == "" {
		fmt.Println("đã ghi manifest.json (chưa ký)")
		return nil
	}
	return sign(b, keyPath, filepath.Join(dist, "manifest.json.sig"))
}

func describe(p string) (file, error) {
	name := filepath.Base(p)
	parts := strings.Split(strings.TrimSuffix(name, ".exe"), "-")
	if len(parts) != 3 {
		return file{}, fmt.Errorf("tên file lạ: %s", name)
	}
	f, err := os.Open(p)
	if err != nil {
		return file{}, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return file{}, err
	}
	return file{OS: parts[1], Arch: parts[2], Name: name, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

func sign(msg []byte, keyPath, out string) error {
	raw, err := os.ReadFile(keyPath)
	if err != nil {
		return err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return errors.New("khoá không phải PEM")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return err
	}
	priv, ok := k.(ed25519.PrivateKey)
	if !ok {
		return errors.New("khoá không phải Ed25519")
	}
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, msg))
	if err := os.WriteFile(out, []byte(sig+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Println("đã ký manifest.json; khoá công khai:", base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey)))
	return nil
}
