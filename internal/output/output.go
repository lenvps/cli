// Package output in kết quả ra terminal: JSON cho script, bảng thẳng hàng cho người đọc.
// Mọi chuỗi từ máy chủ đều qua termsafe trước khi tới terminal.
package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"github.com/lenvps/cli/internal/termsafe"
	"golang.org/x/term"
)

// Printer gom stdout, stderr và chế độ --json.
type Printer struct {
	Out    io.Writer
	Err    io.Writer
	JSON   bool
	OutTTY bool
	// Raw là stdout không qua bộ lọc, chỉ cho dữ liệu đã tự escape (JSON, giá trị đã Quote):
	// bộ lọc cắt dòng dài 16 KB sẽ làm hỏng JSON hay giá trị dài.
	Raw io.Writer
}

// New bọc stdout/stderr. Khi là terminal, mọi thứ in ra đi qua bộ lọc escape (lớp phòng thủ
// thứ hai, ngoài việc từng chuỗi từ máy chủ đã được lọc).
func New(stdout, stderr io.Writer, jsonMode bool) *Printer {
	p := &Printer{Out: stdout, Err: stderr, JSON: jsonMode, OutTTY: IsTerminal(stdout), Raw: stdout}
	if p.OutTTY {
		p.Out = termsafe.NewWriter(stdout, false)
	}
	if IsTerminal(stderr) {
		p.Err = termsafe.NewWriter(stderr, false)
	}
	return p
}

// IsTerminal cho biết w là terminal.
func IsTerminal(w any) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// S lọc một chuỗi một dòng từ máy chủ trước khi đưa vào Printf.
func S(s string) string { return termsafe.Line(s) }

// Printf in ra stdout.
func (p *Printer) Printf(format string, a ...any) { fmt.Fprintf(p.Out, format, a...) }

// Println in ra stdout.
func (p *Printer) Println(a ...any) { fmt.Fprintln(p.Out, a...) }

// Notef in thông báo phụ ra stderr, để stdout chỉ có kết quả (quan trọng khi --json).
func (p *Printer) Notef(format string, a ...any) { fmt.Fprintf(p.Err, format+"\n", a...) }

// Warnf in cảnh báo ra stderr.
func (p *Printer) Warnf(format string, a ...any) {
	fmt.Fprintf(p.Err, "Cảnh báo: "+format+"\n", a...)
}

// PrintJSON in v dạng JSON thụt lề. Ký tự điều khiển C1 và ký tự bidi trong chuỗi được viết
// lại dạng \uXXXX: JSON vẫn y nguyên nghĩa, nhưng terminal không còn hiểu chúng là lệnh.
func (p *Printer) PrintJSON(v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	w := p.Raw
	if w == nil {
		w = p.Out
	}
	_, err := w.Write(EscapeJSON(buf.Bytes()))
	return err
}

// EscapeJSON viết lại các rune nguy hiểm mà encoding/json để nguyên (C1, bidi, rộng 0).
func EscapeJSON(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if (r >= 0x80 && r <= 0x9f) || dangerousFormat(r) {
			out = fmt.Appendf(out, `\u%04x`, r)
		} else {
			out = append(out, b[:size]...)
		}
		b = b[size:]
	}
	return out
}

func dangerousFormat(r rune) bool {
	return r == 0x061c || (r >= 0x200b && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) ||
		(r >= 0x2060 && r <= 0x2064) || (r >= 0x2066 && r <= 0x2069) || r == 0xfeff
}
