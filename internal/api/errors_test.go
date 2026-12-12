package api

import "testing"

// API không còn ghép tên trường vào message (docs/API.md mục 1): CLI tự in trường, đúng một lần.
func TestErrorShowsFieldOnce(t *testing.T) {
	cases := []struct {
		e    Error
		want string
	}{
		{Error{Status: 400, Code: "invalid", Message: "Không được để trống", Field: "slug"}, "Không được để trống (trường slug)"},
		{Error{Status: 400, Code: "invalid", Message: "Dòng 3: PORT lấy từ cấu hình service", Field: "dotenv"},
			"Dòng 3: PORT lấy từ cấu hình service (trường dotenv)"},
		{Error{Status: 400, Code: "invalid", Field: "environment_id"}, "Máy chủ trả lỗi HTTP 400 (trường environment_id)"},
		{Error{Status: 409, Code: "conflict", Message: "Domain này đã được dùng"}, "Domain này đã được dùng"},
	}
	for _, c := range cases {
		if got := c.e.Error(); got != c.want {
			t.Errorf("%+v: %q, muốn %q", c.e, got, c.want)
		}
	}
}
