package api

import (
	"context"
	"errors"
	"net/url"
)

// maxPages chặn vòng lặp vô hạn khi máy chủ trả next_cursor lặp lại.
const maxPages = 100

// ListAll đọc hết các trang của một danh sách (limit 100 mỗi trang).
func ListAll[T any](ctx context.Context, c *Client, path string, q url.Values) ([]T, error) {
	query := url.Values{}
	for k, v := range q {
		query[k] = v
	}
	query.Set("limit", "100")
	var all []T
	seen := map[string]bool{}
	for page := 0; page < maxPages; page++ {
		var l List[T]
		if err := c.Get(ctx, path, query, &l); err != nil {
			return nil, err
		}
		all = append(all, l.Items...)
		if l.NextCursor == "" {
			return all, nil
		}
		if seen[l.NextCursor] {
			return nil, errors.New("máy chủ trả lại cùng một trang nhiều lần")
		}
		seen[l.NextCursor] = true
		query.Set("cursor", l.NextCursor)
	}
	return nil, errors.New("danh sách quá dài (hơn 100 trang)")
}
