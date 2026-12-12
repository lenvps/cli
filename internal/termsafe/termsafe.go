// Package termsafe lọc chữ đến từ máy chủ (tên, commit, log) trước khi in ra terminal.
//
// Chữ đó do người khác viết: một chuỗi escape trong log có thể xoá màn hình, đổi tiêu đề cửa sổ,
// ghi vào clipboard (OSC 52), giả link (OSC 8) hay dùng \r để ghi đè dòng đang hiện. Bộ lọc bỏ
// trọn vẹn cả chuỗi escape (không chỉ byte ESC, để phần thân không lộ ra thành rác), mọi ký tự
// điều khiển C0/C1 và ký tự đảo chiều (bidi). Chỉ giữ màu SGR khi được yêu cầu (log in ra terminal).
package termsafe

import "unicode/utf8"

// Mode chọn cách đối xử với xuống dòng.
type Mode int

const (
	// ModeLine: trường một dòng (tên, hostname, commit message). \n, \r, \t thành dấu cách.
	ModeLine Mode = iota
	// ModeText: văn bản nhiều dòng (log). Giữ \n, \t; \r đứng riêng thành \n để không ghi đè dòng.
	ModeText
)

// MaxLineBytes: dòng log dài hơn bị cắt, như dashboard (docs/WEB-CLIENT.md mục 4.9).
const MaxLineBytes = 16 << 10

// maxSeqBytes: chuỗi escape dài bất thường bị bỏ để không nuốt mãi phần chữ phía sau.
const maxSeqBytes = 4096

type state int

const (
	stGround    state = iota
	stEsc             // vừa gặp ESC
	stEscInter        // ESC + byte trung gian (ví dụ ESC ( B)
	stCSI             // ESC [ … hoặc U+009B …
	stString          // OSC, DCS, SOS, PM, APC: chờ BEL hoặc ST
	stStringEsc       // trong chuỗi, vừa gặp ESC (có thể là ST = ESC \)
)

// Filter là bộ lọc có trạng thái, dùng được cho luồng chữ bị cắt thành nhiều đoạn.
type Filter struct {
	mode      Mode
	keepSGR   bool
	st        state
	seq       []byte // tham số CSI đang gom, để nhận ra SGR
	seqLen    int
	pendingCR bool
	lineLen   int
	truncated bool
	partial   []byte // byte UTF-8 chưa đủ của đoạn trước
	// dropZeroWidth: bỏ cả ký tự rộng 0 ở ModeText (dòng log, xem LogText).
	dropZeroWidth bool
}

// NewFilter tạo bộ lọc. keepSGR chỉ có tác dụng ở ModeText.
func NewFilter(mode Mode, keepSGR bool) *Filter {
	return &Filter{mode: mode, keepSGR: keepSGR && mode == ModeText}
}

// Line lọc một trường một dòng.
func Line(s string) string {
	f := NewFilter(ModeLine, false)
	return string(f.Flush(f.Append(nil, []byte(s))))
}

// Text lọc văn bản nhiều dòng; keepSGR giữ mã màu.
func Text(s string, keepSGR bool) string {
	f := NewFilter(ModeText, keepSGR)
	return string(f.Flush(f.Append(nil, []byte(s))))
}

// LogText lọc một dòng log như Text, bỏ thêm ký tự rộng 0: log không cần chúng, còn giữ lại thì
// chữ hiện ra khác chữ thật khi đọc, tìm hay chép.
func LogText(s string, keepSGR bool) string {
	f := NewFilter(ModeText, keepSGR)
	f.dropZeroWidth = true
	return string(f.Flush(f.Append(nil, []byte(s))))
}

// Append lọc p và nối kết quả vào dst.
func (f *Filter) Append(dst, p []byte) []byte {
	if len(f.partial) > 0 {
		p = append(f.partial, p...)
		f.partial = nil
	}
	for len(p) > 0 {
		if !utf8.FullRune(p) {
			f.partial = append([]byte(nil), p...)
			break
		}
		r, size := utf8.DecodeRune(p)
		p = p[size:]
		dst = f.rune(dst, r)
	}
	return dst
}

// Flush kết thúc luồng: chuỗi escape dở dang bị bỏ, byte UTF-8 thiếu thành U+FFFD.
func (f *Filter) Flush(dst []byte) []byte {
	if len(f.partial) > 0 {
		f.partial = nil
		dst = f.rune(dst, utf8.RuneError)
	}
	if f.pendingCR {
		f.pendingCR = false
		dst = f.newline(dst)
	}
	f.st, f.seq, f.seqLen = stGround, f.seq[:0], 0
	return dst
}

func (f *Filter) rune(dst []byte, r rune) []byte {
	switch f.st {
	case stEsc:
		return f.afterEsc(dst, r)
	case stEscInter:
		return f.inEscInter(dst, r)
	case stCSI:
		return f.inCSI(dst, r)
	case stString:
		return f.inString(dst, r)
	case stStringEsc:
		if r == '\\' {
			f.st = stGround
			return dst
		}
		// ESC trong chuỗi kết thúc chuỗi và mở một chuỗi escape mới.
		f.st = stEsc
		return f.afterEsc(dst, r)
	}
	return f.ground(dst, r)
}

