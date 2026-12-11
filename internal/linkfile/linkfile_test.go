package linkfile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	ws  = "11111111-1111-4111-8111-111111111111"
	pj  = "22222222-2222-4222-8222-222222222222"
	env = "33333333-3333-4333-8333-333333333333"
)

func TestWriteFindRemove(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte("node_modules"), 0o644)
	l := Link{WorkspaceID: ws, ProjectID: pj, EnvironmentID: env}
	added, err := Write(root, l)
	if err != nil || !added {
		t.Fatalf("%v %v", added, err)
	}
	gi, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if string(gi) != "node_modules\n.lenvps/\n" {
		t.Fatalf(".gitignore = %q", gi)
	}
	// Ghi lần hai không thêm dòng trùng.
	if added, _ := Write(root, l); added {
		t.Fatal("thêm .lenvps/ hai lần")
	}
	sub := filepath.Join(root, "a", "b")
	os.MkdirAll(sub, 0o755)
	got, dir, err := Find(sub)
	if err != nil || dir != root || got != l {
		t.Fatalf("Find từ thư mục con: %v %q %v", got, dir, err)
	}
	if err := Remove(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, DirName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(".lenvps trống phải bị xoá")
	}
	if _, _, err := Find(sub); !errors.Is(err, ErrNotLinked) {
		t.Fatalf("sau unlink: %v", err)
	}
}

func TestNoGitignoreNotCreated(t *testing.T) {
	root := t.TempDir()
	if added, err := Write(root, Link{WorkspaceID: ws, ProjectID: pj, EnvironmentID: env}); err != nil || added {
		t.Fatalf("%v %v", added, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".gitignore")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("không được tự tạo .gitignore")
	}
}

func TestTamperedFileRejected(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, DirName), 0o755)
	os.WriteFile(Path(root), []byte(`{"workspace_id":"`+ws+`","project_id":"../../workspaces","environment_id":"`+env+`"}`), 0o644)
	if _, _, err := Find(root); err == nil || !strings.Contains(err.Error(), "project_id") {
		t.Fatalf("ID không phải UUID phải bị từ chối: %v", err)
	}
}
