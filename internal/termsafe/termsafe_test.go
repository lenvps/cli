package termsafe

import (
	"bytes"
	"strings"
	"testing"
)

func TestLineStripsEscapeSequences(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"osc8 link ST", "\x1b]8;;https://evil.example\x1b\\bấm vào\x1b]8;;\x1b\\", "bấm vào"},
		{"osc8 link BEL", "\x1b]8;;https://evil.example\x07x\x1b]8;;\x07", "x"},
		{"osc52 clipboard", "\x1b]52;c;cm0gLXJmIH4=\x07sau", "sau"},
		{"osc0 title", "\x1b]0;tieu de gia\x1b\\ok", "ok"},
		{"csi clear screen", "\x1b[2J\x1b[Hxin chào", "xin chào"},
		{"csi cursor move", "a\x1b[1A\x1b[2Kb", "ab"},
		{"carriage return overwrite", "rm -rf /\rls", "rm -rf / ls"},
		{"newline and tab", "a\nb\tc", "a b c"},
		{"8-bit csi", "\u009b2Jx", "x"},
		{"8-bit osc", "\u009d0;title\u009cy", "y"},
		{"dcs", "\x1bPq#0;2;0;0;0\x1b\\z", "z"},
		{"apc", "\x1b_secret\x1b\\z", "z"},
		{"charset designation", "\x1b(0lqk\x1b(B", "lqk"},
		{"two-char esc", "\x1bcreset", "reset"},
		{"bidi override", "abc\u202edcba", "abcdcba"},
		{"zero width", "pay\u200bpal", "paypal"},
		{"bell and backspace", "a\x07b\x08c\x7f", "abc"},
		{"sgr dropped in line mode", "\x1b[31mđỏ\x1b[0m", "đỏ"},
		{"invalid utf8", "a\xffb", "a�b"},
		{"lone esc then text", "\x1b\x01x", "x"},
	}
	for _, c := range cases {
		if got := Line(c.in); got != c.want {
			t.Errorf("%s: Line(%q) = %q, muốn %q", c.name, c.in, got, c.want)
		}
	}
}

func TestTextKeepsOnlyColor(t *testing.T) {
	cases := []struct {
		name, in, want string
		color          bool
	}{
		{"sgr kept", "\x1b[31mlỗi\x1b[0m\n", "\x1b[31mlỗi\x1b[0m\n", true},
		{"sgr truecolor kept", "\x1b[38;2;255;0;0mx\x1b[m", "\x1b[38;2;255;0;0mx\x1b[m", true},
		{"sgr dropped when no color", "\x1b[31mlỗi\x1b[0m", "lỗi", false},
		{"private mode not color", "\x1b[?25lẩn con trỏ", "ẩn con trỏ", true},
		{"clear screen dropped", "\x1b[2J\x1b[3Jx", "x", true},
		{"osc8 dropped", "\x1b]8;;https://evil\x1b\\link\x1b]8;;\x1b\\", "link", true},
		{"osc52 dropped", "\x1b]52;c;AAAA\x07ok", "ok", true},
		{"cr becomes newline", "100%\rgiả mạo", "100%\ngiả mạo", true},
		{"crlf kept as one newline", "a\r\nb", "a\nb", true},
		{"trailing cr", "a\r", "a\n", true},
		{"tab kept", "a\tb", "a\tb", true},
		{"unterminated osc stops at newline", "\x1b]0;evil\ndòng sau", "\ndòng sau", true},
		{"8-bit csi sgr dropped", "\u009b31mx", "x", false},
	}
	for _, c := range cases {
		if got := Text(c.in, c.color); got != c.want {
			t.Errorf("%s: Text(%q) = %q, muốn %q", c.name, c.in, got, c.want)
		}
	}
}

func TestWriterAcrossChunks(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf, false)
	chunks := []string{"đầu \x1b]52;c;", "QUFB", "QUE=\x07giữa\r", "\nsau \xc3", "\xa9\x1b[", "2Jcuối"}
	for _, c := range chunks {
		if _, err := w.Write([]byte(c)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if want := "đầu giữa\nsau écuối"; buf.String() != want {
		t.Fatalf("got %q, muốn %q", buf.String(), want)
	}
}

func TestLongLineTruncated(t *testing.T) {
	in := strings.Repeat("a", MaxLineBytes+100) + "\nb"
	got := Text(in, false)
	lines := strings.Split(got, "\n")
	if len(lines) != 2 || lines[1] != "b" || !strings.HasSuffix(lines[0], "…") || len(lines[0]) != MaxLineBytes+len("…") {
		t.Fatalf("cắt dòng sai: %d byte, dòng 2 %q", len(lines[0]), lines[1])
	}
}

func TestNoEscapeByteSurvives(t *testing.T) {
	// Dù đầu vào lộn xộn thế nào, đầu ra không còn ESC hay C1 khi không giữ màu.
	in := "\x1b\x1b[\x1b]\x9b\x9d\x1bP\x1b[1;2;3\x00\x1b]8;;\x1b[31m\u009b\u009c"
	for _, mode := range []Mode{ModeLine, ModeText} {
		f := NewFilter(mode, false)
		out := string(f.Flush(f.Append(nil, []byte(in))))
		for _, r := range out {
			if r == 0x1b || (r >= 0x80 && r <= 0x9f) || r < 0x20 && r != '\n' && r != '\t' {
				t.Fatalf("mode %d: còn ký tự điều khiển %U trong %q", mode, r, out)
			}
		}
	}
}
