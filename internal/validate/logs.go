package validate

import (
	"errors"
	"fmt"
	"regexp"
	"unicode"
)

// MaxLogQuery: chuỗi tìm trong log tối đa 100 ký tự (docs/API.md mục 9, Log).
const MaxLogQuery = 100

// maxLogQueryRaw chặn chuỗi quá dài trước khi đếm, như máy chủ.
const maxLogQueryRaw = 4 << 10

// LogQuery kiểm chuỗi tìm trong log: một dòng, không ký tự điều khiển hay ký tự ẩn, tối đa
// MaxLogQuery ký tự. Máy chủ chuẩn hoá NFC rồi mới đếm; CLI không mang bảng chuẩn hoá nên không đếm
// dấu kết hợp, để chuỗi gõ dạng tách dấu không bị chặn oan. Máy chủ vẫn kiểm lần cuối.
func LogQuery(s string) error {
	if err := SingleLine(s, maxLogQueryRaw); err != nil {
		return err
	}
	n := 0
	for _, r := range s {
		if !unicode.Is(unicode.Mn, r) {
			n++
		}
	}
	if n > MaxLogQuery {
		return fmt.Errorf("dài quá %d ký tự", MaxLogQuery)
	}
	return nil
}

// "4xx" là cả nhóm, "404" là đúng một mã; chỉ chữ x thường.
var httpStatusRe = regexp.MustCompile(`^[1-5](?:xx|[0-9]{2})$`)

// HTTPStatusFilter kiểm bộ lọc mã trạng thái của log mạng.
func HTTPStatusFilter(s string) error {
	if !httpStatusRe.MatchString(s) {
		return errors.New("phải là 1xx tới 5xx, hoặc một mã từ 100 tới 599")
	}
	return nil
}
