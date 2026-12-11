package output

import (
	"strings"
	"unicode"

	"github.com/lenvps/cli/internal/termsafe"
)

// maxCell: ô dài hơn bị cắt để bảng không vỡ (giá trị đầy đủ có trong --json).
const maxCell = 72

// Table in bảng thẳng hàng. Mọi ô được lọc escape và cắt ngắn.
func (p *Printer) Table(headers []string, rows [][]string) {
	cells := make([][]string, 0, len(rows)+1)
	cells = append(cells, headers)
	for _, r := range rows {
		clean := make([]string, len(r))
		for i, c := range r {
			clean[i] = clip(termsafe.Line(c), maxCell)
		}
		cells = append(cells, clean)
	}
	widths := make([]int, len(headers))
	for _, r := range cells {
		for i := 0; i < len(r) && i < len(widths); i++ {
			widths[i] = max(widths[i], Width(r[i]))
		}
	}
	var b strings.Builder
	for _, r := range cells {
		for i := 0; i < len(widths); i++ {
			c := ""
			if i < len(r) {
				c = r[i]
			}
			b.WriteString(c)
			if i < len(widths)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-Width(c)+2))
			}
		}
		p.Out.Write([]byte(strings.TrimRight(b.String(), " ") + "\n"))
		b.Reset()
	}
}

// Width là số cột terminal của s: dấu tổ hợp (tiếng Việt dạng NFD) rộng 0, chữ CJK và emoji rộng 2.
func Width(s string) int {
	w := 0
	for _, r := range s {
		w += runeWidth(r)
	}
	return w
}

func runeWidth(r rune) int {
	switch {
	case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
		return 0
	case wide(r):
		return 2
	}
	return 1
}

func wide(r rune) bool {
	return (r >= 0x1100 && r <= 0x115f) || (r >= 0x2e80 && r <= 0xa4cf) || (r >= 0xac00 && r <= 0xd7a3) ||
		(r >= 0xf900 && r <= 0xfaff) || (r >= 0xfe30 && r <= 0xfe4f) || (r >= 0xff00 && r <= 0xff60) ||
		(r >= 0xffe0 && r <= 0xffe6) || (r >= 0x1f300 && r <= 0x1f64f) || (r >= 0x1f900 && r <= 0x1f9ff) ||
		(r >= 0x20000 && r <= 0x3fffd)
}

// clip cắt s còn tối đa n cột, thêm "…".
func clip(s string, n int) string {
	if Width(s) <= n {
		return s
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := runeWidth(r)
		if w+rw > n-1 {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String() + "…"
}

// Dash thay chuỗi rỗng bằng "—" cho bảng dễ đọc.
func Dash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}
