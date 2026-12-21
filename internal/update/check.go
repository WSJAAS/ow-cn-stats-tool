// SPDX-License-Identifier: GPL-3.0-only

// Package update checks the public release feed without a game or GitHub login.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	repository    = "WSJAAS/ow-cn-stats-tool"
	RepositoryURL = "https://github.com/" + repository
	ReleaseURL    = RepositoryURL + "/releases/latest"
	latestAPI     = "https://api.github.com/repos/" + repository + "/releases/latest"
	maxResponse   = 256 << 10
)

var ErrRateLimited = errors.New("GitHub 请求过于频繁，请稍后再试")

// Each Windows VERSIONINFO component is a WORD. The executable may include a
// fourth build number, while public tags use exactly three components.
func version(s string, local bool) ([4]uint16, bool) {
	var v [4]uint16
	raw, ok := strings.CutPrefix(s, "v")
	if !ok || len(raw) > len("65535.65535.65535.65535") {
		return v, false
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 && !(local && len(parts) == 4) {
		return v, false
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil || len(part) > 1 && part[0] == '0' {
			return v, false
		}
		v[i] = uint16(n)
	}
	return v, true
}

// Check returns a newer stable tag, or an empty string if current is up to date.
// The response is never used as a source of browser or download URLs.
func Check(ctx context.Context, current string, transport http.RoundTripper) (string, error) {
	installed, ok := version(current, true)
	if !ok {
		return "", errors.New("无法识别本机版本")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestAPI, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "ow-cn-stats-tool")
	req.Header.Set("Accept", "application/vnd.github+json")
	client := http.Client{
		Transport:     transport,
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden &&
		(resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "") {
		return "", ErrRateLimited
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub 返回 HTTP %d", resp.StatusCode)
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      *bool  `json:"draft"`
		Prerelease *bool  `json:"prerelease"`
		Assets     []struct{ Name, State string }
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxResponse || json.Unmarshal(data, &release) != nil ||
		release.Draft == nil || *release.Draft || release.Prerelease == nil || *release.Prerelease {
		return "", errors.New("无法确认最新正式版")
	}
	latest, ok := version(release.Tag, false)
	if !ok {
		return "", errors.New("无法识别最新版本号")
	}
	if slices.Compare(latest[:], installed[:]) <= 0 {
		return "", nil
	}
	for _, asset := range release.Assets {
		if asset.Name == "OWStats-win-x64.zip" && asset.State == "uploaded" {
			return release.Tag, nil
		}
	}
	return "", errors.New("新版便携包尚未就绪")
}
