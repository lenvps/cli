package termsafe

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// Mã của CLI không chứa ký tự ẩn viết thẳng (bidi, zero-width, ngắt dòng Unicode, ký tự điều khiển):
// người review thấy một đằng, máy chạy một nẻo (kiểu Trojan Source). Dữ liệu test cần các ký tự này
// thì viết dạng escape, ví dụ "\u202e".
func TestNoHiddenCharactersInSource(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	exts := map[string]bool{".go": true, ".sh": true, ".yml": true, ".yaml": true, ".mk": true}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !exts[filepath.Ext(p)] && d.Name() != "Makefile" {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		line := 1
		for i, w := 0, 0; i < len(b); i += w {
			var r rune
			r, w = utf8.DecodeRune(b[i:])
			if r == '\n' {
				line++
			}
			hidden := r != '\t' && r != '\n' &&
				(unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Co, unicode.Cs) ||
					r == utf8.RuneError && w == 1) // byte UTF-8 hỏng; U+FFFD viết đúng thì hiện ra được
			if hidden {
				rel, _ := filepath.Rel(root, p)
				t.Errorf("%s:%d: ký tự ẩn U+%04X viết thẳng trong mã; dùng dạng escape", filepath.ToSlash(rel), line, r)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
