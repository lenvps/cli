package variable

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/lenvps/cli/internal/api"
	"github.com/lenvps/cli/internal/app"
	"github.com/lenvps/cli/internal/cmdutil"
	"github.com/lenvps/cli/internal/validate"
	"github.com/spf13/cobra"
)

func setCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "set KEY | KEY=VALUE…",
		Short: "Đặt biến; giá trị bí mật đọc từ stdin để không vào lịch sử shell",
		Long: "Đặt biến cho service ở môi trường đang chọn.\n\n" +
			"`variables set KEY` đọc giá trị từ stdin: gõ trên terminal thì chữ không hiện; hoặc dùng pipe.\n" +
			"`variables set KEY=VALUE` chỉ nên dùng cho giá trị không bí mật: dòng lệnh nằm lại trong lịch sử shell và danh sách tiến trình.",
		Example: "  lenvps variables set DATABASE_URL            # gõ giá trị, không hiện\n" +
			"  printf %s \"$SECRET\" | lenvps variables set API_KEY\n" +
			"  lenvps variables set NODE_ENV=production LOG_LEVEL=info",
		Args: cmdutil.MinArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			// Kiểm đăng nhập và đối tượng trước khi bắt người dùng gõ bí mật.
			stdinMode := len(args) == 1 && !strings.Contains(args[0], "=")
			if stdinMode {
				if err := validate.EnvKey(args[0]); err != nil {
					return cmdutil.Usagef("%v", err)
				}
			}
			var pairs []pair
			var err error
			if !stdinMode {
				if pairs, err = parsePairs(a, args); err != nil {
					return err
				}
			}
			t, err := a.Resolve(true)
			if err != nil {
				return err
			}
			if stdinMode {
				p, err := readPair(a, args[0])
				if err != nil {
					return err
				}
				pairs = []pair{p}
			}
			return runSet(a, t, pairs)
		},
	}
}

type pair struct{ key, value string }

// readPair đọc giá trị của key từ stdin (không hiện khi gõ trên terminal).
func readPair(a *app.App, key string) (pair, error) {
	v, err := a.ReadSecret(fmt.Sprintf("Giá trị của %s (không hiện khi gõ): ", key), validate.MaxEnvValue)
	if err != nil {
		return pair{}, err
	}
	if v == "" {
		return pair{}, errors.New("giá trị rỗng: không đặt (đưa giá trị vào stdin, ví dụ printf %s \"$GIA_TRI\" | lenvps variables set " + key + ")")
	}
	if err := validate.EnvValue(v); err != nil {
		return pair{}, cmdutil.Usagef("%s: %v", key, err)
	}
	return pair{key, v}, nil
}

// parsePairs kiểm mọi KEY=VALUE trước khi gọi API, để không đặt được một nửa.
func parsePairs(a *app.App, args []string) ([]pair, error) {
	pairs := make([]pair, 0, len(args))
	// Lỗi không lặp lại đối số: người dùng có thể đã gõ nhầm bí mật vào đó.
	for i, arg := range args {
		k, v, ok := strings.Cut(arg, "=")
		if !ok {
			return nil, cmdutil.Usagef("đối số thứ %d thiếu dấu =; đọc giá trị từ stdin chỉ dùng cho một biến mỗi lần", i+1)
		}
		if err := validate.EnvKey(k); err != nil {
			return nil, cmdutil.Usagef("đối số thứ %d: %v", i+1, err)
		}
		if err := validate.EnvValue(v); err != nil {
			return nil, cmdutil.Usagef("%s: %v", k, err)
		}
		pairs = append(pairs, pair{k, v})
	}
	a.P.Warnf("giá trị gõ trên dòng lệnh nằm lại trong lịch sử shell và danh sách tiến trình. Chỉ dùng cho giá trị KHÔNG bí mật; với bí mật dùng `lenvps variables set KEY` rồi nhập từ stdin.")
	return pairs, nil
}

