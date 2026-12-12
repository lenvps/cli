package logstream

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/output"
	"github.com/lenvps/cli/internal/termsafe"
)

// tsLayout: log chạy, log mạng có thể trải 30 ngày nên có cả ngày.
const tsLayout = "02/01 15:04:05"

// sgrReset trả màu về mặc định sau text có màu, để màu không lan sang dòng sau.
const sgrReset = "\x1b[0m"

var errBadLine = errors.New("máy chủ trả dòng log không đúng dạng")

// Printer in từng trang log ra W: chữ đã lọc cho người đọc, hoặc NDJSON khi JSON.
type Printer struct {
	W    io.Writer
	Kind Kind
	// JSON: mỗi dòng log một object JSON, đúng như máy chủ trả.
	JSON bool
	// Color giữ màu SGR của log; chỉ bật khi W là terminal.
	Color bool
	// Match: chỉ in dòng log build chứa chuỗi này (API không lọc log build, xem docs/API.md mục 9).
	Match  string
	Notify func(string)
	noted  bool
}

// Page in một trang.
func (p *Printer) Page(page api.LogPage) error {
	if page.Truncated && !p.noted {
		p.noted = true
		p.Notify("Lưu ý: máy chủ đã bỏ bớt log trong khoảng này vì chạm hạn mức lưu.")
	}
	var b bytes.Buffer
	for _, raw := range page.Lines {
		if err := p.line(&b, raw); err != nil {
			return err
		}
	}
	_, err := p.W.Write(b.Bytes())
	return err
}

func (p *Printer) line(b *bytes.Buffer, raw json.RawMessage) error {
	if p.JSON {
		return p.jsonLine(b, raw)
	}
	var s string
	var err error
	switch p.Kind {
	case Build:
		s, err = p.build(raw)
	case Runtime:
		s, err = p.runtime(raw)
	default:
		s, err = p.http(raw)
	}
	if err != nil || s == "" {
		return err
	}
	b.WriteString(s)
	b.WriteByte('\n')
	return nil
}

// jsonLine in nguyên object máy chủ trả trên một dòng. Không qua termsafe (JSON phải giữ nguyên
// nghĩa); ký tự C1, bidi, rộng 0 được viết lại dạng \uXXXX như mọi đầu ra --json của CLI.
func (p *Printer) jsonLine(b *bytes.Buffer, raw json.RawMessage) error {
	var c bytes.Buffer
	if err := json.Compact(&c, raw); err != nil || c.Len() == 0 || c.Bytes()[0] != '{' {
		return errBadLine
	}
	if p.Match != "" {
		var l api.BuildLogLine
		if err := json.Unmarshal(raw, &l); err != nil {
			return errBadLine
		}
		if !p.matches(l.Text) {
			return nil
		}
	}
	b.Write(output.EscapeJSON(c.Bytes()))
	b.WriteByte('\n')
	return nil
}

func (p *Printer) build(raw json.RawMessage) (string, error) {
	var l api.BuildLogLine
	if err := json.Unmarshal(raw, &l); err != nil {
		return "", errBadLine
	}
	if !p.matches(l.Text) {
		return "", nil
	}
	if l.Attempt > 1 {
		return fmt.Sprintf("[lần thử %d] %s", l.Attempt, p.text(l.Text)), nil
	}
	return p.text(l.Text), nil
}

func (p *Printer) runtime(raw json.RawMessage) (string, error) {
	var l api.RuntimeLogLine
	if err := json.Unmarshal(raw, &l); err != nil {
		return "", errBadLine
	}
	ts := stamp(l.TS)
	switch {
	case l.Dropped != nil:
		return ts + " " + dropped(*l.Dropped), nil
	case l.Event != nil:
		return ts + " " + event(*l.Event, l.ExitCode), nil
	}
	s := fmt.Sprintf("%s %-6s %s", ts, termsafe.Line(l.Stream), p.text(l.Text))
	if l.Cut {
		s += " [dòng bị cắt]"
	}
	return s, nil
}

// http: giờ, method, mã, thời gian, path, IP. Mọi trường do người ngoài gửi lên nên chỉ là một dòng chữ.
func (p *Printer) http(raw json.RawMessage) (string, error) {
	var l api.HTTPLogLine
	if err := json.Unmarshal(raw, &l); err != nil {
		return "", errBadLine
	}
	ts := stamp(l.TS)
	if l.Dropped != nil {
		return ts + " " + dropped(*l.Dropped), nil
	}
	return fmt.Sprintf("%s %-7s %3d %7s %s %s", ts, termsafe.Line(l.Method), l.Status, duration(l.DurationMS),
		termsafe.Line(l.Path), termsafe.Line(l.ClientIP)), nil
}

// text lọc chữ log: bỏ mọi escape trừ màu SGR (chỉ khi Color), bỏ bidi và ký tự rộng 0; \r đứng
// riêng thành xuống dòng để không ghi đè dòng đang hiện.
func (p *Printer) text(s string) string {
	out := strings.TrimRight(termsafe.LogText(s, p.Color), "\n")
	if p.Color && strings.Contains(out, "\x1b[") {
		out += sgrReset
	}
	return out
}

// matches so chuỗi con không phân biệt hoa thường trên chữ đã bỏ mã màu.
func (p *Printer) matches(text string) bool {
	return p.Match == "" || strings.Contains(strings.ToLower(termsafe.LogText(text, false)), strings.ToLower(p.Match))
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return "--/-- --:--:--"
	}
	return t.Local().Format(tsLayout)
}

func dropped(n int64) string {
	if n < 0 {
		return "Có thể đã mất một số dòng log, không rõ bao nhiêu"
	}
	return fmt.Sprintf("Đã bỏ %d dòng log vì vượt hạn mức", n)
}

// event: nhãn tiếng Việt cho sự kiện của container.
func event(name string, exitCode *int) string {
	code := ""
	if exitCode != nil {
		code = fmt.Sprintf(" (mã thoát %d)", *exitCode)
	}
	switch name {
	case "start":
		return "Container đã khởi động"
	case "die":
		return "Container đã dừng" + code
	case "oom":
		return "Container bị dừng vì hết bộ nhớ (OOM)" + code
	}
	return "Sự kiện container: " + termsafe.Line(name) + code
}

func duration(ms int64) string {
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	return fmt.Sprintf("%.1fs", float64(ms)/1000)
}
