package termsafe

import "io"

// Writer lọc mọi thứ ghi qua nó (dùng cho log in dần).
type Writer struct {
	w io.Writer
	f *Filter
}

// NewWriter bọc w bằng bộ lọc ModeText.
func NewWriter(w io.Writer, keepSGR bool) *Writer {
	return &Writer{w: w, f: NewFilter(ModeText, keepSGR)}
}

func (w *Writer) Write(p []byte) (int, error) {
	if _, err := w.w.Write(w.f.Append(nil, p)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Close xả phần còn dở.
func (w *Writer) Close() error {
	_, err := w.w.Write(w.f.Flush(nil))
	return err
}
