package logs

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/logstream"
	"github.com/lenvps/cli/internal/validate"
)

const (
	// maxAge: log giữ 30 ngày, API chỉ nhận since trong khoảng đó.
	maxAge = 30 * 24 * time.Hour
	// sinceSlack: máy chủ kiểm since bằng đồng hồ của nó, muộn hơn một chút; since sát mốc 30 ngày
	// được đẩy lên 1 phút để không bị từ chối oan.
	sinceSlack = time.Minute
)

// flags là các cờ của `lenvps logs`.
type flags struct {
	deployment          string
	build, deploy, http bool
	follow              bool
	since, filter       string
	status              string
}

// Tiền tố ID deployment như cột ID của `lenvps deployments` (ít nhất 8 ký tự), hoặc ID đầy đủ.
var deploymentRefRe = regexp.MustCompile(`^[0-9a-f]{8}[0-9a-f-]{0,28}$`)

var daysRe = regexp.MustCompile(`^[0-9]{1,2}d$`)

// opts là cờ đã kiểm.
type opts struct {
	kind   logstream.Kind
	since  time.Time
	filter string
	status string
}

// check kiểm mọi cờ trước khi gọi mạng (fail-fast).
func (f *flags) check(now time.Time) (opts, error) {
	o := opts{kind: logstream.Runtime, filter: f.filter}
	n := 0
	for _, k := range []struct {
		on   bool
		kind logstream.Kind
	}{{f.build, logstream.Build}, {f.deploy, logstream.Runtime}, {f.http, logstream.HTTP}} {
		if k.on {
			n++
			o.kind = k.kind
		}
	}
	if n > 1 {
		return o, cmdutil.Usagef("chỉ chọn một loại log: --build, --deploy hoặc --http")
	}
	if f.deployment != "" && !deploymentRefRe.MatchString(f.deployment) {
		return o, cmdutil.Usagef("--deployment phải là ID deployment, hoặc ít nhất 8 ký tự đầu của ID (xem `lenvps deployments`)")
	}
	if f.since != "" {
		if o.kind == logstream.Build {
			return o, cmdutil.Usagef("log build không nhận --since: log build luôn đọc từ đầu")
		}
		t, err := parseSince(f.since, now)
		if err != nil {
			return o, cmdutil.Usagef("--since: %v", err)
		}
		o.since = t
	}
	if err := validate.LogQuery(f.filter); err != nil {
		return o, cmdutil.Usagef("--filter: %v", err)
	}
	if f.status != "" {
		if o.kind != logstream.HTTP {
			return o, cmdutil.Usagef("--status chỉ dùng với --http")
		}
		o.status = strings.ToLower(f.status)
		if err := validate.HTTPStatusFilter(o.status); err != nil {
			return o, cmdutil.Usagef("--status: %v", err)
		}
	}
	return o, nil
}

// parseSince nhận khoảng lùi (30m, 2h, 7d) hoặc mốc RFC 3339, trong 30 ngày gần nhất.
func parseSince(s string, now time.Time) (time.Time, error) {
	var t time.Time
	switch {
	case daysRe.MatchString(s):
		days, _ := strconv.Atoi(strings.TrimSuffix(s, "d"))
		if days < 1 {
			return t, errors.New("khoảng lùi phải lớn hơn 0")
		}
		t = now.Add(-time.Duration(days) * 24 * time.Hour)
	case strings.ContainsAny(s, "T:"):
		var err error
		if t, err = time.Parse(time.RFC3339, s); err != nil {
			return t, errors.New("mốc thời gian phải theo RFC 3339, ví dụ 2026-12-01T08:00:00+07:00")
		}
		if t.After(now) {
			return t, errors.New("mốc thời gian nằm trong tương lai")
		}
	default:
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			return t, errors.New("phải là khoảng lùi như 30m, 2h, 7d, hoặc mốc RFC 3339")
		}
		t = now.Add(-d)
	}
	oldest := now.Add(-maxAge)
	if t.Before(oldest) {
		return t, errors.New("log chỉ giữ 30 ngày: chọn mốc trong 30 ngày gần nhất")
	}
	if t.Before(oldest.Add(sinceSlack)) {
		t = oldest.Add(sinceSlack)
	}
	return t, nil
}
