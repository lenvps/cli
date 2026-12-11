package credentials

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/lenvps/cli/internal/fsperm"
	"github.com/lenvps/cli/internal/paths"
)

// FileName là file dự phòng khi máy không có kho khoá.
const FileName = "credentials"

const maxFile = 1 << 20

type fileData struct {
	Version     int                   `json:"version"`
	Credentials map[string]Credential `json:"credentials"`
}

// FilePath trả đường dẫn file credentials.
func (s *Store) FilePath() string { return filepath.Join(s.Dir, FileName) }

func (s *Store) readFile() (fileData, error) {
	d := fileData{Version: 1, Credentials: map[string]Credential{}}
	b, err := fsperm.ReadPrivate(s.FilePath(), maxFile)
	if errors.Is(err, fs.ErrNotExist) {
		return d, nil
	}
	if err != nil {
		return d, err
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return d, fmt.Errorf("file %s hỏng: xoá nó rồi chạy `lenvps login`", s.FilePath())
	}
	if d.Credentials == nil {
		d.Credentials = map[string]Credential{}
	}
	return d, nil
}

func (s *Store) fromFile(origin string) (Credential, bool, error) {
	d, err := s.readFile()
	if err != nil {
		return Credential{}, false, err
	}
	c, ok := d.Credentials[origin]
	if !ok {
		return Credential{}, false, nil
	}
	if CheckFormat(c.Token, PrefixCLI) != nil {
		return Credential{}, false, fmt.Errorf("token trong %s sai định dạng: chạy `lenvps login`", s.FilePath())
	}
	return c, true, nil
}

func (s *Store) saveToFile(origin string, c Credential) error {
	if err := paths.EnsureDir(s.Dir); err != nil {
		return err
	}
	d, err := s.readFile()
	if err != nil {
		return err
	}
	d.Credentials[origin] = c
	return s.writeFile(d)
}

// removeFromFile bỏ token của origin. File có quyền rộng vẫn được sửa (ghi lại với 0600),
// vì xoá token là việc làm an toàn hơn.
func (s *Store) removeFromFile(origin string) error {
	b, err := os.ReadFile(s.FilePath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var d fileData
	if json.Unmarshal(b, &d) != nil {
		return os.Remove(s.FilePath())
	}
	if _, ok := d.Credentials[origin]; !ok {
		return nil
	}
	delete(d.Credentials, origin)
	if len(d.Credentials) == 0 {
		return os.Remove(s.FilePath())
	}
	return s.writeFile(d)
}

func (s *Store) writeFile(d fileData) error {
	d.Version = 1
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return fsperm.WritePrivate(s.FilePath(), b)
}