func runSet(a *app.App, t app.Target, pairs []pair) error {
	c, _ := a.Client()
	keys := make([]string, 0, len(pairs))
	for _, p := range pairs {
		body := map[string]string{"environment_id": t.EnvironmentID, "value": p.value}
		if err := c.Put(a.Ctx, api.Path("services", t.ServiceID, "variables", p.key), body, nil); err != nil {
			return fmt.Errorf("%s: %w", p.key, err)
		}
		keys = append(keys, p.key)
	}
	return a.Output(map[string][]string{"set": keys}, func() {
		a.P.Printf("Đã đặt %s. Giá trị mới dùng từ lần deploy sau (lenvps redeploy).\n", strings.Join(keys, ", "))
	})
}

func deleteCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:     "delete KEY…",
		Aliases: []string{"rm", "unset"},
		Short:   "Xoá biến",
		Args:    cmdutil.MinArgs(1),
		RunE: func(_ *cobra.Command, keys []string) error {
			for i, k := range keys {
				if err := validate.EnvKey(k); err != nil {
					return cmdutil.Usagef("đối số thứ %d: %v", i+1, err)
				}
			}
			t, err := a.Resolve(true)
			if err != nil {
				return err
			}
			if err := a.Confirm(fmt.Sprintf("Xoá biến %s?", strings.Join(keys, ", "))); err != nil {
				return err
			}
			c, _ := a.Client()
			q := url.Values{"environment_id": {t.EnvironmentID}}
			for _, k := range keys {
				if err := c.Delete(a.Ctx, api.Path("services", t.ServiceID, "variables", k), q); err != nil {
					return fmt.Errorf("%s: %w", k, err)
				}
			}
			return a.Output(map[string][]string{"deleted": keys}, func() {
				a.P.Printf("Đã xoá %s. Áp dụng ở lần deploy sau.\n", strings.Join(keys, ", "))
			})
		},
	}
}

func importCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "import <file .env | ->",
		Short: "Nhập biến từ file .env (máy chủ tự đọc, không qua shell); - là đọc stdin",
		Args:  cmdutil.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			dotenv, err := readDotenv(a, args[0])
			if err != nil {
				return err
			}
			t, err := a.Resolve(true)
			if err != nil {
				return err
			}
			c, _ := a.Client()
			var r struct {
				Keys []string `json:"keys"`
			}
			body := map[string]string{"environment_id": t.EnvironmentID, "dotenv": dotenv}
			if err := c.Post(a.Ctx, api.Path("services", t.ServiceID, "variables", "import"), body, &r); err != nil {
				return err
			}
			return a.Output(r, func() {
				a.P.Printf("Đã nhập %d biến.\n", len(r.Keys))
				a.P.Table([]string{"TÊN"}, column(r.Keys))
			})
		},
	}
}

// readDotenv đọc file .env (tối đa 256 KB, 500 dòng) mà không diễn giải gì: máy chủ tự đọc.
func readDotenv(a *app.App, name string) (string, error) {
	var r io.Reader = a.In
	if name != "-" {
		st, err := os.Stat(name)
		if err != nil {
			return "", err
		}
		if !st.Mode().IsRegular() {
			return "", cmdutil.Usagef("%s không phải file thường", name)
		}
		f, err := os.Open(name)
		if err != nil {
			return "", err
		}
		defer f.Close()
		r = f
	}
	b, err := io.ReadAll(io.LimitReader(r, validate.MaxDotenv+1))
	if err != nil {
		return "", err
	}
	switch {
	case len(b) > validate.MaxDotenv:
		return "", cmdutil.Usagef("file .env lớn quá 256 KB")
	case !utf8.Valid(b) || strings.ContainsRune(string(b), 0):
		return "", cmdutil.Usagef("file .env phải là UTF-8, không có ký tự NUL")
	case strings.Count(string(b), "\n") > 500:
		return "", cmdutil.Usagef("file .env quá 500 dòng")
	case len(strings.TrimSpace(string(b))) == 0:
		return "", cmdutil.Usagef("file .env trống")
	}
	return string(b), nil
}

func column(vals []string) [][]string {
	rows := make([][]string, len(vals))
	for i, v := range vals {
		rows[i] = []string{v}
	}
	return rows
}
