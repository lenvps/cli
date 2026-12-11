package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"golang.org/x/term"
)

// ErrCanceled: người dùng trả lời không.
var ErrCanceled = errors.New("đã huỷ")

// stdinTTY cho biết stdin là terminal.
func (a *App) stdinTTY() (*os.File, bool) {
	f, ok := a.In.(*os.File)
	return f, ok && term.IsTerminal(int(f.Fd()))
}

// Interactive cho biết có hỏi người dùng được không.
func (a *App) Interactive() bool {
	_, ok := a.stdinTTY()
	return ok
}

// Confirm hỏi có/không cho việc nguy hiểm. --yes bỏ qua câu hỏi. Không có terminal mà không
// có --yes thì dừng, để script không vô tình xoá gì.
func (a *App) Confirm(question string) error {
	if a.Yes {
		return nil
	}
	if !a.Interactive() {
		return fmt.Errorf("%s — chạy không tương tác thì thêm --yes để xác nhận", question)
	}
	fmt.Fprint(a.Printer().Err, question+" [y/N] ")
	line, _ := bufio.NewReader(a.In).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes", "c", "có", "co":
		return nil
	}
	return ErrCanceled
}

// Choose cho người dùng chọn một mục theo số thứ tự (chỉ khi có terminal).
func (a *App) Choose(question string, options []string) (int, error) {
	if !a.Interactive() {
		return -1, fmt.Errorf("%s: chạy không tương tác thì truyền bằng cờ", question)
	}
	if len(options) == 0 {
		return -1, errors.New("không có lựa chọn nào")
	}
	for i, o := range options {
		fmt.Fprintf(a.Printer().Err, "  %d) %s\n", i+1, o)
	}
	fmt.Fprintf(a.Printer().Err, "%s [1-%d]: ", question, len(options))
	line, _ := bufio.NewReader(a.In).ReadString('\n')
	n, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || n < 1 || n > len(options) {
		return -1, errors.New("lựa chọn không hợp lệ")
	}
	return n - 1, nil
}

// ReadSecret đọc một giá trị bí mật: gõ trên terminal thì không hiện chữ; có pipe thì đọc hết
// stdin (bỏ một dấu xuống dòng cuối). Giá trị không bao giờ đi qua dòng lệnh hay lịch sử shell.
func (a *App) ReadSecret(prompt string, limit int) (string, error) {
	if f, ok := a.stdinTTY(); ok {
		fmt.Fprint(a.Printer().Err, prompt)
		b, err := a.readPassword(int(f.Fd()))
		fmt.Fprintln(a.Printer().Err)
		if err != nil {
			return "", err
		}
		if len(b) > limit {
			return "", fmt.Errorf("giá trị dài quá %d byte", limit)
		}
		return string(b), nil
	}
	b, err := io.ReadAll(io.LimitReader(a.In, int64(limit)+3))
	if err != nil {
		return "", err
	}
	s := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if len(s) > limit {
		return "", fmt.Errorf("giá trị dài quá %d byte", limit)
	}
	return s, nil
}

// readPassword đọc không hiện chữ; Ctrl-C thì trả lại chế độ terminal cũ rồi thoát ngay,
// không bắt người dùng bấm Enter và không để terminal kẹt ở chế độ tắt hiện chữ.
func (a *App) readPassword(fd int) ([]byte, error) {
	state, _ := term.GetState(fd)
	type result struct {
		b   []byte
		err error
	}
	ch := make(chan result, 1)
	go func() {
		b, err := term.ReadPassword(fd)
		ch <- result{b, err}
	}()
	select {
	case r := <-ch:
		return r.b, r.err
	case <-a.Ctx.Done():
		if state != nil {
			_ = term.Restore(fd, state)
		}
		return nil, a.Ctx.Err()
	}
}
