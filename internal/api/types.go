package api

import "time"

// Các kiểu dữ liệu theo docs/API.md. Trường lạ trong phản hồi được bỏ qua để CLI cũ vẫn chạy
// khi API thêm trường.

// List là dạng chung của danh sách: { items, next_cursor }.
type List[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

type User struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

// Session: GET /api/v1/session. Cố ý không có csrf_token: CLI không cần và không được in ra.
type Session struct {
	User             User        `json:"user"`
	ReauthValidUntil *time.Time  `json:"reauth_valid_until"`
	Workspaces       []Workspace `json:"workspaces"`
}

type Workspace struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at,omitzero"`
}

type Project struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Code        string    `json:"code"`
	CreatedAt   time.Time `json:"created_at,omitzero"`
}

type Environment struct {
	ID           string `json:"id"`
	ProjectID    string `json:"project_id"`
	Slug         string `json:"slug"`
	Branch       string `json:"branch"`
	IsProduction bool   `json:"is_production"`
}

type ServiceSource struct {
	Kind           string `json:"kind"`
	Repo           string `json:"repo,omitempty"`
	RepoID         int64  `json:"repo_id,omitempty"`
	InstallationID int64  `json:"installation_id,omitempty"`
	RootDir        string `json:"root_dir,omitempty"`
	Dockerfile     string `json:"dockerfile,omitempty"`
	Image          string `json:"image,omitempty"`
}

type ServiceBuild struct {
	Command string   `json:"command,omitempty"`
	Args    []string `json:"args,omitempty"`
}

type ServiceRun struct {
	StartCmd     []string `json:"start_cmd,omitempty"`
	MigrationCmd []string `json:"migration_cmd,omitempty"`
	Port         int      `json:"port,omitempty"`
	HealthPath   string   `json:"health_path,omitempty"`
	Worker       bool     `json:"worker"`
	CPUMillis    int      `json:"cpu_millis,omitempty"`
	MemoryMB     int      `json:"memory_mb,omitempty"`
}

type Volume struct {
	Name      string `json:"name"`
	MountPath string `json:"mount_path"`
	SizeGB    int    `json:"size_gb"`
}

type Service struct {
	ID          string        `json:"id"`
	ProjectID   string        `json:"project_id"`
	WorkspaceID string        `json:"workspace_id"`
	Slug        string        `json:"slug"`
	Name        string        `json:"name"`
	Source      ServiceSource `json:"source"`
	Build       ServiceBuild  `json:"build"`
	Run         ServiceRun    `json:"run"`
	Volumes     []Volume      `json:"volumes,omitempty"`
	CreatedAt   time.Time     `json:"created_at,omitzero"`
	UpdatedAt   time.Time     `json:"updated_at,omitzero"`
}

// Variable: danh sách biến không bao giờ có giá trị.
type Variable struct {
	Key       string    `json:"key"`
	UpdatedAt time.Time `json:"updated_at,omitzero"`
	UpdatedBy string    `json:"updated_by,omitempty"`
}

type DNSRecord struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

type Certificate struct {
	Status   string    `json:"status"`
	NotAfter time.Time `json:"not_after,omitzero"`
}

type Domain struct {
	ID          string       `json:"id"`
	Hostname    string       `json:"hostname"`
	Kind        string       `json:"kind"`
	Status      string       `json:"status"`
	DNS         []DNSRecord  `json:"dns,omitempty"`
	Certificate *Certificate `json:"certificate,omitempty"`
}

type TCP struct {
	Enabled bool   `json:"enabled"`
	Host    string `json:"host,omitempty"`
	Port    int    `json:"port,omitempty"`
}

type Deployment struct {
	ID            string     `json:"id"`
	ServiceID     string     `json:"service_id"`
	EnvironmentID string     `json:"environment_id"`
	Status        string     `json:"status"`
	Commit        string     `json:"commit"`
	Trigger       string     `json:"trigger"`
	CreatedBy     string     `json:"created_by,omitempty"`
	CreatedAt     time.Time  `json:"created_at,omitzero"`
	FinishedAt    *time.Time `json:"finished_at"`
}

// Trạng thái deployment đã kết thúc (không đổi nữa).
var finalStatus = map[string]bool{"active": true, "failed": true, "canceled": true, "superseded": true}

// Finished cho biết deployment đã dừng ở trạng thái cuối.
func (d Deployment) Finished() bool { return finalStatus[d.Status] }

// Running: đang chờ hoặc đang chạy, còn huỷ được.
func (d Deployment) Running() bool {
	return d.Status == "queued" || d.Status == "building" || d.Status == "deploying"
}

// DeviceCode: POST /api/v1/cli/device. device_code là bí mật, không in ra.
type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// DeviceToken: POST /api/v1/cli/token khi đã được cho phép. ID có thể chưa có trong API.
type DeviceToken struct {
	Token     string    `json:"token"`
	ID        string    `json:"id,omitempty"`
	ExpiresAt time.Time `json:"expires_at,omitzero"`
}

// CLIToken: một dòng của GET /api/v1/me/tokens. Current đánh dấu token đang gọi.
type CLIToken struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at,omitzero"`
	LastUsedAt *time.Time `json:"last_used_at"`
	ExpiresAt  time.Time  `json:"expires_at,omitzero"`
	Current    bool       `json:"current"`
}
