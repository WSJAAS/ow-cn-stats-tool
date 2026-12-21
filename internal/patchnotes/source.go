// SPDX-License-Identifier: GPL-3.0-only

package patchnotes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

type Source string

const (
	CN     Source = "cn"
	Global Source = "global"

	cnBase     = "https://ow.blizzard.cn/news/patch-notes/live/"
	globalBase = "https://overwatch.blizzard.com/en-us/news/patch-notes/live/"
	cnCalendar = "https://ow.blizzard.cn/news/patch-page/patch.json"
	// The July archive was published in August, outside the usual YYYY/MM path.
	cnJuly2025 = cnBase + "20250806/41653_1246344.html"
)

type Page struct {
	Notes []Note
	URL   string
	Month string
}

func FirstMonth(src Source) string {
	switch src {
	case CN:
		return "2025-02"
	case Global:
		return "2016-05"
	}
	return ""
}

func cnMonth() time.Time {
	now := time.Now().In(time.FixedZone("CST", 8*3600))
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
}

// URL builds a browser link without network access. CN has no working latest
// permalink, so use Fetch's Page.URL whenever a calendar result is available.
func URL(src Source, month string) string {
	base := cnBase
	switch src {
	case CN:
		if month == "" {
			month = cnMonth().Format("2006-01")
		}
		if month == "2025-07" {
			return cnJuly2025
		}
	case Global:
		base = globalBase
		if month == "" {
			return base
		}
	default:
		return ""
	}
	if _, err := time.Parse("2006-01", month); err != nil || month < FirstMonth(src) {
		return ""
	}
	return base + month[:4] + "/" + month[5:] + "/"
}

// Accept only canonical release paths. Even a valid-looking calendar entry
// never becomes the request destination: only its month is used.
func monthFromURL(src Source, raw string) string {
	if src == CN && raw == cnJuly2025 {
		return "2025-07"
	}
	base := cnBase
	if src == Global {
		base = globalBase
	} else {
		raw = strings.TrimSuffix(raw, "index.html")
	}
	path, ok := strings.CutPrefix(raw, base)
	if !ok || len(path) != len("YYYY/MM/") {
		return ""
	}
	month := path[:4] + "-" + path[5:7]
	if URL(src, month) != raw {
		return ""
	}
	return month
}

func AllowedURL(s string) bool {
	return s == globalBase || monthFromURL(CN, s) != "" || monthFromURL(Global, s) != ""
}

// Fetch resolves the requested month or the publisher's latest live page.
// Numbered months are exact, including when a missing page serves newer HTML.
func Fetch(ctx context.Context, src Source, month string, tr http.RoundTripper) (Page, error) {
	if URL(src, month) == "" {
		return Page{}, errors.New("请选择有效的补丁来源和月份")
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	client := &http.Client{
		Transport:     tr,
		Timeout:       6 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	if src != CN || month != "" {
		return fetchMonth(ctx, client, src, month)
	}
	if latest := calendarMonth(ctx, client); latest != "" {
		return fetchMonth(ctx, client, CN, latest)
	}
	// Early in a month there may be no notes yet. Use day one for arithmetic
	// so subtracting a month from March 31 cannot land back in March.
	now := cnMonth()
	page, err := fetchMonth(ctx, client, CN, now.Format("2006-01"))
	if err == nil || ctx.Err() != nil {
		return page, err
	}
	return fetchMonth(ctx, client, CN, now.AddDate(0, -1, 0).Format("2006-01"))
}

func calendarMonth(ctx context.Context, client *http.Client) string {
	data, err := get(ctx, client, cnCalendar, 128<<10)
	var calendar struct{ List []struct{ URL string } }
	if err != nil || json.Unmarshal(data, &calendar) != nil || len(calendar.List) == 0 {
		return ""
	}
	return monthFromURL(CN, calendar.List[0].URL)
}

func fetchMonth(ctx context.Context, client *http.Client, src Source, month string) (Page, error) {
	link := URL(src, month)
	data, err := get(ctx, client, link, 4<<20)
	if err != nil {
		return Page{}, err
	}
	notes, err := Parse(bytes.NewReader(data))
	if ctx.Err() != nil {
		return Page{}, ctx.Err()
	}
	if err != nil {
		return Page{}, err
	}
	if len(notes) == 0 {
		return Page{}, ErrNoNotes
	}
	slices.SortStableFunc(notes, func(a, b Note) int { return strings.Compare(b.Date, a.Date) })
	if month == "" {
		if _, err := time.Parse(time.DateOnly, notes[0].Date); err != nil {
			return Page{}, ErrNoNotes
		}
		month = notes[0].Date[:7]
		if URL(src, month) == "" {
			return Page{}, ErrNoNotes
		}
	}
	// Some empty archives respond with HTTP 200 and a different month.
	notes = slices.DeleteFunc(notes, func(n Note) bool { return !strings.HasPrefix(n.Date, month+"-") })
	if len(notes) == 0 {
		return Page{}, fmt.Errorf("%s · %w", month, ErrNoNotes)
	}
	return Page{Notes: notes, URL: link, Month: month}, nil
}

func get(ctx context.Context, client *http.Client, link string, limit int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, errors.New("无效的补丁说明地址")
	}
	req.Header.Set("User-Agent", "ow-cn-stats-tool")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("暂时无法连接补丁说明官网，请稍后重试")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		return nil, ErrNoNotes
	case http.StatusTooManyRequests:
		return nil, errors.New("官网请求过于频繁，请稍后重试")
	default:
		return nil, fmt.Errorf("补丁说明官网返回 HTTP %d，请稍后重试", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("补丁说明未能加载完整，请重试")
	}
	if int64(len(data)) > limit {
		return nil, errors.New("补丁说明页面过大，请在官网查看")
	}
	return data, nil
}