func (f *Filter) ground(dst []byte, r rune) []byte {
	if f.pendingCR {
		f.pendingCR = false
		if r == '\n' {
			return f.newline(dst)
		}
		dst = f.newline(dst)
	}
	switch {
	case r == 0x1b:
		f.st = stEsc
		return dst
	case r == 0x9b: // CSI dạng 8 bit
		f.startCSI()
		return dst
	case r == 0x90 || r == 0x98 || r == 0x9d || r == 0x9e || r == 0x9f: // DCS, SOS, OSC, PM, APC
		f.startString()
		return dst
	case r == '\n':
		if f.mode == ModeLine {
			return f.emit(dst, ' ')
		}
		return f.newline(dst)
	case r == '\r':
		if f.mode == ModeLine {
			return f.emit(dst, ' ')
		}
		f.pendingCR = true
		return dst
	case r == '\t':
		if f.mode == ModeLine {
			return f.emit(dst, ' ')
		}
		return f.emit(dst, '\t')
	case r < 0x20 || (r >= 0x7f && r <= 0x9f):
		return dst // C0, DEL, C1 còn lại
	case f.hidden(r):
		return dst
	}
	return f.emit(dst, r)
}

func (f *Filter) afterEsc(dst []byte, r rune) []byte {
	switch {
	case r == '[':
		f.startCSI()
	case r == ']' || r == 'P' || r == 'X' || r == '^' || r == '_':
		f.startString()
	case r >= 0x20 && r <= 0x2f:
		f.st, f.seqLen = stEscInter, 1
	case r >= 0x30 && r <= 0x7e:
		f.st = stGround // chuỗi hai ký tự (ESC c, ESC 7…): bỏ
	default:
		// ESC lạc: bỏ ESC, xử lý ký tự này như chữ thường.
		f.st = stGround
		return f.ground(dst, r)
	}
	return dst
}

func (f *Filter) inEscInter(dst []byte, r rune) []byte {
	switch {
	case r >= 0x20 && r <= 0x2f && f.seqLen < maxSeqBytes:
		f.seqLen++
	case r >= 0x30 && r <= 0x7e:
		f.st = stGround
	default:
		f.st = stGround
		return f.ground(dst, r)
	}
	return dst
}

func (f *Filter) startCSI() {
	f.st, f.seq, f.seqLen = stCSI, f.seq[:0], 0
}

func (f *Filter) startString() {
	f.st, f.seqLen = stString, 0
}

func (f *Filter) inCSI(dst []byte, r rune) []byte {
	switch {
	case r >= 0x20 && r <= 0x3f: // tham số và byte trung gian
		f.seqLen++
		if f.seqLen > maxSeqBytes {
			f.st = stGround
			return dst
		}
		f.seq = append(f.seq, byte(r))
		return dst
	case r >= 0x40 && r <= 0x7e: // byte kết thúc
		f.st = stGround
		if r == 'm' && f.keepSGR && sgrParams(f.seq) {
			dst = append(dst, 0x1b, '[')
			dst = append(dst, f.seq...)
			return append(dst, 'm')
		}
		return dst
	}
	// Ký tự lạ giữa CSI: bỏ cả chuỗi, ký tự này xử lý như chữ thường.
	f.st = stGround
	return f.ground(dst, r)
}

func (f *Filter) inString(dst []byte, r rune) []byte {
	f.seqLen++
	switch {
	case r == 0x07 || r == 0x9c: // BEL hoặc ST 8 bit
		f.st = stGround
	case r == 0x1b:
		f.st = stStringEsc
	case r == '\n' || f.seqLen > maxSeqBytes:
		// Chuỗi không có kết thúc: dừng ở cuối dòng để không giấu mọi dòng phía sau.
		f.st = stGround
		if r == '\n' {
			return f.ground(dst, r)
		}
	}
	return dst
}

// sgrParams: SGR chỉ gồm số, ';' và ':' (màu 256 và màu RGB). Mọi thứ khác không phải màu.
func sgrParams(p []byte) bool {
	for _, b := range p {
		if (b < '0' || b > '9') && b != ';' && b != ':' {
			return false
		}
	}
	return true
}

func (f *Filter) newline(dst []byte) []byte {
	if f.truncated {
		dst = append(dst, "…"...)
	}
	f.lineLen, f.truncated = 0, false
	return append(dst, '\n')
}

func (f *Filter) emit(dst []byte, r rune) []byte {
	if f.mode == ModeText {
		if f.truncated {
			return dst
		}
		f.lineLen += utf8.RuneLen(r)
		if f.lineLen > MaxLineBytes {
			f.truncated = true
			return dst
		}
	}
	return utf8.AppendRune(dst, r)
}

// hidden: ký tự làm chữ hiện ra khác chữ thật. Trường một dòng (và dòng log) bỏ cả ký tự rộng 0.
func (f *Filter) hidden(r rune) bool {
	switch {
	case r == 0x061c, r == 0x200e, r == 0x200f, // ALM, LRM, RLM
		r >= 0x202a && r <= 0x202e, // LRE…RLO
		r >= 0x2066 && r <= 0x2069, // LRI…PDI
		r == 0x2028, r == 0x2029:   // tách dòng, tách đoạn Unicode
		return true
	case (f.mode == ModeLine || f.dropZeroWidth) && (r == 0x200b || r == 0x200c || r == 0x200d || r == 0xfeff || (r >= 0x2060 && r <= 0x2064)):
		return true
	}
	return false
}
