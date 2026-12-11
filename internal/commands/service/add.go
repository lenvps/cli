package service

import (
	"strings"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/commands/project"
	"github.com/lenvps/cli/internal/linkfile"
	"github.com/lenvps/cli/internal/output"
	"github.com/lenvps/cli/internal/validate"
	"github.com/spf13/cobra"
)

func addCmd(a *app.App) *cobra.Command {
	var repo, image, template, slug string
	var cf configFlags
	cmd := &cobra.Command{
		Use:   "add (--repo owner/tên | --image ảnh@sha256:…)",
		Short: "Thêm service từ repo GitHub hoặc từ image",
		Example: "  lenvps add --repo shop/api --root-dir /api --port 3000\n" +
			"  lenvps add --image ghcr.io/org/app:1.2@sha256:<64 hex> --slug app",
		RunE: func(c *cobra.Command, _ []string) error {
			if template != "" {
				return cmdutil.Usagef("--template chưa hỗ trợ: API mẫu chưa có trong docs/API.md")
			}
			if (repo == "") == (image == "") {
				return cmdutil.Usagef("chọn đúng một nguồn: --repo owner/tên hoặc --image ảnh@sha256:…")
			}
			body, err := addBody(c, &cf, repo, image, slug)
			if err != nil {
				return err
			}
			return runAdd(a, body)
		},
	}
	cmd.Flags().StringVar(&repo, "repo", "", "Repo GitHub dạng owner/tên (GitHub App của LenVPS phải được cài cho repo)")
	cmd.Flags().StringVar(&image, "image", "", "Image ghim digest, ví dụ ghcr.io/org/app:1.2@sha256:…")
	cmd.Flags().StringVar(&template, "template", "", "Mẫu dựng sẵn (chưa hỗ trợ)")
	cmd.Flags().StringVar(&slug, "slug", "", "Slug của service (mặc định lấy từ tên repo hay image)")
	cf.register(cmd)
	a.AddTargetFlags(cmd, app.FlagProject)
	return cmd
}

// addBody dựng ServiceInput: nguồn, slug, rồi các cờ cấu hình.
func addBody(c *cobra.Command, cf *configFlags, repo, image, slug string) (map[string]any, error) {
	body, err := cf.patch(c)
	if err != nil {
		return nil, err
	}
	source, _ := body["source"].(map[string]any)
	if source == nil {
		source = map[string]any{}
	}
	if repo != "" {
		if err := validate.Repo(repo); err != nil {
			return nil, cmdutil.Usagef("--repo: %v", err)
		}
		source["kind"], source["repo"] = "github", repo
		_, name, _ := strings.Cut(repo, "/")
		slug = defaultSlug(slug, name)
	} else {
		if err := validate.ImageRef(image); err != nil {
			return nil, cmdutil.Usagef("--image: %v", err)
		}
		source["kind"], source["image"] = "image", image
		slug = defaultSlug(slug, imageName(image))
	}
	if err := validate.Slug(slug); err != nil {
		return nil, cmdutil.Usagef("%v; đặt bằng --slug", err)
	}
	body["source"], body["slug"] = source, slug
	if _, ok := body["name"]; !ok {
		body["name"] = slug
	}
	return body, nil
}

func defaultSlug(slug, from string) string {
	if slug != "" {
		return slug
	}
	return project.Slugify(from)
}

// imageName: phần tên cuối của image, bỏ registry, tag và digest.
func imageName(ref string) string {
	ref, _, _ = strings.Cut(ref, "@")
	if i := strings.LastIndex(ref, "/"); i >= 0 {
		ref = ref[i+1:]
	}
	ref, _, _ = strings.Cut(ref, ":")
	return ref
}

func runAdd(a *app.App, body map[string]any) error {
	t, err := a.Resolve(false)
	if err != nil {
		return err
	}
	c, _ := a.Client()
	var s api.Service
	if err := c.Post(a.Ctx, api.Path("projects", t.ProjectID, "services"), body, &s); err != nil {
		return err
	}
	// Thư mục đã link mà chưa chọn service thì chọn luôn service vừa tạo.
	selected := false
	if link, dir, err := a.Link(); err == nil && link.ProjectID == t.ProjectID && link.ServiceID == "" && cmdutil.CheckID(s.ID) == nil {
		link.ServiceID = s.ID
		_, err := linkfile.Write(dir, link)
		selected = err == nil
	}
	return a.Output(s, func() {
		a.P.Printf("Đã thêm service %s.\n", output.S(s.Slug))
		if selected {
			a.P.Println("Đã chọn làm service mặc định của thư mục này.")
		}
		a.P.Println("Tiếp theo: đặt biến (lenvps variables set KEY) rồi deploy (lenvps deploy).")
	})
}
