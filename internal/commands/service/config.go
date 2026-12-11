package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/validate"
	"github.com/spf13/cobra"
)

// configFlags là các cờ cấu hình dùng chung cho `add` và `service set`.
type configFlags struct {
	name, rootDir, dockerfile, buildCmd, startCmd, migrationCmd, healthPath string
	port, cpu, memory                                                       int
	worker                                                                  bool
}

func (f *configFlags) register(cmd *cobra.Command) {
	fs := cmd.Flags()
	fs.StringVar(&f.name, "name", "", "Tên hiển thị")
	fs.StringVar(&f.rootDir, "root-dir", "", "Thư mục gốc trong repo, ví dụ /api")
	fs.StringVar(&f.dockerfile, "dockerfile", "", "Đường dẫn Dockerfile, tương đối với thư mục gốc")
	fs.StringVar(&f.buildCmd, "build-command", "", "Lệnh build (một dòng)")
	fs.StringVar(&f.startCmd, "start-command", "", `Lệnh chạy: "node server.js" hoặc dạng JSON '["node","server.js"]'`)
	fs.StringVar(&f.migrationCmd, "migration-command", "", "Lệnh migration chạy trước khi bật bản mới (cùng dạng --start-command)")
	fs.StringVar(&f.healthPath, "health-path", "", "Đường kiểm tra sức khoẻ, ví dụ /healthz")
	fs.IntVar(&f.port, "port", 0, "Cổng app lắng nghe trong container")
	fs.IntVar(&f.cpu, "cpu", 0, "CPU, đơn vị milli (500 = nửa nhân)")
	fs.IntVar(&f.memory, "memory", 0, "RAM, đơn vị MB")
	fs.BoolVar(&f.worker, "worker", false, "Service chạy nền, không nhận request HTTP")
}

// patch dựng phần cấu hình từ các cờ người dùng đã gõ (chỉ trường cần đổi), kiểm từng trường.
func (f *configFlags) patch(cmd *cobra.Command) (map[string]any, error) {
	changed := cmd.Flags().Changed
	out := map[string]any{}
	source, build, run := map[string]any{}, map[string]any{}, map[string]any{}
	if changed("name") {
		n, err := validate.DisplayName(f.name)
		if err != nil {
			return nil, cmdutil.Usagef("--name: %v", err)
		}
		out["name"] = n
	}
	if changed("root-dir") {
		if err := repoPath(f.rootDir, true); err != nil {
			return nil, cmdutil.Usagef("--root-dir: %v", err)
		}
		source["root_dir"] = f.rootDir
	}
	if changed("dockerfile") {
		if err := repoPath(f.dockerfile, false); err != nil {
			return nil, cmdutil.Usagef("--dockerfile: %v", err)
		}
		source["dockerfile"] = f.dockerfile
	}
	if changed("build-command") {
		if err := validate.SingleLine(f.buildCmd, 2000); err != nil {
			return nil, cmdutil.Usagef("--build-command %v", err)
		}
		build["command"] = f.buildCmd
	}
	for flag, key := range map[string]string{"start-command": "start_cmd", "migration-command": "migration_cmd"} {
		if !changed(flag) {
			continue
		}
		raw := f.startCmd
		if flag == "migration-command" {
			raw = f.migrationCmd
		}
		argv, err := ParseArgv(raw)
		if err != nil {
			return nil, cmdutil.Usagef("--%s: %v", flag, err)
		}
		run[key] = argv
	}
	if err := f.runNumbers(changed, run); err != nil {
		return nil, err
	}
	for k, m := range map[string]map[string]any{"source": source, "build": build, "run": run} {
		if len(m) > 0 {
			out[k] = m
		}
	}
	return out, nil
}

func (f *configFlags) runNumbers(changed func(string) bool, run map[string]any) error {
	if changed("health-path") {
		if err := validate.HealthPath(f.healthPath); err != nil {
			return cmdutil.Usagef("--health-path: %v", err)
		}
		run["health_path"] = f.healthPath
	}
	if changed("port") {
		if err := validate.Port(f.port); err != nil {
			return cmdutil.Usagef("--port: %v", err)
		}
		run["port"] = f.port
	}
	if changed("cpu") {
		if f.cpu < 1 || f.cpu > 64000 {
			return cmdutil.Usagef("--cpu phải từ 1 tới 64000 (milli)")
		}
		run["cpu_millis"] = f.cpu
	}
	if changed("memory") {
		if f.memory < 1 || f.memory > 1<<20 {
			return cmdutil.Usagef("--memory phải từ 1 tới 1048576 (MB)")
		}
		run["memory_mb"] = f.memory
	}
	if changed("worker") {
		run["worker"] = f.worker
	}
	return nil
}

// ParseArgv đọc lệnh dạng JSON (mảng chuỗi) hoặc chuỗi tách theo khoảng trắng. Lệnh được lưu
// dạng mảng đối số, không qua shell, nên đối số có dấu cách phải dùng dạng JSON.
func ParseArgv(s string) ([]string, error) {
	var argv []string
	if strings.HasPrefix(strings.TrimSpace(s), "[") {
		if err := json.Unmarshal([]byte(s), &argv); err != nil {
			return nil, errors.New("không đọc được mảng JSON")
		}
	} else {
		argv = strings.Fields(s)
	}
	if len(argv) > 64 {
		return nil, errors.New("tối đa 64 đối số")
	}
	total := 0
	for i, arg := range argv {
		if i == 0 && arg == "" {
			return nil, errors.New("chương trình không được trống")
		}
		if err := validate.SingleLine(arg, 1000); err != nil {
			return nil, fmt.Errorf("đối số %d %v", i+1, err)
		}
		total += len(arg)
	}
	if total > 4000 {
		return nil, errors.New("lệnh dài quá 4000 ký tự")
	}
	return argv, nil
}

// repoPath kiểm đường dẫn trong repo: không "..", không "\", chỉ ký tự an toàn.
func repoPath(s string, absolute bool) error {
	if len(s) > 200 || strings.Contains(s, "..") || strings.ContainsRune(s, '\\') {
		return errors.New("đường dẫn không hợp lệ (không được có .. hay \\)")
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._/-", r)) {
			return errors.New("đường dẫn chỉ gồm chữ, số và . _ - /")
		}
	}
	if absolute && !strings.HasPrefix(s, "/") {
		return errors.New("thư mục gốc phải bắt đầu bằng / (/ là gốc repo)")
	}
	if !absolute && (strings.HasPrefix(s, "/") || path.Clean(s) == ".") {
		return errors.New("đường dẫn phải tương đối")
	}
	return nil
}
