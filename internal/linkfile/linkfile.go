// Package linkfile gắn một thư mục với project: file .lenvps/project.json chỉ chứa ID, không
// chứa bí mật, giống `railway link`.
package linkfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/lenvps/cli/internal/validate"
)

const (
	// DirName là thư mục chứa file link, được thêm vào .gitignore.
	DirName  = ".lenvps"
	FileName = "project.json"
	maxSize  = 64 << 10
)

// ErrNotLinked: không thư mục nào từ đây lên gốc có file link.
var ErrNotLinked = errors.New("thư mục này chưa gắn với project nào: chạy `lenvps link` hoặc thêm --project")

// Link là nội dung project.json.
type Link struct {
	WorkspaceID   string `json:"workspace_id"`
	ProjectID     string `json:"project_id"`
	EnvironmentID string `json:"environment_id"`
	ServiceID     string `json:"service_id,omitempty"`
}

// Validate: mọi ID phải là UUID, để file bị sửa tay không chèn được gì vào đường dẫn API.
func (l Link) Validate() error {
	for name, v := range map[string]string{"workspace_id": l.WorkspaceID, "project_id": l.ProjectID, "environment_id": l.EnvironmentID} {
		if !validate.UUID(v) {
			return fmt.Errorf("%s thiếu hoặc không phải UUID", name)
		}
	}
	if l.ServiceID != "" && !validate.UUID(l.ServiceID) {
		return errors.New("service_id không phải UUID")
	}
	return nil
}

// Path trả đường dẫn file link trong dir.
func Path(dir string) string { return filepath.Join(dir, DirName, FileName) }

// Find tìm file link từ start đi lên thư mục gốc. Trả link và thư mục chứa .lenvps.
func Find(start string) (Link, string, error) {
	dir := filepath.Clean(start)
	for {
		l, err := Read(dir)
		if err == nil {
			return l, dir, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return Link{}, dir, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return Link{}, "", ErrNotLinked
		}
		dir = parent
	}
}

// Read đọc file link của đúng thư mục dir.
func Read(dir string) (Link, error) {
	p := Path(dir)
	f, err := os.Open(p)
	if err != nil {
		return Link{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return Link{}, err
	}
	if len(b) > maxSize {
		return Link{}, fmt.Errorf("%s lớn bất thường", p)
	}
	var l Link
	if err := json.Unmarshal(b, &l); err != nil {
		return Link{}, fmt.Errorf("%s hỏng: chạy `lenvps link` lại", p)
	}
	if err := l.Validate(); err != nil {
		return Link{}, fmt.Errorf("%s sai: %v. Chạy `lenvps link` lại", p, err)
	}
	return l, nil
}

// Write ghi file link vào dir và thêm .lenvps/ vào .gitignore (nếu thư mục có .gitignore).
// Trả true khi đã sửa .gitignore.
func Write(dir string, l Link) (bool, error) {
	if err := l.Validate(); err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Join(dir, DirName), 0o755); err != nil {
		return false, err
	}
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return false, err
	}
	b = append(b, '\n')
	tmp := Path(dir) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return false, err
	}
	if err := os.Rename(tmp, Path(dir)); err != nil {
		os.Remove(tmp)
		return false, err
	}
	return ensureGitignore(dir)
}

// Remove xoá file link của dir, và thư mục .lenvps nếu nó trống.
func Remove(dir string) error {
	if err := os.Remove(Path(dir)); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(dir, DirName)) // chỉ xoá được khi trống
	return nil
}

// ensureGitignore thêm ".lenvps/" vào .gitignore có sẵn, nếu chưa có.
func ensureGitignore(dir string) (bool, error) {
	p := filepath.Join(dir, ".gitignore")
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		switch strings.TrimSpace(line) {
		case DirName, DirName + "/", "/" + DirName, "/" + DirName + "/":
			return false, nil
		}
	}
	var add bytes.Buffer
	if len(b) > 0 && !bytes.HasSuffix(b, []byte("\n")) {
		add.WriteByte('\n')
	}
	add.WriteString(DirName + "/\n")
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return false, err
	}
	defer f.Close()
	if _, err := f.Write(add.Bytes()); err != nil {
		return false, err
	}
	return true, nil
}
