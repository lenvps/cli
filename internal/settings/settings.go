// Package settings giữ cấu hình không bí mật của CLI: workspace mặc định cho từng máy chủ.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/lenvps/cli/internal/fsperm"
	"github.com/lenvps/cli/internal/paths"
	"github.com/lenvps/cli/internal/validate"
)

// FileName nằm trong thư mục cấu hình.
const FileName = "config.json"

// Host là cấu hình cho một máy chủ API.
type Host struct {
	WorkspaceID string `json:"workspace_id,omitempty"`
}

// Settings là nội dung config.json.
type Settings struct {
	Hosts map[string]Host `json:"hosts"`
}

// Load đọc config.json; chưa có thì trả cấu hình rỗng.
func Load(dir string) (*Settings, error) {
	s := &Settings{Hosts: map[string]Host{}}
	p := filepath.Join(dir, FileName)
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, fmt.Errorf("file %s hỏng: sửa hoặc xoá nó", p)
	}
	if s.Hosts == nil {
		s.Hosts = map[string]Host{}
	}
	for origin, h := range s.Hosts {
		if h.WorkspaceID != "" && !validate.UUID(h.WorkspaceID) {
			return nil, fmt.Errorf("file %s có workspace_id sai cho %s", p, origin)
		}
	}
	return s, nil
}

// Save ghi config.json (0600 cho kín, dù không có bí mật).
func (s *Settings) Save(dir string) error {
	if err := paths.EnsureDir(dir); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return fsperm.WritePrivate(filepath.Join(dir, FileName), b)
}
