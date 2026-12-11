// Package fsperm kiểm quyền file chứa bí mật trước khi đọc.
package fsperm

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// ReadPrivate đọc file bí mật sau khi kiểm: là file thường (không phải symlink), thuộc người
// đang chạy, quyền không rộng hơn 0600. File đọc được bởi người khác thì token coi như đã lộ,
// nên từ chối thay vì lặng lẽ dùng tiếp.
func ReadPrivate(path string, limit int64) ([]byte, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if err := checkPrivate(path, st); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("file %s lớn bất thường", path)
	}
	return b, nil
}

func checkPrivate(path string, st fs.FileInfo) error {
	if st.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%s là symlink: từ chối đọc token qua symlink", path)
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("%s không phải file thường", path)
	}
	if err := checkMode(path, st); err != nil {
		return err
	}
	return nil
}

// WritePrivate ghi file quyền 0600 theo kiểu ghi file tạm rồi đổi tên, để không bao giờ có
// lúc file nằm đó với quyền rộng hay nội dung dở dang.
func WritePrivate(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
