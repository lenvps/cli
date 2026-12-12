package api

import (
	"encoding/json"
	"time"
)

// LogPage: một trang log (docs/API.md mục 9, Log). Dòng giữ nguyên JSON máy chủ trả, để --json in
// đúng như vậy và mỗi loại log tự giải mã dạng dòng của mình.
type LogPage struct {
	Lines      []json.RawMessage `json:"lines"`
	NextCursor string            `json:"next_cursor"`
	PrevCursor string            `json:"prev_cursor"`
	Done       bool              `json:"done"`
	Partial    bool              `json:"partial"`
	Truncated  bool              `json:"truncated"`
}

// BuildLogLine: một dòng log build.
type BuildLogLine struct {
	TS      time.Time `json:"ts"`
	Text    string    `json:"text"`
	Attempt int       `json:"attempt"`
}

// RuntimeLogLine: dòng log chạy, sự kiện của container (Event) hoặc báo dòng bị bỏ (Dropped).
type RuntimeLogLine struct {
	TS       time.Time `json:"ts"`
	Stream   string    `json:"stream"`
	Text     string    `json:"text"`
	Cut      bool      `json:"cut"`
	Event    *string   `json:"event"`
	ExitCode *int      `json:"exit_code"`
	Dropped  *int64    `json:"dropped"`
}

// HTTPLogLine: một request proxy nhận, hoặc báo dòng bị bỏ (Dropped).
type HTTPLogLine struct {
	TS         time.Time `json:"ts"`
	Method     string    `json:"method"`
	Host       string    `json:"host"`
	Path       string    `json:"path"`
	Status     int       `json:"status"`
	DurationMS int64     `json:"duration_ms"`
	ClientIP   string    `json:"client_ip"`
	Dropped    *int64    `json:"dropped"`
}
