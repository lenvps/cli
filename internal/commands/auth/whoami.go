package auth

import (
	"errors"
	"net/http"
	"time"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/output"
	"github.com/spf13/cobra"
)

func whoamiCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Xem tài khoản, workspace và hạn token đang dùng",
		RunE:  func(*cobra.Command, []string) error { return runWhoami(a) },
	}
}

type tokenInfo struct {
	Kind      string    `json:"kind"`
	Source    string    `json:"source"`
	ExpiresAt time.Time `json:"expires_at,omitzero"`
}

type whoamiResult struct {
	APIURL     string          `json:"api_url"`
	Token      tokenInfo       `json:"token"`
	User       *api.User       `json:"user,omitempty"`
	Workspaces []api.Workspace `json:"workspaces,omitempty"`
}

func runWhoami(a *app.App) error {
	c, err := a.Client()
	if err != nil {
		return err
	}
	cred, src := a.Credential()
	res := whoamiResult{APIURL: a.Origin(), Token: tokenInfo{Kind: cred.Kind(), Source: string(src), ExpiresAt: cred.ExpiresAt}}
	// Vẫn gọi /session với token project: 401 nghĩa là token hỏng, 403 nghĩa là token còn dùng
	// được nhưng không gắn với người dùng (docs/API.md mục 3).
	var s api.Session
	err = c.Get(a.Ctx, api.Path("session"), nil, &s)
	switch {
	case err == nil:
		res.User, res.Workspaces = &s.User, s.Workspaces
	case cred.Kind() == "project" && errors.Is(err, &api.Error{Status: http.StatusForbidden}):
	default:
		return err
	}
	return a.Output(res, func() { printWhoami(a, res, src.Label()) })
}

func printWhoami(a *app.App, res whoamiResult, srcLabel string) {
	if res.User != nil {
		a.P.Printf("Tài khoản: %s <%s>\n", output.S(res.User.Name), output.S(res.User.Email))
	} else {
		a.P.Printf("Tài khoản: không có. Đây là token project (CI), gắn với một project và một môi trường, không gắn với người dùng\n")
	}
	a.P.Printf("Máy chủ:   %s\n", res.APIURL)
	a.P.Printf("Token:     %s, lưu ở %s", map[string]string{"cli": "token CLI", "project": "token project"}[res.Token.Kind], srcLabel)
	if !res.Token.ExpiresAt.IsZero() {
		a.P.Printf(", hết hạn %s", res.Token.ExpiresAt.Local().Format("02/01/2006 15:04"))
	}
	a.P.Println()
	if len(res.Workspaces) == 0 {
		return
	}
	a.P.Println()
	rows := make([][]string, 0, len(res.Workspaces))
	for _, w := range res.Workspaces {
		rows = append(rows, []string{w.Name, w.Role, w.Status, w.ID})
	}
	a.P.Table([]string{"WORKSPACE", "VAI TRÒ", "TRẠNG THÁI", "ID"}, rows)
}
