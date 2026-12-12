package logstream

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lenvps/cli/internal/api"
)

func render(t *testing.T, p *Printer, lines ...string) string {
	t.Helper()
	var buf bytes.Buffer
	p.W, p.Notify = &buf, func(string) {}
	var page api.LogPage
	for _, l := range lines {
		page.Lines = append(page.Lines, json.RawMessage(l))
	}
	if err := p.Page(page); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// Màu SGR chỉ giữ khi ra terminal, kèm mã trả màu cuối dòng; OSC 8, bidi, rộng 0 luôn bị bỏ.
func TestRuntimeKeepsColorOnlyOnTerminal(t *testing.T) {
	line := `{"ts":"2026-12-11T08:00:00Z","stream":"stdout","text":"\u001b[31mđỏ\u001b]8;;https://evil.example\u0007link\u001b]8;;\u0007 a\u200bb\u202e"}`
	got := render(t, &Printer{Kind: Runtime, Color: true}, line)
	if !strings.HasSuffix(got, " stdout \x1b[31mđỏlink ab\x1b[0m\n") || strings.Contains(got, "evil") {
		t.Fatalf("%q", got)
	}
	got = render(t, &Printer{Kind: Runtime}, line)
	if strings.Contains(got, "\x1b") || !strings.HasSuffix(got, " stdout đỏlink ab\n") {
		t.Fatalf("%q", got)
	}
}

func TestRuntimeCarriageReturnCannotOverwrite(t *testing.T) {
	got := render(t, &Printer{Kind: Runtime}, `{"ts":"2026-12-11T08:00:00Z","stream":"stdout","text":"100%\rgiả mạo","cut":true}`)
	if !strings.HasSuffix(got, " stdout 100%\ngiả mạo [dòng bị cắt]\n") {
		t.Fatalf("%q", got)
	}
}

func TestBuildAttemptAndLocalFilter(t *testing.T) {
	got := render(t, &Printer{Kind: Build, Match: "LỖI"},
		`{"ts":"2026-12-11T08:00:00Z","text":"bước 1","attempt":1}`,
		`{"ts":"2026-12-11T08:00:01Z","text":"\u001b[31mlỗi\u001b[0m mạng","attempt":2}`)
	if got != "[lần thử 2] lỗi mạng\n" {
		t.Fatalf("%q", got)
	}
	got = render(t, &Printer{Kind: Build, Match: "mạng", JSON: true},
		`{"ts":"2026-12-11T08:00:00Z","text":"bước 1","attempt":1}`,
		`{ "ts": "2026-12-11T08:00:01Z", "text": "lỗi mạng", "attempt": 2 }`)
	if got != `{"ts":"2026-12-11T08:00:01Z","text":"lỗi mạng","attempt":2}`+"\n" {
		t.Fatalf("%q", got)
	}
}

func TestHTTPDroppedAndDuration(t *testing.T) {
	got := render(t, &Printer{Kind: HTTP},
		`{"ts":"2026-12-11T08:00:00Z","dropped":50000}`,
		`{"ts":"2026-12-11T08:00:01Z","method":"DELETE","path":"/x","status":204,"duration_ms":2500,"client_ip":"203.0.113.x"}`)
	if !strings.Contains(got, " Đã bỏ 50000 dòng log vì vượt hạn mức\n") || !strings.HasSuffix(got, " DELETE  204    2.5s /x 203.0.113.x\n") {
		t.Fatalf("%q", got)
	}
}

func TestBadLineIsError(t *testing.T) {
	for _, p := range []*Printer{{Kind: Runtime}, {Kind: Runtime, JSON: true}, {Kind: HTTP}} {
		p.W, p.Notify = &bytes.Buffer{}, func(string) {}
		if err := p.Page(api.LogPage{Lines: []json.RawMessage{json.RawMessage(`"chuỗi"`)}}); err == nil {
			t.Errorf("%+v: dòng không phải object phải là lỗi", p)
		}
	}
}

func TestTruncatedNotedOnce(t *testing.T) {
	var notes []string
	p := &Printer{Kind: Build, W: &bytes.Buffer{}, Notify: func(s string) { notes = append(notes, s) }}
	for range 2 {
		if err := p.Page(api.LogPage{Truncated: true}); err != nil {
			t.Fatal(err)
		}
	}
	if len(notes) != 1 {
		t.Fatalf("%v", notes)
	}
}
