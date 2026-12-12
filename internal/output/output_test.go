package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestTableAligned(t *testing.T) {
	var buf bytes.Buffer
	p := &Printer{Out: &buf}
	p.Table([]string{"TÊN", "VAI TRÒ", "ID"}, [][]string{
		{"Cá nhân", "owner", "1"},
		{"Cửa hàng An", "admin", "2"},
		// "Việt" viết kiểu NFD (chữ + dấu tổ hợp) vẫn phải thẳng cột.
		{"Việt", "member", "3"},
		{"日本", "member", "4"},
		{"\x1b[2Jxoá\rmàn", "member", "5"},
	})
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != 6 {
		t.Fatalf("%q", buf.String())
	}
	col := -1
	for _, l := range lines {
		// Cột VAI TRÒ phải bắt đầu ở cùng một cột hiển thị trên mọi dòng.
		idx := strings.Index(l, "  ")
		for idx >= 0 && idx+2 < len(l) && l[idx+2] == ' ' {
			idx++
		}
		c := Width(l[:idx+2])
		if col == -1 {
			col = c
		} else if c != col {
			t.Fatalf("lệch cột: %q bắt đầu ở %d, muốn %d\n%s", l, c, col, buf.String())
		}
	}
	if strings.ContainsAny(buf.String(), "\x1b\r") {
		t.Fatal("bảng còn ký tự điều khiển")
	}
}

func TestJSONEscapesC1AndBidi(t *testing.T) {
	var buf bytes.Buffer
	p := &Printer{Out: &buf, JSON: true}
	in := map[string]string{"name": "a\u009b2Jb\u202ec\x1bd"}
	if err := p.PrintJSON(in); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	if strings.ContainsRune(s, 0x9b) || strings.ContainsRune(s, 0x202e) || strings.ContainsRune(s, 0x1b) {
		t.Fatalf("JSON còn rune nguy hiểm: %q", s)
	}
	var back map[string]string
	if err := json.Unmarshal(buf.Bytes(), &back); err != nil || back["name"] != in["name"] {
		t.Fatalf("JSON phải giữ nguyên giá trị: %v %q", err, back["name"])
	}
}
