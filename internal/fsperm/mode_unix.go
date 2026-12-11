//go:build !windows

package fsperm

import (
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

func checkMode(path string, st fs.FileInfo) error {
	if perm := st.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Errorf("file %s có quyền %04o, rộng hơn 0600 nên người khác trên máy có thể đã đọc token. Chạy `chmod 600 %s` (và nên thu hồi token cũ trên web) rồi thử lại", path, perm, path)
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok && int(sys.Uid) != os.Getuid() {
		return fmt.Errorf("file %s không thuộc tài khoản đang chạy: từ chối đọc", path)
	}
	return nil
}
