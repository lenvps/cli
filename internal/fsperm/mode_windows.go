//go:build windows

package fsperm

import "io/fs"

// Trên Windows quyền nằm ở ACL, không ở bit 0600; file trong hồ sơ người dùng mặc định chỉ chủ
// tài khoản (và quản trị) đọc được. Kho khoá Windows Credential Manager luôn được ưu tiên.
func checkMode(string, fs.FileInfo) error { return nil }
